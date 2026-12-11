#!/usr/bin/env python3
"""
scheduler_task_sim.py
=====================

Version "task-level" du simulateur.

Objectif
--------
Passer des minutes agrégées à de vraies tâches :

- une tâche par demande de living unit acceptée ;
- une tâche par zone commune à nettoyer ;
- un shift = 240 min, une résidence, une demi-journée ;
- un opérateur = une résidence par demi-journée ;
- dimanche = aucune demande living, mais zones communes possibles ;
- layout exact du seed housing (R1-R4 apparts A-H, R5-R8 chambres A-H,
  R9-R20 chambres A-C) ;
- 121 opérateurs avec dimanche sans requêtes ;
- MIN_SHIFT_FILL = 210 min.

Ce que ce script fait
---------------------
1. Génère une semaine de demandes (comme scheduler_sim.py).
2. Déduplique par unité et applique le quota hebdomadaire.
3. Crée les tâches living + les tâches common.
4. Répartit les opérateurs par résidence/demi-journée.
5. Packe les tâches dans les shifts de 240 min.
6. Calcule task_order, fill, underfilled, coverage.
7. Affiche un exemple de shift réel.

Ce que ce script ne fait pas encore
-----------------------------------
- temps de trajet ;
- fairness nominative ;
- idle pool ;
- waiting list ;
- absences / skills ;
- priorités.

Usage
-----
    python3 tools/scheduler_task_sim.py
    python3 tools/scheduler_task_sim.py --mode full
    python3 tools/scheduler_task_sim.py --seed 7 --seconds 5
"""

from __future__ import annotations

import argparse
import itertools
import math
import random
from dataclasses import dataclass, field
from typing import Dict, List, Sequence, Tuple

from scheduler_sim import (
    BASE_ALLOC,
    MIN_SHIFT_FILL,
    N_HOUSEKEEPERS,
    RESIDENCES,
    SHIFT_CAPACITY,
    SUNDAY_NO_REQUESTS,
    TOTAL_UNITS,
    generate_week,
    optimize_allocation,
)


# Dimanche = plan statique.
# Pour chaque résidence, on prend le minimum d'opérateurs nécessaire pour
# couvrir la moitié des zones communes sur une demi-journée :
#   - R1-R8  : common = 2080 min/jour -> 1040 min/demi-journée -> 5 shifts ;
#   - R9-R20 : common = 780 min/jour  -> 390 min/demi-journée  -> 2 shifts.
# Le reste des opérateurs est en repos.
SUNDAY_STATIC_ALLOC = {
    r.name: math.ceil((r.common_minutes / 2) / SHIFT_CAPACITY)
    for r in RESIDENCES
}


# ---------------------------------------------------------------------------
# Structures task-level
# ---------------------------------------------------------------------------


@dataclass
class Task:
    id: int
    day: int
    half_day: str          # morning / afternoon
    residence: str
    dorm_unit_id: int | None
    unit_code: str
    building: str
    floor: int
    task_type: str         # room / apart / corridor / kitchen / laundry
    duration: int
    request_id: int | None
    status: str = "pending"  # pending / assigned / rejected
    shift_id: int | None = None
    task_order: int | None = None


@dataclass
class Shift:
    id: int
    day: int
    half_day: str
    residence: str
    operator_slot: int
    capacity: int = SHIFT_CAPACITY
    tasks: List[Task] = field(default_factory=list)

    @property
    def fill(self) -> int:
        return sum(t.duration for t in self.tasks)

    @property
    def remaining(self) -> int:
        return self.capacity - self.fill

    @property
    def is_underfilled(self) -> bool:
        return self.fill < MIN_SHIFT_FILL


# ---------------------------------------------------------------------------
# Helpers de localisation
# ---------------------------------------------------------------------------


def unit_location(res, unit_id: int) -> Tuple[str, int, str]:
    """
    Retourne (building_code, floor_index, unit_code) à partir de l'index
    d'unité dans la résidence.
    """
    units_per_building = res.floors * res.units_per_floor
    building_idx = unit_id // units_per_building
    remainder = unit_id % units_per_building
    floor_idx = remainder // res.units_per_floor
    unit_in_floor = remainder % res.units_per_floor

    building_code = chr(ord("A") + building_idx)
    unit_code = f"{res.name}{building_code}{floor_idx}-{unit_in_floor + 1:02d}"
    return building_code, floor_idx, unit_code


def building_code(index: int) -> str:
    return chr(ord("A") + index)


# ---------------------------------------------------------------------------
# Génération des tâches
# ---------------------------------------------------------------------------


def build_common_tasks(
    res,
    day: int,
    task_counter: itertools.count,
) -> List[Task]:
    """
    Génère les zones communes du jour pour une résidence.

    Hypothèses métier :
    - 1 couloir par étage et par bâtiment (15 min) ;
    - 3 cuisines par bâtiment, étages 0/2/4 (45 min) ;
    - 1 seule buanderie par résidence, étage 0 (50 min).
    """
    tasks: List[Task] = []

    for b in range(res.buildings):
        bc = building_code(b)

        for f in range(res.floors):
            tasks.append(
                Task(
                    id=next(task_counter),
                    day=day,
                    half_day="",  # rempli plus tard selon le slot
                    residence=res.name,
                    dorm_unit_id=None,
                    unit_code=f"{res.name}{bc}{f}-CORR",
                    building=bc,
                    floor=f,
                    task_type="corridor",
                    duration=15,
                    request_id=None,
                )
            )

        for f in (0, 2, 4):
            if f < res.floors:
                tasks.append(
                    Task(
                        id=next(task_counter),
                        day=day,
                        half_day="",
                        residence=res.name,
                        dorm_unit_id=None,
                        unit_code=f"{res.name}{bc}{f}-KITCH",
                        building=bc,
                        floor=f,
                        task_type="kitchen",
                        duration=45,
                        request_id=None,
                    )
                )

    # Une seule buanderie par résidence, dans le bâtiment A à l'étage 0.
    tasks.append(
        Task(
            id=next(task_counter),
            day=day,
            half_day="",
            residence=res.name,
            dorm_unit_id=None,
            unit_code=f"{res.name}A0-LAUND",
            building="A",
            floor=0,
            task_type="laundry",
            duration=50,
            request_id=None,
        )
    )

    return tasks


def build_living_tasks(
    res,
    candidates: Dict[int, str],
    day: int,
    task_counter: itertools.count,
) -> List[Task]:
    tasks: List[Task] = []
    task_type = "apart" if res.unit_duration == 60 else "room"

    for unit_id, slot in candidates.items():
        building, floor, code = unit_location(res, unit_id)
        request_id = day * 1_000_000 + unit_id
        tasks.append(
            Task(
                id=next(task_counter),
                day=day,
                half_day=slot,
                residence=res.name,
                dorm_unit_id=unit_id,
                unit_code=code,
                building=building,
                floor=floor,
                task_type=task_type,
                duration=res.unit_duration,
                request_id=request_id,
            )
        )

    return tasks


# ---------------------------------------------------------------------------
# Packing dans les shifts
# ---------------------------------------------------------------------------


def pack_tasks(
    tasks: Sequence[Task],
    n_shifts: int,
    day: int,
    half_day: str,
    residence: str,
    shift_counter: itertools.count,
) -> Tuple[List[Shift], List[Task]]:
    """
    Packe les tâches dans n_shifts shifts de 240 min.

    Stratégie :
    1. les zones communes d'abord (obligatoires) ;
    2. puis les living tasks, plus courtes d'abord, pour maximiser le nombre ;
    3. best-fit : on met la tâche dans le shift qui a le moins de place restante
       tout en pouvant l'accueillir.
    """
    if n_shifts <= 0:
        return [], list(tasks)

    shifts = [
        Shift(
            id=next(shift_counter),
            day=day,
            half_day=half_day,
            residence=residence,
            operator_slot=i + 1,
        )
        for i in range(n_shifts)
    ]

    common = [t for t in tasks if t.request_id is None]
    living = [t for t in tasks if t.request_id is not None]

    # Les zones communes d'abord, les plus longues d'abord.
    common.sort(key=lambda t: (-t.duration, t.unit_code))
    # Les living ensuite, les plus courtes d'abord.
    living.sort(key=lambda t: (t.duration, t.unit_code))

    rejected: List[Task] = []

    for task in common + living:
        best_shift: Shift | None = None
        best_remaining = SHIFT_CAPACITY + 1

        for shift in shifts:
            if shift.remaining >= task.duration and shift.remaining < best_remaining:
                best_shift = shift
                best_remaining = shift.remaining

        if best_shift is None:
            task.status = "rejected"
            rejected.append(task)
            continue

        task.status = "assigned"
        task.shift_id = best_shift.id
        best_shift.tasks.append(task)

    # Une fois le contenu décidé, on ordonne par localisation.
    for shift in shifts:
        shift.tasks.sort(key=lambda t: (t.building, t.floor, t.unit_code))
        for order, task in enumerate(shift.tasks, start=1):
            task.task_order = order

    return shifts, rejected


def pack_day_tasks(
    living_tasks: Sequence[Task],
    common_tasks: Sequence[Task],
    n_morning: int,
    n_afternoon: int,
    day: int,
    residence: str,
    shift_counter: itertools.count,
    strategy: str = "fill",
) -> Tuple[List[Shift], List[Task], List[Task]]:
    """
    Packe les tâches d'une résidence pour une journée complète.

    Ordre :
    1. toutes les common tasks, sur TOUS les shifts du jour (matin + après-midi) ;
    2. les living tasks du matin dans les shifts du matin ;
    3. les living tasks de l'après-midi dans les shifts de l'après-midi.

    Les common tasks ne sont jamais rejetées volontairement. Si l'une d'elles
    ne rentre pas, elle est retournée dans `rejected_common` : c'est un signal
    que l'allocation est infaisable et qu'il faut la corriger.

    `strategy` :
    - "fill"      : best-fit par durée (remplit mieux) ;
    - "proximity" : regroupement par bâtiment/étage (marche moins).
    """
    if strategy == "proximity":
        return pack_day_tasks_proximity(
            living_tasks,
            common_tasks,
            n_morning,
            n_afternoon,
            day,
            residence,
            shift_counter,
        )

    shifts_morning = [
        Shift(
            id=next(shift_counter),
            day=day,
            half_day="morning",
            residence=residence,
            operator_slot=i + 1,
        )
        for i in range(n_morning)
    ]
    shifts_afternoon = [
        Shift(
            id=next(shift_counter),
            day=day,
            half_day="afternoon",
            residence=residence,
            operator_slot=i + 1,
        )
        for i in range(n_afternoon)
    ]
    all_shifts = shifts_morning + shifts_afternoon

    # 1. Common tasks d'abord.
    # On commence par une répartition guidée par la marge restante après
    # réservation des living tasks, puis on packe chaque demi-journée.
    # Si une common task ne rentre pas dans sa demi-journée, on tente l'autre
    # demi-journée avant de la considérer comme infaisable.
    living_morning_minutes = sum(
        t.duration for t in living_tasks if t.half_day == "morning"
    )
    living_afternoon_minutes = sum(
        t.duration for t in living_tasks if t.half_day == "afternoon"
    )

    common_list = list(common_tasks)
    assign_common_tasks(
        common_list,
        n_morning,
        n_afternoon,
        living_morning_minutes,
        living_afternoon_minutes,
    )

    shifts_by_half = {
        "morning": shifts_morning,
        "afternoon": shifts_afternoon,
    }
    common_by_half: Dict[str, List[Task]] = {
        "morning": [],
        "afternoon": [],
    }
    for task in common_list:
        common_by_half[task.half_day].append(task)

    rejected_common: List[Task] = []

    def best_fit(shifts: Sequence[Shift], duration: int) -> Shift | None:
        chosen: Shift | None = None
        chosen_remaining = SHIFT_CAPACITY + 1
        for shift in shifts:
            if shift.remaining >= duration and shift.remaining < chosen_remaining:
                chosen = shift
                chosen_remaining = shift.remaining
        return chosen

    for half_day in ("morning", "afternoon"):
        fallback = "afternoon" if half_day == "morning" else "morning"
        tasks = sorted(
            common_by_half[half_day], key=lambda t: (-t.duration, t.unit_code)
        )

        for task in tasks:
            best_shift = best_fit(shifts_by_half[half_day], task.duration)
            if best_shift is None:
                best_shift = best_fit(shifts_by_half[fallback], task.duration)

            if best_shift is None:
                task.status = "rejected"
                rejected_common.append(task)
                continue

            task.status = "assigned"
            task.half_day = best_shift.half_day
            task.shift_id = best_shift.id
            best_shift.tasks.append(task)

    # 2. Living tasks ensuite, dans leur demi-journée.
    rejected_living: List[Task] = []
    living_sorted = sorted(living_tasks, key=lambda t: (t.duration, t.unit_code))

    for task in living_sorted:
        candidates = (
            shifts_morning if task.half_day == "morning" else shifts_afternoon
        )
        best_shift = None
        best_remaining = SHIFT_CAPACITY + 1

        for shift in candidates:
            if shift.remaining >= task.duration and shift.remaining < best_remaining:
                best_shift = shift
                best_remaining = shift.remaining

        if best_shift is None:
            task.status = "rejected"
            rejected_living.append(task)
            continue

        task.status = "assigned"
        task.shift_id = best_shift.id
        best_shift.tasks.append(task)

    # 3. task_order par localisation.
    for shift in all_shifts:
        shift.tasks.sort(key=lambda t: (t.building, t.floor, t.unit_code))
        for order, task in enumerate(shift.tasks, start=1):
            task.task_order = order

    return all_shifts, rejected_living, rejected_common


def location_key(task: Task) -> Tuple[str, int, str]:
    return (task.building, task.floor, task.unit_code)


def travel_minutes_between(a: Task, b: Task) -> int:
    floor_delta = abs(a.floor - b.floor)
    if a.building == b.building:
        return 2 * floor_delta
    return 10 + 2 * floor_delta


def tasks_spatial_cost(tasks: Sequence[Task]) -> int:
    ordered = sorted(tasks, key=location_key)
    return sum(
        travel_minutes_between(a, b)
        for a, b in zip(ordered, ordered[1:])
    )


def improve_spatial_swaps(
    shifts: Sequence[Shift],
    max_swaps_per_group: int = 200,
) -> int:
    """
    Améliore le regroupement spatial par échanges de tâches de même durée.

    Un échange ne change ni le fill ni le nombre de tâches d'un shift.
    Il ne fait que réaffecter deux tâches entre deux shifts de la même
    résidence, du même jour et de la même demi-journée.
    """
    groups: Dict[Tuple[int, str, str], List[Shift]] = {}
    for shift in shifts:
        if not shift.tasks:
            continue
        key = (shift.day, shift.residence, shift.half_day)
        groups.setdefault(key, []).append(shift)

    total_swaps = 0

    for group in groups.values():
        for _ in range(max_swaps_per_group):
            best_gain = 0
            best_move: Tuple[Shift, Shift, Task, Task] | None = None

            for i in range(len(group)):
                for j in range(i + 1, len(group)):
                    shift_a = group[i]
                    shift_b = group[j]
                    old_cost = (
                        tasks_spatial_cost(shift_a.tasks)
                        + tasks_spatial_cost(shift_b.tasks)
                    )

                    for task_a in shift_a.tasks:
                        for task_b in shift_b.tasks:
                            if task_a.duration != task_b.duration:
                                continue

                            new_a = [
                                t for t in shift_a.tasks if t is not task_a
                            ] + [task_b]
                            new_b = [
                                t for t in shift_b.tasks if t is not task_b
                            ] + [task_a]
                            new_cost = (
                                tasks_spatial_cost(new_a)
                                + tasks_spatial_cost(new_b)
                            )
                            gain = old_cost - new_cost

                            if gain > best_gain:
                                best_gain = gain
                                best_move = (
                                    shift_a, shift_b, task_a, task_b
                                )

            if best_move is None:
                break

            shift_a, shift_b, task_a, task_b = best_move
            shift_a.tasks = [
                t for t in shift_a.tasks if t is not task_a
            ] + [task_b]
            shift_b.tasks = [
                t for t in shift_b.tasks if t is not task_b
            ] + [task_a]
            task_a.shift_id = shift_b.id
            task_b.shift_id = shift_a.id

            for shift in (shift_a, shift_b):
                shift.tasks.sort(key=location_key)
                for order, task in enumerate(shift.tasks, start=1):
                    task.task_order = order

            total_swaps += 1

    return total_swaps


def pack_day_tasks_proximity(
    living_tasks: Sequence[Task],
    common_tasks: Sequence[Task],
    n_morning: int,
    n_afternoon: int,
    day: int,
    residence: str,
    shift_counter: itertools.count,
) -> Tuple[List[Shift], List[Task], List[Task]]:
    """
    Packer "proximité".

    Principe :
    - les tâches sont triées par bâtiment, puis étage, puis unité ;
    - on remplit les shifts dans cet ordre ;
    - donc un shift contient des tâches spatialement contiguës.

    Les common tasks restent prioritaires. Si une common task ne rentre pas
    dans la demi-journée prévue, on tente l'autre demi-journée.
    """
    shifts_morning = [
        Shift(
            id=next(shift_counter),
            day=day,
            half_day="morning",
            residence=residence,
            operator_slot=i + 1,
        )
        for i in range(n_morning)
    ]
    shifts_afternoon = [
        Shift(
            id=next(shift_counter),
            day=day,
            half_day="afternoon",
            residence=residence,
            operator_slot=i + 1,
        )
        for i in range(n_afternoon)
    ]
    shifts_by_half = {
        "morning": shifts_morning,
        "afternoon": shifts_afternoon,
    }
    all_shifts = shifts_morning + shifts_afternoon

    living_morning_minutes = sum(
        t.duration for t in living_tasks if t.half_day == "morning"
    )
    living_afternoon_minutes = sum(
        t.duration for t in living_tasks if t.half_day == "afternoon"
    )

    common_list = list(common_tasks)
    assign_common_tasks(
        common_list,
        n_morning,
        n_afternoon,
        living_morning_minutes,
        living_afternoon_minutes,
    )

    common_by_half: Dict[str, List[Task]] = {"morning": [], "afternoon": []}
    for task in common_list:
        common_by_half[task.half_day].append(task)

    def place_sequential(shifts: Sequence[Shift], task: Task) -> bool:
        for shift in shifts:
            if shift.remaining >= task.duration:
                task.status = "assigned"
                task.shift_id = shift.id
                shift.tasks.append(task)
                return True
        return False

    rejected_common: List[Task] = []

    # 1. Common tasks, dans l'ordre de proximité.
    for half_day in ("morning", "afternoon"):
        fallback = "afternoon" if half_day == "morning" else "morning"
        for task in sorted(common_by_half[half_day], key=location_key):
            if place_sequential(shifts_by_half[half_day], task):
                continue
            if place_sequential(shifts_by_half[fallback], task):
                task.half_day = fallback
                continue
            task.status = "rejected"
            rejected_common.append(task)

    # 2. Living tasks, dans l'ordre de proximité.
    rejected_living: List[Task] = []
    for half_day in ("morning", "afternoon"):
        tasks = [
            t for t in living_tasks if t.half_day == half_day
        ]
        for task in sorted(tasks, key=location_key):
            if not place_sequential(shifts_by_half[half_day], task):
                task.status = "rejected"
                rejected_living.append(task)

    # 3. task_order dans l'ordre de proximité.
    for shift in all_shifts:
        shift.tasks.sort(key=location_key)
        for order, task in enumerate(shift.tasks, start=1):
            task.task_order = order

    return all_shifts, rejected_living, rejected_common


def assign_common_tasks(
    common_tasks: List[Task],
    n_morning: int,
    n_afternoon: int,
    morning_living_minutes: int,
    afternoon_living_minutes: int,
) -> None:
    """
    Répartit les tâches communes entre matin et après-midi.

    Règle : on met les zones communes dans la demi-journée qui a le plus de
    marge après réservation des living tasks. Ça évite de saturer la fenêtre
    où les demandes étudiants sont les plus fortes.
    """
    cap_morning = n_morning * SHIFT_CAPACITY
    cap_afternoon = n_afternoon * SHIFT_CAPACITY
    load_morning = 0
    load_afternoon = 0

    common_tasks.sort(key=lambda t: (-t.duration, t.unit_code))

    for task in common_tasks:
        spare_morning = cap_morning - load_morning - morning_living_minutes
        spare_afternoon = cap_afternoon - load_afternoon - afternoon_living_minutes

        choices: List[Tuple[str, int]] = []
        if load_morning + task.duration <= cap_morning:
            choices.append(("morning", spare_morning))
        if load_afternoon + task.duration <= cap_afternoon:
            choices.append(("afternoon", spare_afternoon))

        if not choices:
            # Fallback : capacité brute restante.
            if load_morning + task.duration <= cap_morning:
                choices.append(("morning", cap_morning - load_morning))
            if load_afternoon + task.duration <= cap_afternoon:
                choices.append(("afternoon", cap_afternoon - load_afternoon))

        if not choices:
            # Ne devrait pas arriver si l'allocation est faisable.
            task.half_day = "morning"
            continue

        half_day = max(choices, key=lambda item: (item[1], item[0] == "morning"))[0]
        task.half_day = half_day
        if half_day == "morning":
            load_morning += task.duration
        else:
            load_afternoon += task.duration


# ---------------------------------------------------------------------------
# Simulation
# ---------------------------------------------------------------------------


@dataclass
class TaskModeResult:
    mode: str
    total_living_tasks: int = 0
    accepted_living: int = 0
    rejected_living: int = 0
    total_common_tasks: int = 0
    rejected_common: int = 0
    total_shifts: int = 0
    underfilled_shifts: int = 0
    total_fill: int = 0
    sample_shifts: List[Shift] = field(default_factory=list)
    all_shifts: List[Shift] = field(default_factory=list)
    per_res: Dict[str, Dict[str, int]] = field(default_factory=dict)


def empty_res_stats() -> Dict[str, int]:
    return {
        "living": 0,
        "accepted": 0,
        "rejected": 0,
        "common": 0,
        "common_rejected": 0,
        "shifts": 0,
        "underfilled": 0,
        "fill": 0,
    }


def simulate_task_level(
    week: Sequence[Dict[str, List[Tuple[int, str]]]],
    mode: str,
    max_moves: int,
    strategy: str = "fill",
    idle_pool: bool = False,
    spatial_swap: bool = False,
) -> TaskModeResult:
    if mode not in {"static", "full"}:
        raise ValueError("mode must be static or full")
    if strategy not in {"fill", "proximity"}:
        raise ValueError("strategy must be fill or proximity")

    result = TaskModeResult(mode=mode)
    result.per_res = {r.name: empty_res_stats() for r in RESIDENCES}

    task_counter = itertools.count(1)
    shift_counter = itertools.count(1)
    cleaned_this_week: Dict[str, set[int]] = {r.name: set() for r in RESIDENCES}
    sample_collected = False

    for day_idx, day_requests in enumerate(week):
        day = day_idx + 1

        if day_idx % 7 == 0:
            cleaned_this_week = {r.name: set() for r in RESIDENCES}

        living_by_res: Dict[str, List[Task]] = {}
        common_by_res: Dict[str, List[Task]] = {}
        demand_counts: Dict[str, Tuple[int, int]] = {}

        for res in RESIDENCES:
            # 1. Déduplication des demandes du jour.
            candidates: Dict[int, str] = {}
            for unit_id, slot in day_requests[res.name]:
                if unit_id in cleaned_this_week[res.name]:
                    continue
                if unit_id in candidates:
                    continue
                candidates[unit_id] = slot

            living_tasks = build_living_tasks(
                res, candidates, day, task_counter
            )
            common_tasks = build_common_tasks(res, day, task_counter)

            living_by_res[res.name] = living_tasks
            common_by_res[res.name] = common_tasks

            morning_living = sum(1 for t in living_tasks if t.half_day == "morning")
            afternoon_living = len(living_tasks) - morning_living
            demand_counts[res.name] = (morning_living, afternoon_living)

        # 3. Allocation des opérateurs.
        # Dimanche = plan statique, pas d'optimisation.
        is_sunday = day % 7 == 0
        if is_sunday:
            alloc_morning = dict(SUNDAY_STATIC_ALLOC)
            alloc_afternoon = dict(SUNDAY_STATIC_ALLOC)
        elif mode == "full":
            alloc_morning, alloc_afternoon, _moves = optimize_allocation(
                BASE_ALLOC, demand_counts, max_moves
            )
        else:
            alloc_morning = dict(BASE_ALLOC)
            alloc_afternoon = dict(BASE_ALLOC)

        # 4. Packing journée complète : common d'abord, living ensuite.
        for res in RESIDENCES:
            living_tasks_all = living_by_res[res.name]
            common_tasks_all = common_by_res[res.name]

            shifts, _rejected_living, rejected_common_tasks = pack_day_tasks(
                living_tasks_all,
                common_tasks_all,
                alloc_morning[res.name],
                alloc_afternoon[res.name],
                day,
                res.name,
                shift_counter,
                strategy=strategy,
            )

            if idle_pool:
                shifts = [shift for shift in shifts if shift.tasks]

            accepted_living = sum(
                1 for t in living_tasks_all if t.status == "assigned"
            )
            rejected_living = sum(
                1 for t in living_tasks_all if t.status == "rejected"
            )
            rejected_common = len(rejected_common_tasks)

            for task in living_tasks_all:
                if task.status == "assigned" and task.dorm_unit_id is not None:
                    cleaned_this_week[res.name].add(task.dorm_unit_id)

            underfilled_this_day = (
                0 if is_sunday else sum(1 for s in shifts if s.is_underfilled)
            )

            result.total_living_tasks += len(living_tasks_all)
            result.accepted_living += accepted_living
            result.rejected_living += rejected_living
            result.total_common_tasks += len(common_tasks_all)
            result.rejected_common += rejected_common
            result.total_shifts += len(shifts)
            result.all_shifts.extend(shifts)
            result.underfilled_shifts += underfilled_this_day
            result.total_fill += sum(s.fill for s in shifts)

            stats = result.per_res[res.name]
            stats["living"] += len(living_tasks_all)
            stats["accepted"] += accepted_living
            stats["rejected"] += rejected_living
            stats["common"] += len(common_tasks_all)
            stats["common_rejected"] += rejected_common
            stats["shifts"] += len(shifts)
            stats["underfilled"] += underfilled_this_day
            stats["fill"] += sum(s.fill for s in shifts)

            if not sample_collected:
                with_living = [
                    s for s in shifts
                    if any(t.request_id is not None for t in s.tasks)
                ]
                if with_living:
                    result.sample_shifts = with_living[:2]
                    sample_collected = True

        if spatial_swap:
            day_shifts = [s for s in result.all_shifts if s.day == day]
            improve_spatial_swaps(day_shifts)

    return result


# ---------------------------------------------------------------------------
# Affichage
# ---------------------------------------------------------------------------


def pct(num: int, den: int) -> str:
    if den == 0:
        return "  -  "
    return f"{(100 * num / den):5.1f}%"


def print_summary(results: Sequence[TaskModeResult]) -> None:
    print("=" * 84)
    print("RÉSULTATS TASK-LEVEL")
    print("=" * 84)
    print(
        f"{'Mode':<8} {'Living':>7} {'Acceptés':>9} {'Rejetés':>8} "
        f"{'Couv.':>7} {'Common':>7} {'C.Rej':>6} {'Shifts':>7} "
        f"{'Under':>6} {'AvgFill':>8}"
    )
    for r in results:
        avg_fill = r.total_fill / r.total_shifts if r.total_shifts else 0
        print(
            f"{r.mode:<8} {r.total_living_tasks:>7} {r.accepted_living:>9} "
            f"{r.rejected_living:>8} {pct(r.accepted_living, TOTAL_UNITS):>7} "
            f"{r.total_common_tasks:>7} {r.rejected_common:>6} "
            f"{r.total_shifts:>7} {r.underfilled_shifts:>6} "
            f"{avg_fill:>8.1f}"
        )
    print()
    print(f"Couv. = living tasks acceptées / {TOTAL_UNITS} unités.")
    print(f"Under = shifts < {MIN_SHIFT_FILL} min, hors dimanche (plan statique).")
    print(f"AvgFill = remplissage moyen d'un shift (max {SHIFT_CAPACITY} min).")
    print()

    by_mode = {r.mode: r for r in results}
    if "static" in by_mode and "full" in by_mode:
        static = by_mode["static"]
        full = by_mode["full"]
        print("Gain full vs static :")
        print(
            f"  living acceptés : {full.accepted_living - static.accepted_living:+d} "
            f"({pct(full.accepted_living - static.accepted_living, static.accepted_living)})"
        )
        print(
            f"  couverture      : {pct(full.accepted_living, TOTAL_UNITS)} vs "
            f"{pct(static.accepted_living, TOTAL_UNITS)}"
        )
        print(
            f"  sous-remplis    : {static.underfilled_shifts} -> "
            f"{full.underfilled_shifts}"
        )
        print()


def print_per_residence(result: TaskModeResult) -> None:
    print("=" * 84)
    print(f"DÉTAIL PAR RÉSIDENCE — mode {result.mode}")
    print("=" * 84)
    print(
        f"{'Res':<4} {'Living':>7} {'Acc':>7} {'Rej':>6} "
        f"{'Common':>7} {'C.Rej':>6} {'Shifts':>7} {'Under':>6} {'AvgFill':>8}"
    )
    for res in RESIDENCES:
        s = result.per_res[res.name]
        avg_fill = s["fill"] / s["shifts"] if s["shifts"] else 0
        print(
            f"{res.name:<4} {s['living']:>7} {s['accepted']:>7} "
            f"{s['rejected']:>6} {s['common']:>7} {s['common_rejected']:>6} "
            f"{s['shifts']:>7} {s['underfilled']:>6} {avg_fill:>8.1f}"
        )
    print("Under = hors dimanche. Dimanche = plan statique fixe.")
    print()


def print_sample_shifts(result: TaskModeResult) -> None:
    if not result.sample_shifts:
        return
    print("=" * 84)
    print(f"EXEMPLE DE SHIFTS RÉELS — mode {result.mode}")
    print("=" * 84)
    for shift in result.sample_shifts:
        print(
            f"Shift #{shift.id} | jour {shift.day} | {shift.residence} | "
            f"{shift.half_day} | fill {shift.fill}/{shift.capacity}"
        )
        for task in shift.tasks:
            kind = "common" if task.request_id is None else "living"
            print(
                f"  {task.task_order:>2}. {task.unit_code:<14} "
                f"{task.task_type:<8} {task.duration:>2} min  ({kind})"
            )
        print()


def build_shift_summary(
    result: TaskModeResult,
    residence_names: Sequence[str],
) -> List[str]:
    """Résumé compact : un shift = fill(living/common), sans le détail des tâches."""
    lines: List[str] = []

    for name in residence_names:
        lines.append("=" * 100)
        lines.append(f"{name} — résumé de tous les shifts")
        lines.append("=" * 100)

        shifts = [s for s in result.all_shifts if s.residence == name]
        for day in range(1, 8):
            day_shifts = sorted(
                [s for s in shifts if s.day == day],
                key=lambda s: (
                    0 if s.half_day == "morning" else 1,
                    s.operator_slot,
                ),
            )
            morning = [s for s in day_shifts if s.half_day == "morning"]
            afternoon = [s for s in day_shifts if s.half_day == "afternoon"]

            def fmt(shift: Shift) -> str:
                living = sum(1 for t in shift.tasks if t.request_id is not None)
                common = len(shift.tasks) - living
                return f"{shift.fill}({living}L/{common}C)"

            m = ", ".join(fmt(s) for s in morning) or "-"
            a = ", ".join(fmt(s) for s in afternoon) or "-"
            lines.append(f"J{day} | M: {m}")
            lines.append(f"    | A: {a}")
        lines.append("")

    return lines


def build_shift_dump(
    result: TaskModeResult,
    residence_names: Sequence[str],
) -> List[str]:
    lines: List[str] = []

    for name in residence_names:
        lines.append("=" * 100)
        lines.append(f"RÉSIDENCE {name} — TOUS LES SHIFTS, JOUR 1 À JOUR 7")
        lines.append("=" * 100)

        shifts = [s for s in result.all_shifts if s.residence == name]
        shifts.sort(
            key=lambda s: (
                s.day,
                0 if s.half_day == "morning" else 1,
                s.operator_slot,
            )
        )

        for day in range(1, 8):
            day_shifts = [s for s in shifts if s.day == day]
            lines.append("")
            lines.append(f"--- {name} | Jour {day} ---")
            if not day_shifts:
                lines.append("  (aucun shift)")
                continue

            for shift in day_shifts:
                lines.append(
                    f"Shift #{shift.id} | {shift.half_day} | "
                    f"slot {shift.operator_slot} | "
                    f"fill {shift.fill}/{shift.capacity} | "
                    f"{len(shift.tasks)} tâche(s)"
                )
                for task in shift.tasks:
                    kind = "living" if task.request_id is not None else "common"
                    lines.append(
                        f"  {task.task_order:>2}. {task.unit_code:<14} "
                        f"{task.task_type:<8} {task.duration:>2} min  ({kind})"
                    )
                lines.append("")

    return lines


# ---------------------------------------------------------------------------
# Main
# ---------------------------------------------------------------------------


def main() -> None:
    parser = argparse.ArgumentParser(description="Simulateur task-level du scheduler")
    parser.add_argument("--seed", type=int, default=42)
    parser.add_argument("--days", type=int, default=7)
    parser.add_argument("--seconds", type=int, default=10)
    parser.add_argument("--max-req", type=int, default=100)
    parser.add_argument("--max-moves", type=int, default=40)
    parser.add_argument("--mode", choices=["static", "full", "all"], default="all")
    parser.add_argument("--proximity", action="store_true",
                        help="packer par proximité (bâtiment/étage) au lieu du best-fit")
    parser.add_argument("--idle-pool", action="store_true",
                        help="ne pas garder les shifts vides (opérateurs en repos)")
    parser.add_argument("--spatial-swap", action="store_true",
                        help="échange des tâches de même durée pour rapprocher les shifts")
    parser.add_argument("--dump", default=None,
                        help="résidences à dumper, ex: R1,R5,R9")
    parser.add_argument("--dump-file", default=None,
                        help="fichier de sortie du dump détaillé")
    parser.add_argument("--summary-file", default=None,
                        help="fichier de sortie du résumé compact (nécessite --dump)")
    args = parser.parse_args()

    rng = random.Random(args.seed)
    week = generate_week(rng, args.days, args.seconds, args.max_req)

    print("=" * 84)
    print("SCHEDULER TASK-LEVEL — configuration")
    print("=" * 84)
    print(f"Opérateurs          : {N_HOUSEKEEPERS}")
    print(f"Shift capacity      : {SHIFT_CAPACITY} min")
    print(f"Min shift fill      : {MIN_SHIFT_FILL} min")
    print(f"Dimanche sans req.  : {SUNDAY_NO_REQUESTS}")
    sunday_ops = sum(SUNDAY_STATIC_ALLOC.values())
    print(f"Dimanche statique   : {sunday_ops} opérateurs par demi-journée, "
          f"{N_HOUSEKEEPERS - sunday_ops} en repos")
    strategy = "proximity" if args.proximity else "fill"
    print(f"Stratégie packing   : {strategy}")
    print(f"Idle pool           : {'oui' if args.idle_pool else 'non'}")
    print(f"Spatial swap        : {'oui' if args.spatial_swap else 'non'}")
    print()

    modes = ["static", "full"] if args.mode == "all" else [args.mode]
    results = [
        simulate_task_level(
            week,
            mode,
            args.max_moves,
            strategy=strategy,
            idle_pool=args.idle_pool,
            spatial_swap=args.spatial_swap,
        )
        for mode in modes
    ]

    print_summary(results)

    full = next((r for r in results if r.mode == "full"), None)
    if full is not None:
        print_per_residence(full)
        print_sample_shifts(full)

    if args.dump or args.summary_file:
        if not args.dump:
            parser.error("--summary-file nécessite --dump R1,R5,R9")

        target = next((r for r in results if r.mode == "full"), results[0])
        names = [name.strip() for name in args.dump.split(",") if name.strip()]

        if args.dump:
            lines = build_shift_dump(target, names)
            if args.dump_file:
                with open(args.dump_file, "w", encoding="utf-8") as handle:
                    handle.write("\n".join(lines) + "\n")
                print(f"Dump écrit dans {args.dump_file} ({len(lines)} lignes).")
            else:
                print("\n".join(lines))

        if args.summary_file:
            lines = build_shift_summary(target, names)
            with open(args.summary_file, "w", encoding="utf-8") as handle:
                handle.write("\n".join(lines) + "\n")
            print(f"Résumé écrit dans {args.summary_file} ({len(lines)} lignes).")


if __name__ == "__main__":
    main()
