#!/usr/bin/env python3
"""
scheduler_compare.py
====================

Compare réellement trois stratégies de scheduling :

1. batch pur
   - attend le cutoff ;
   - alloue globalement les opérateurs ;
   - packe toutes les tâches d'un coup.

2. online pur
   - traite les requêtes au fil de l'eau ;
   - buffer par résidence/demi-journée ;
   - ouvre un shift dès qu'un buffer atteint OPEN_THRESHOLD ;
   - choisit la résidence avec le plus de demandes en attente ;
   - égalité -> random.

3. hybride
   - online pour décider l'allocation des opérateurs ;
   - batch au cutoff pour re-packer toutes les tâches avec cette allocation.

Le tout sur les mêmes requêtes, le même N, les mêmes common tasks et le même
dimanche statique.

Usage :
    python3 tools/scheduler_compare.py
    python3 tools/scheduler_compare.py --seed 7 --seconds 3 --max-req 50
"""

from __future__ import annotations

import argparse
import itertools
import math
import os
import random
import time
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
    optimize_allocation,
)
from scheduler_task_sim import (
    SUNDAY_STATIC_ALLOC,
    Shift,
    Task,
    assign_common_tasks,
    build_common_tasks,
    build_living_tasks,
    improve_spatial_swaps,
    pack_day_tasks,
    simulate_task_level,
    unit_location,
)

RES_BY_NAME = {r.name: r for r in RESIDENCES}


# Réserve d'opérateurs pour les common tasks, par demi-journée.
# R1-R8 : 4 shifts par demi-journée ; R9-R20 : 2 shifts par demi-journée.
COMMON_RESERVED_PER_HALF = sum(
    math.ceil((res.common_minutes / 2) / SHIFT_CAPACITY)
    for res in RESIDENCES
)


# ---------------------------------------------------------------------------
# Événements
# ---------------------------------------------------------------------------


@dataclass(frozen=True)
class Event:
    day: int
    second: int
    residence: str
    unit_id: int
    slot: str


def generate_events(
    rng: random.Random,
    days: int,
    seconds_per_day: int,
    max_req_per_sec: int,
) -> List[List[Event]]:
    """Même génération que scheduler_sim.generate_week, mais avec le temps."""
    by_day: List[List[Event]] = []

    for day_idx in range(days):
        day_number = day_idx + 1
        is_sunday = SUNDAY_NO_REQUESTS and day_number % 7 == 0
        events: List[Event] = []

        if is_sunday:
            by_day.append(events)
            continue

        for res in RESIDENCES:
            morning_percent = rng.randint(20, 80)
            for second in range(seconds_per_day):
                n = rng.randint(0, max_req_per_sec)
                for _ in range(n):
                    unit_id = rng.randrange(res.units)
                    slot = (
                        "morning"
                        if rng.randrange(100) < morning_percent
                        else "afternoon"
                    )
                    events.append(
                        Event(day_number, second, res.name, unit_id, slot)
                    )

        # Stable : à même seconde, l'ordre de génération est conservé.
        events.sort(key=lambda event: event.second)
        by_day.append(events)

    return by_day


def week_from_events(events_by_day: Sequence[Sequence[Event]]):
    week = []
    for events in events_by_day:
        day_data: Dict[str, List[Tuple[int, str]]] = {
            res.name: [] for res in RESIDENCES
        }
        for event in events:
            day_data[event.residence].append((event.unit_id, event.slot))
        week.append(day_data)
    return week


# ---------------------------------------------------------------------------
# Stats
# ---------------------------------------------------------------------------


@dataclass
class Stats:
    method: str
    living_tasks: int = 0
    accepted_living: int = 0
    rejected_living: int = 0
    common_tasks: int = 0
    rejected_common: int = 0
    shifts: int = 0
    underfilled: int = 0
    total_fill: int = 0
    pairs: int = 0
    same_building_pairs: int = 0
    travel_minutes: int = 0
    valid_days: int = 0
    active_operator_days: int = 0
    avg_minutes_per_operator_day: float = 0.0
    seconds: float = 0.0

    @property
    def coverage(self) -> float:
        return 100 * self.accepted_living / TOTAL_UNITS if TOTAL_UNITS else 0

    @property
    def avg_fill(self) -> float:
        return self.total_fill / self.shifts if self.shifts else 0

    @property
    def spatial_score(self) -> float:
        """% de paires consécutives qui restent dans le même bâtiment."""
        return 100 * self.same_building_pairs / self.pairs if self.pairs else 100

    @property
    def valid_day_rate(self) -> float:
        """% d'opérateur-jours actifs qui atteignent 8h (2 × 240 min)."""
        if not self.active_operator_days:
            return 0.0
        return 100 * self.valid_days / self.active_operator_days


def stats_from_batch(result, elapsed: float) -> Stats:
    pairs, same_building, travel = spatial_metrics(result.all_shifts)
    valid_days, active_days, _work, avg_minutes = daily_work_metrics(
        result.all_shifts
    )
    return Stats(
        method="batch",
        living_tasks=result.total_living_tasks,
        accepted_living=result.accepted_living,
        rejected_living=result.rejected_living,
        common_tasks=result.total_common_tasks,
        rejected_common=result.rejected_common,
        shifts=result.total_shifts,
        underfilled=result.underfilled_shifts,
        total_fill=result.total_fill,
        pairs=pairs,
        same_building_pairs=same_building,
        travel_minutes=travel,
        valid_days=valid_days,
        active_operator_days=active_days,
        avg_minutes_per_operator_day=avg_minutes,
        seconds=elapsed,
    )


def stats_from_shifts(
    method: str,
    shifts: Sequence[Shift],
    living_tasks: int,
    accepted_living: int,
    rejected_living: int,
    common_tasks: int,
    rejected_common: int,
    elapsed: float,
) -> Stats:
    underfilled = sum(
        1
        for shift in shifts
        if shift.day % 7 != 0 and 0 < effective_fill(shift) < MIN_SHIFT_FILL
    )
    pairs, same_building, travel = spatial_metrics(shifts)
    valid_days, active_days, _work, avg_minutes = daily_work_metrics(shifts)
    return Stats(
        method=method,
        living_tasks=living_tasks,
        accepted_living=accepted_living,
        rejected_living=rejected_living,
        common_tasks=common_tasks,
        rejected_common=rejected_common,
        shifts=len(shifts),
        underfilled=underfilled,
        total_fill=sum(shift.fill for shift in shifts),
        pairs=pairs,
        same_building_pairs=same_building,
        travel_minutes=travel,
        valid_days=valid_days,
        active_operator_days=active_days,
        avg_minutes_per_operator_day=avg_minutes,
        seconds=elapsed,
    )


# ---------------------------------------------------------------------------
# Helpers communs
# ---------------------------------------------------------------------------


def distribute_common_tasks(
    common_tasks: Sequence[Task],
) -> Dict[str, List[Task]]:
    """Répartit les common tasks entre matin/après-midi en équilibrant les minutes."""
    buffers: Dict[str, List[Task]] = {"morning": [], "afternoon": []}
    minutes = {"morning": 0, "afternoon": 0}

    for task in sorted(common_tasks, key=lambda t: (-t.duration, t.unit_code)):
        half = "morning" if minutes["morning"] <= minutes["afternoon"] else "afternoon"
        task.half_day = half
        buffers[half].append(task)
        minutes[half] += task.duration

    return buffers


def distribute_common_tasks_by_zone(
    res,
    common_tasks: Sequence[Task],
    allow_morning: bool = True,
    allow_afternoon: bool = True,
) -> Dict[str, List[Task]]:
    """
    Répartit les common tasks entre matin/après-midi, zone par zone.

    Chaque zone doit tenir dans ses shifts : on équilibre les minutes de la
    zone entre les deux demi-journées, sans dépasser 240 min par demi-journée.
    """
    result: Dict[str, List[Task]] = {"morning": [], "afternoon": []}

    for zone in zones_for_residence(res):
        zone_tasks = [
            task for task in common_tasks if task.building in zone
        ]
        zone_tasks.sort(key=lambda task: (-task.duration, task.unit_code))
        minutes = {"morning": 0, "afternoon": 0}

        for task in zone_tasks:
            if not allow_morning:
                half = "afternoon"
            elif not allow_afternoon:
                half = "morning"
            else:
                candidates = [
                    candidate for candidate in ("morning", "afternoon")
                    if minutes[candidate] + task.duration <= SHIFT_CAPACITY
                ]
                if candidates:
                    half = min(candidates, key=lambda h: (minutes[h], h))
                else:
                    half = min(("morning", "afternoon"), key=lambda h: minutes[h])

            task.half_day = half
            result[half].append(task)
            minutes[half] += task.duration

    return result


def buffer_minutes(tasks: Sequence[Task]) -> int:
    return sum(task.duration for task in tasks)


def living_minutes(tasks: Sequence[Task]) -> int:
    return sum(
        task.duration for task in tasks if task.request_id is not None
    )


def location_key(task: Task) -> Tuple[str, int, str]:
    return (task.building, task.floor, task.unit_code)


def order_shift_tasks(shift: Shift) -> None:
    shift.tasks.sort(key=location_key)
    for order, task in enumerate(shift.tasks, start=1):
        task.task_order = order


def travel_minutes_between(a: Task, b: Task) -> int:
    """
    Distance estimée entre deux tâches consécutives.

    - même bâtiment, même étage : 0
    - même bâtiment, étage différent : 1 min / étage (ascenseur)
    - bâtiment différent : 1 min / bâtiment + 1 min / étage
    - plafond : 10 min
    """
    floor_delta = abs(a.floor - b.floor)
    if a.building == b.building:
        return min(10, floor_delta)
    building_delta = abs(ord(a.building) - ord(b.building))
    return min(10, building_delta + floor_delta)


def shift_travel(shift: Shift) -> int:
    """Trajet total interne d'un shift (entre tâches consécutives)."""
    return sum(
        travel_minutes_between(a, b)
        for a, b in zip(shift.tasks, shift.tasks[1:])
    )


def effective_fill(shift: Shift) -> int:
    """Minutes occupées = tâches + trajet."""
    return shift.fill + shift_travel(shift)


def zones_for_residence(res) -> List[List[str]]:
    """Groupe les bâtiments par paquets de 2 : A-B, C-D, E-F, G-H."""
    codes = [chr(ord("A") + i) for i in range(res.buildings)]
    return [codes[i:i + 2] for i in range(0, len(codes), 2)]


def pack_zone_tasks(
    tasks: Sequence[Task],
    n_shifts: int,
    day: int,
    half_day: str,
    residence: str,
    shift_counter: itertools.count,
) -> Tuple[List[Shift], List[Task], List[Task]]:
    """Packing d'une zone : common d'abord, living ensuite, best-fit."""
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

    common = sorted(
        [task for task in tasks if task.request_id is None],
        key=location_key,
    )
    living = sorted(
        [task for task in tasks if task.request_id is not None],
        key=location_key,
    )

    def best_fit(task: Task) -> Shift | None:
        chosen: Shift | None = None
        chosen_remaining = SHIFT_CAPACITY + 1
        for shift in shifts:
            if shift.remaining >= task.duration and shift.remaining < chosen_remaining:
                chosen = shift
                chosen_remaining = shift.remaining
        return chosen

    rejected_common: List[Task] = []
    rejected_living: List[Task] = []

    for task in common:
        shift = best_fit(task)
        if shift is None:
            task.status = "rejected"
            rejected_common.append(task)
            continue
        task.status = "assigned"
        task.shift_id = shift.id
        shift.tasks.append(task)

    for task in living:
        shift = best_fit(task)
        if shift is None:
            task.status = "rejected"
            rejected_living.append(task)
            continue
        task.status = "assigned"
        task.shift_id = shift.id
        shift.tasks.append(task)

    for shift in shifts:
        shift.tasks.sort(key=location_key)
        for order, task in enumerate(shift.tasks, start=1):
            task.task_order = order

    return shifts, rejected_living, rejected_common


def repair_common_tasks(
    shifts: Sequence[Shift],
    rejected_common: Sequence[Task],
) -> List[Task]:
    """
    Réparation ciblée : une common task ne doit jamais être rejetée.

    1. chercher un shift de la même résidence/demi-journée avec de la place ;
    2. sinon, retirer une living task de ce shift et mettre la common task
       à la place ;
    3. retourner les common tasks qui restent impossibles à placer.
    """
    remaining: List[Task] = []

    for common in rejected_common:
        placed = False

        ordered_shifts = sorted(
            shifts,
            key=lambda shift: (
                0 if any(
                    task.building == common.building for task in shift.tasks
                ) else 1,
                shift.remaining,
            ),
        )

        for shift in ordered_shifts:
            if shift.remaining >= common.duration:
                common.status = "assigned"
                common.half_day = shift.half_day
                common.shift_id = shift.id
                shift.tasks.append(common)
                placed = True
                break

        if placed:
            continue

        # Réparation stricte : on peut retirer plusieurs living tasks d'un
        # même shift pour faire tenir la common task.
        best: Tuple[int, int, Shift, List[Task]] | None = None

        for shift in ordered_shifts:
            need = common.duration - shift.remaining
            if need <= 0:
                continue

            living = sorted(
                [task for task in shift.tasks if task.request_id is not None],
                key=lambda task: task.duration,
            )
            victims: List[Task] = []
            freed = 0

            for task in living:
                victims.append(task)
                freed += task.duration
                if freed >= need:
                    break

            if freed < need:
                continue

            candidate = (
                sum(task.duration for task in victims),
                len(victims),
                shift,
                victims,
            )
            if best is None or candidate[:2] < best[:2]:
                best = candidate

        if best is not None:
            _displaced, _count, shift, victims = best
            for victim in victims:
                shift.tasks.remove(victim)
                victim.status = "rejected"
            common.status = "assigned"
            common.half_day = shift.half_day
            common.shift_id = shift.id
            shift.tasks.append(common)
            placed = True

        if not placed:
            remaining.append(common)

    for shift in shifts:
        shift.tasks.sort(key=location_key)
        for order, task in enumerate(shift.tasks, start=1):
            task.task_order = order

    return remaining


def daily_work_metrics(
    shifts: Sequence[Shift],
) -> Tuple[int, int, int, float]:
    """
    Mesure le travail réel des opérateurs, hors dimanche statique.

    Retourne :
    - valid_days : opérateur-jours avec matin >= 210 ET après-midi >= 210 ;
    - active_days : opérateur-jours avec au moins un shift ;
    - total_fill : minutes assignées ;
    - avg_minutes : minutes moyennes par opérateur-jour actif.
    """
    by_day: Dict[int, Dict[str, int]] = {}

    for shift in shifts:
        if shift.day % 7 == 0:
            continue

        entry = by_day.setdefault(
            shift.day,
            {"m": 0, "a": 0, "valid_m": 0, "valid_a": 0, "fill": 0},
        )
        if shift.half_day == "morning":
            entry["m"] += 1
            if effective_fill(shift) >= MIN_SHIFT_FILL:
                entry["valid_m"] += 1
        else:
            entry["a"] += 1
            if effective_fill(shift) >= MIN_SHIFT_FILL:
                entry["valid_a"] += 1
        entry["fill"] += effective_fill(shift)

    valid_days = 0
    active_days = 0
    total_fill = 0

    for entry in by_day.values():
        valid_days += min(entry["valid_m"], entry["valid_a"])
        active_days += max(entry["m"], entry["a"])
        total_fill += entry["fill"]

    avg_minutes = total_fill / active_days if active_days else 0
    return valid_days, active_days, total_fill, avg_minutes


def _try_remove_shift(
    extra: Shift,
    same_half: List[Shift],
    all_shifts: List[Shift],
) -> bool:
    """
    Essaie de supprimer un shift excédentaire.

    - déplace ses tâches vers un autre shift de la même demi-journée/résidence ;
    - rejette les living tasks qui ne rentrent pas ;
    - garde les common tasks si elles ne peuvent pas être déplacées.
    """
    for task in list(extra.tasks):
        targets = [
            shift for shift in same_half
            if shift is not extra
            and shift.residence == extra.residence
            and shift.remaining >= task.duration
        ]
        if targets:
            target = min(targets, key=lambda shift: shift.remaining)
            extra.tasks.remove(task)
            task.shift_id = target.id
            target.tasks.append(task)
            target.tasks.sort(key=location_key)
            for order, target_task in enumerate(target.tasks, start=1):
                target_task.task_order = order
            continue

        if task.request_id is not None:
            extra.tasks.remove(task)
            task.status = "rejected"
            continue

        # Common task impossible à déplacer : on ne peut pas supprimer le shift.
        extra.tasks.sort(key=location_key)
        for order, target_task in enumerate(extra.tasks, start=1):
            target_task.task_order = order
        return False

    same_half.remove(extra)
    all_shifts.remove(extra)
    return True


def apply_pairing(shifts: List[Shift]) -> List[Shift]:
    """
    Règle : si un opérateur travaille le matin, il doit travailler l'après-midi.

    On égalise donc le nombre de shifts non vides matin/après-midi pour
    chaque jour. Si un shift excédentaire contient des common tasks
    impossibles à déplacer, il reste et la règle ne peut pas être respectée.
    """
    by_day: Dict[int, List[Shift]] = {}
    for shift in shifts:
        by_day.setdefault(shift.day, []).append(shift)

    result: List[Shift] = []

    for day in sorted(by_day):
        day_shifts = by_day[day]
        morning = [
            shift for shift in day_shifts
            if shift.half_day == "morning" and shift.tasks
        ]
        afternoon = [
            shift for shift in day_shifts
            if shift.half_day == "afternoon" and shift.tasks
        ]
        empty = [shift for shift in day_shifts if not shift.tasks]

        while len(morning) > len(afternoon):
            extra = min(
                morning,
                key=lambda shift: (
                    shift.fill,
                    sum(1 for task in shift.tasks if task.request_id is not None),
                ),
            )
            if not _try_remove_shift(extra, morning, day_shifts):
                break

        while len(afternoon) > len(morning):
            extra = min(
                afternoon,
                key=lambda shift: (
                    shift.fill,
                    sum(1 for task in shift.tasks if task.request_id is not None),
                ),
            )
            if not _try_remove_shift(extra, afternoon, day_shifts):
                break

        result.extend(morning + afternoon + empty)

    return result


def rebuild_stats(
    method: str,
    shifts: Sequence[Shift],
    living_total: int,
    common_total: int,
    elapsed: float,
) -> Stats:
    accepted_living = sum(
        1 for shift in shifts for task in shift.tasks
        if task.request_id is not None
    )
    assigned_common = sum(
        1 for shift in shifts for task in shift.tasks
        if task.request_id is None
    )
    return stats_from_shifts(
        method,
        shifts,
        living_tasks=living_total,
        accepted_living=accepted_living,
        rejected_living=living_total - accepted_living,
        common_tasks=common_total,
        rejected_common=common_total - assigned_common,
        elapsed=elapsed,
    )


def spatial_metrics(shifts: Sequence[Shift]) -> Tuple[int, int, int]:
    """
    Retourne :
    - nombre de paires consécutives ;
    - nombre de paires dans le même bâtiment ;
    - temps de trajet estimé total.
    """
    pairs = 0
    same_building = 0
    travel = 0

    for shift in shifts:
        for a, b in zip(shift.tasks, shift.tasks[1:]):
            pairs += 1
            if a.building == b.building:
                same_building += 1
            travel += travel_minutes_between(a, b)

    return pairs, same_building, travel


# ---------------------------------------------------------------------------
# Algo 2 (spécification finalisée) : packing séquence-aware + fusion < 210
# ---------------------------------------------------------------------------


def _shift_travel_of(tasks: Sequence[Task]) -> int:
    return sum(travel_minutes_between(a, b) for a, b in zip(tasks, tasks[1:]))


def _sorted_fit(shift: Shift, task: Task):
    """
    Trajet du shift si on ajoute `task` puis qu'on re-trie par localisation.
    Retourne None si fill + trajet > 240, sinon le trajet résultant.
    """
    trial = sorted(list(shift.tasks) + [task], key=location_key)
    tr = _shift_travel_of(trial)
    if sum(t.duration for t in trial) + tr > SHIFT_CAPACITY:
        return None
    return tr


def _place_task(task: Task, same_half: Sequence[Shift], other_half: Sequence[Shift]):
    """
    Insère `task` dans un shift existant (même demi-journée pour une living,
    n'importe laquelle pour une common), en respectant fill + trajet <= 240.
    Retourne True si placée.
    """
    pools = [same_half]
    if task.request_id is None:
        pools.append(other_half)

    best = None  # (trajet, -fill, shift)
    for pool in pools:
        for shift in pool:
            if not shift.tasks:
                continue
            if task.request_id is not None and shift.half_day != task.half_day:
                continue
            tr = _sorted_fit(shift, task)
            if tr is not None:
                key = (tr, -shift.fill)
                if best is None or key < best[0]:
                    best = (key, shift)

    if best is None:
        return False

    _, shift = best
    shift.tasks.append(task)
    shift.tasks.sort(key=location_key)
    task.status = "assigned"
    task.shift_id = shift.id
    task.half_day = shift.half_day
    return True


def enforce_valid_days(shifts: Sequence[Shift]) -> List[Shift]:
    """
    Fusionne les shifts sous-remplis (fill + trajet < 210).

    - living   : déplacée dans la même demi-journée ;
    - common   : déplacée dans n'importe quelle demi-journée ;
    - living non déplaçable  : rejetée (no_valid_shift) ;
    - common non déplaçable  : reste (shift conservé, obligatoire).
    """
    groups: Dict[Tuple[int, str], List[Shift]] = {}
    for shift in shifts:
        groups.setdefault((shift.day, shift.residence), []).append(shift)

    result: List[Shift] = []

    for (day, _res), group in sorted(groups.items()):
        if day % 7 == 0:
            result.extend(group)
            continue

        morning = [s for s in group if s.half_day == "morning"]
        afternoon = [s for s in group if s.half_day == "afternoon"]

        for half_shifts, other in ((morning, afternoon), (afternoon, morning)):
            under = [
                s for s in half_shifts
                if s.tasks and effective_fill(s) < MIN_SHIFT_FILL
            ]
            under.sort(key=lambda s: effective_fill(s))

            for shift in under:
                if not shift.tasks:
                    continue
                tasks = list(shift.tasks)
                shift.tasks = []
                for task in sorted(tasks, key=location_key):
                    if _place_task(task, half_shifts, other):
                        continue
                    if task.request_id is not None:
                        task.status = "rejected"
                        task.shift_id = None
                    else:
                        shift.tasks.append(task)  # common obligatoire, reste ici

                shift.tasks.sort(key=location_key)

        for shift in morning + afternoon:
            if shift.tasks:
                shift.tasks.sort(key=location_key)
                for order, task in enumerate(shift.tasks, start=1):
                    task.task_order = order
                result.append(shift)

    return result


def pack_algo2(
    living: Sequence[Task],
    common: Sequence[Task],
    n_morning: int,
    n_afternoon: int,
    day: int,
    residence: str,
    shift_counter: itertools.count,
    common_first: bool = False,
) -> List[Shift]:
    """
    Packing séquence-aware (Algo 2).

    common_first=False (choix C) : common réservées, living d'abord, common dans
        les trous (déplacement d'une living si nécessaire).
    common_first=True  (choix B) : common d'abord (shifts dédiés), living ensuite.
    Contrainte : fill + trajet <= 240.
    """
    bins: List[Shift] = []
    for half, n in (("morning", n_morning), ("afternoon", n_afternoon)):
        for i in range(n):
            bins.append(
                Shift(
                    id=next(shift_counter),
                    day=day,
                    half_day=half,
                    residence=residence,
                    operator_slot=i + 1,
                )
            )

    def insert(task: Task, candidates: Sequence[Shift]) -> bool:
        best = None
        for shift in candidates:
            if task.request_id is not None and shift.half_day != task.half_day:
                continue
            tr = _sorted_fit(shift, task)
            if tr is not None:
                key = (tr, -shift.fill)
                if best is None or key < best[0]:
                    best = (key, shift)
        if best is None:
            return False
        _, shift = best
        shift.tasks.append(task)
        shift.tasks.sort(key=location_key)
        task.status = "assigned"
        task.shift_id = shift.id
        task.half_day = shift.half_day
        return True

    if common_first:
        # Choix B : common d'abord (shifts dédiés), living ensuite.
        for task in sorted(common, key=lambda t: (-t.duration, t.unit_code)):
            if not insert(task, bins):
                task.status = "rejected"
        for task in sorted(living, key=location_key):
            if not insert(task, bins):
                task.status = "rejected"
    else:
        # Choix C : réserve common, living d'abord, common dans les trous.
        common_minutes = sum(t.duration for t in common)
        total_capacity = (n_morning + n_afternoon) * SHIFT_CAPACITY
        living_cap = max(0, total_capacity - common_minutes)

        living_placed = 0
        for task in sorted(living, key=location_key):
            if living_placed + task.duration > living_cap:
                task.status = "rejected"
                continue
            if insert(task, bins):
                living_placed += task.duration
            else:
                task.status = "rejected"

        for task in sorted(common, key=lambda t: (-t.duration, t.unit_code)):
            if insert(task, bins):
                continue
            placed = False
            for shift in bins:
                victims = sorted(
                    [t for t in shift.tasks if t.request_id is not None],
                    key=lambda t: t.duration,
                )
                for victim in victims:
                    shift.tasks.remove(victim)
                    if insert(task, bins):
                        if not insert(
                            victim,
                            [b for b in bins if b.half_day == victim.half_day],
                        ):
                            victim.status = "rejected"
                            victim.shift_id = None
                        placed = True
                        break
                    shift.tasks.insert(0, victim)
                if placed:
                    break
            if not placed:
                # Dernier recours : common obligatoire, on ouvre un shift en plus.
                half = "morning" if n_morning <= n_afternoon else "afternoon"
                extra = Shift(
                    id=next(shift_counter),
                    day=day,
                    half_day=half,
                    residence=residence,
                    operator_slot=len(bins) + 1,
                )
                bins.append(extra)
                extra.tasks.append(task)
                task.status = "assigned"
                task.shift_id = extra.id
                task.half_day = half

    for shift in bins:
        shift.tasks.sort(key=location_key)
        for order, task in enumerate(shift.tasks, start=1):
            task.task_order = order

    return [shift for shift in bins if shift.tasks]


def simulate_algo2(events_by_day: Sequence[Sequence[Event]], common_first: bool = False):
    """
    Simulation complète selon la spécification Algo 2 :
    allocation (optimize_allocation) + pack_algo2 + fusion < 210.
    """
    task_counter = itertools.count(1)
    shift_counter = itertools.count(1)
    cleaned = {r.name: set() for r in RESIDENCES}
    shifts_all: List[Shift] = []
    living_total = 0
    common_total = 0
    start = time.perf_counter()

    for day_idx, events in enumerate(events_by_day):
        day = day_idx + 1
        if day_idx % 7 == 0:
            cleaned = {r.name: set() for r in RESIDENCES}

        seen = {r.name: set() for r in RESIDENCES}
        living_by_res: Dict[str, List[Task]] = {r.name: [] for r in RESIDENCES}
        common_by_res: Dict[str, List[Task]] = {}
        demand_counts: Dict[str, Tuple[int, int]] = {}

        for event in events:
            if event.unit_id in cleaned[event.residence] or event.unit_id in seen[event.residence]:
                continue
            seen[event.residence].add(event.unit_id)
            res = RES_BY_NAME[event.residence]
            building, floor, code = unit_location(res, event.unit_id)
            task = Task(
                id=next(task_counter),
                day=day,
                half_day=event.slot,
                residence=event.residence,
                dorm_unit_id=event.unit_id,
                unit_code=code,
                building=building,
                floor=floor,
                task_type="apart" if res.unit_duration == 60 else "room",
                duration=res.unit_duration,
                request_id=day * 1_000_000 + event.unit_id,
            )
            living_by_res[event.residence].append(task)
            living_total += 1

        for res in RESIDENCES:
            common_by_res[res.name] = build_common_tasks(res, day, task_counter)
            common_total += len(common_by_res[res.name])
            m = sum(1 for t in living_by_res[res.name] if t.half_day == "morning")
            demand_counts[res.name] = (m, len(living_by_res[res.name]) - m)

        if day % 7 == 0:
            alloc_morning = dict(SUNDAY_STATIC_ALLOC)
            alloc_afternoon = dict(SUNDAY_STATIC_ALLOC)
        else:
            alloc_morning, alloc_afternoon, _ = optimize_allocation(
                BASE_ALLOC, demand_counts, 40
            )

        day_shifts: List[Shift] = []
        for res in RESIDENCES:
            day_shifts.extend(
                pack_algo2(
                    living_by_res[res.name],
                    common_by_res[res.name],
                    alloc_morning[res.name],
                    alloc_afternoon[res.name],
                    day,
                    res.name,
                    shift_counter,
                    common_first=common_first,
                )
            )

        day_shifts = enforce_valid_days(day_shifts)
        shifts_all.extend(day_shifts)

        for res in RESIDENCES:
            for task in living_by_res[res.name]:
                if task.status == "assigned":
                    cleaned[res.name].add(task.dorm_unit_id)

    return shifts_all, living_total, common_total, time.perf_counter() - start


# ---------------------------------------------------------------------------
# Online
# ---------------------------------------------------------------------------


@dataclass
class OnlineState:
    shifts: List[Shift] = field(default_factory=list)
    buffers: Dict[str, Dict[str, List[Task]]] = field(default_factory=dict)
    pending_living: Dict[str, Dict[str, int]] = field(default_factory=dict)
    cleaned_this_week: Dict[str, set[int]] = field(default_factory=dict)
    seen_today: Dict[str, set[int]] = field(default_factory=dict)
    operator_pools: Dict[str, int] = field(
        default_factory=lambda: {
            "morning": N_HOUSEKEEPERS,
            "afternoon": N_HOUSEKEEPERS,
        }
    )
    common_pools: Dict[str, int] = field(
        default_factory=lambda: {
            "morning": COMMON_RESERVED_PER_HALF,
            "afternoon": COMMON_RESERVED_PER_HALF,
        }
    )
    rejected_living: int = 0
    rejected_common: int = 0
    common_total: int = 0


def open_shift_from_buffer(
    state: OnlineState,
    residence: str,
    half_day: str,
    shift_counter: itertools.count,
) -> bool:
    buffer = state.buffers[residence][half_day]
    if not buffer:
        return False

    pool = state.operator_pools[half_day]
    if pool <= 0:
        return False

    common = sorted(
        [task for task in buffer if task.request_id is None],
        key=location_key,
    )
    living = sorted(
        [task for task in buffer if task.request_id is not None],
        key=location_key,
    )

    shift = Shift(
        id=next(shift_counter),
        day=common[0].day if common else living[0].day,
        half_day=half_day,
        residence=residence,
        operator_slot=N_HOUSEKEEPERS - pool + 1,
    )

    remaining: List[Task] = []

    # Living tasks d'abord : on ouvre le shift parce qu'il y a de la demande.
    for task in living:
        if shift.remaining >= task.duration:
            task.status = "assigned"
            task.shift_id = shift.id
            shift.tasks.append(task)
        else:
            remaining.append(task)

    # Puis les common tasks pour remplir le reste.
    for task in common:
        if shift.remaining >= task.duration:
            task.status = "assigned"
            task.shift_id = shift.id
            shift.tasks.append(task)
        else:
            remaining.append(task)

    if not shift.tasks:
        return False

    order_shift_tasks(shift)
    state.buffers[residence][half_day] = remaining
    state.pending_living[residence][half_day] = sum(
        1 for task in remaining if task.request_id is not None
    )

    for task in shift.tasks:
        if task.request_id is not None and task.dorm_unit_id is not None:
            state.cleaned_this_week[residence].add(task.dorm_unit_id)

    state.operator_pools[half_day] -= 1
    state.shifts.append(shift)
    return True


def open_common_shifts_if_needed(
    state: OnlineState,
    residence: str,
    half_day: str,
    shift_counter: itertools.count,
) -> None:
    """Ouvre des shifts pour les common tasks restantes, même sous-remplis."""
    while state.common_pools[half_day] > 0:
        buffer = state.buffers[residence][half_day]
        common = [task for task in buffer if task.request_id is None]
        if not common:
            return

        pool = state.common_pools[half_day]
        shift = Shift(
            id=next(shift_counter),
            day=common[0].day,
            half_day=half_day,
            residence=residence,
            operator_slot=N_HOUSEKEEPERS - pool + 1,
        )
        remaining: List[Task] = []
        for task in sorted(common, key=location_key):
            if shift.remaining >= task.duration:
                task.status = "assigned"
                task.shift_id = shift.id
                shift.tasks.append(task)
            else:
                remaining.append(task)

        if not shift.tasks:
            break

        order_shift_tasks(shift)
        # On garde aussi les living restants dans le buffer.
        living_remaining = [
            task for task in buffer if task.request_id is not None
        ]
        state.buffers[residence][half_day] = remaining + living_remaining
        state.pending_living[residence][half_day] = len(living_remaining)
        state.common_pools[half_day] -= 1
        state.shifts.append(shift)


def open_available_shifts(
    state: OnlineState,
    rng: random.Random,
    threshold: int,
    shift_counter: itertools.count,
) -> None:
    """
    Ouvre les shifts demandés.

    Règle de choix :
    - résidence/demi-journée avec le plus de demandes living en attente ;
    - égalité -> random.
    """
    while True:
        candidates: List[Tuple[str, str, int]] = []

        for res in RESIDENCES:
            for half_day in ("morning", "afternoon"):
                if state.operator_pools[half_day] <= 0:
                    continue
                buffer = state.buffers[res.name][half_day]
                pending = state.pending_living[res.name][half_day]
                if pending > 0 and living_minutes(buffer) >= threshold:
                    candidates.append((res.name, half_day, pending))

        if not candidates:
            return

        max_pending = max(item[2] for item in candidates)
        tied = [item for item in candidates if item[2] == max_pending]
        residence, half_day, _ = rng.choice(tied)

        if not open_shift_from_buffer(
            state, residence, half_day, shift_counter
        ):
            return


def build_sunday_static_online(
    state: OnlineState,
    day: int,
    shift_counter: itertools.count,
    task_counter: itertools.count,
) -> int:
    """Construit le plan statique du dimanche. Retourne le nombre de common tasks."""
    common_count = 0
    for res in RESIDENCES:
        common_tasks = build_common_tasks(res, day, task_counter)
        common_count += len(common_tasks)
        n_morning = SUNDAY_STATIC_ALLOC[res.name]
        n_afternoon = SUNDAY_STATIC_ALLOC[res.name]
        shifts, _rejected_living, rejected_common = pack_day_tasks(
            [],
            common_tasks,
            n_morning,
            n_afternoon,
            day,
            res.name,
            shift_counter,
            strategy="proximity",
        )
        state.shifts.extend(shifts)
        state.rejected_common += len(rejected_common)
    return common_count


def simulate_online(
    events_by_day: Sequence[Sequence[Event]],
    rng: random.Random,
    threshold: int = MIN_SHIFT_FILL,
) -> Tuple[Stats, Dict[int, Dict[str, Tuple[int, int]]], List[Shift]]:
    start = time.perf_counter()
    state = OnlineState()
    task_counter = itertools.count(1)
    shift_counter = itertools.count(1)
    allocation: Dict[int, Dict[str, Tuple[int, int]]] = {}

    for res in RESIDENCES:
        state.buffers[res.name] = {"morning": [], "afternoon": []}
        state.pending_living[res.name] = {"morning": 0, "afternoon": 0}
        state.cleaned_this_week[res.name] = set()

    living_total = 0
    accepted_living = 0
    common_total = 0

    for day_idx, events in enumerate(events_by_day):
        day = day_idx + 1

        # Une femme de ménage peut travailler le matin ET l'après-midi.
        # Donc on a N opérateurs disponibles dans chaque demi-journée.
        state.operator_pools = {
            "morning": N_HOUSEKEEPERS - COMMON_RESERVED_PER_HALF,
            "afternoon": N_HOUSEKEEPERS - COMMON_RESERVED_PER_HALF,
        }
        state.common_pools = {
            "morning": COMMON_RESERVED_PER_HALF,
            "afternoon": COMMON_RESERVED_PER_HALF,
        }

        if day_idx % 7 == 0:
            for res in RESIDENCES:
                state.cleaned_this_week[res.name] = set()

        # Dimanche : plan statique, aucun événement living.
        if day % 7 == 0:
            common_total += build_sunday_static_online(
                state, day, shift_counter, task_counter
            )
            allocation[day] = {
                res.name: (
                    SUNDAY_STATIC_ALLOC[res.name],
                    SUNDAY_STATIC_ALLOC[res.name],
                )
                for res in RESIDENCES
            }
            continue

        state.seen_today = {res.name: set() for res in RESIDENCES}

        # Pré-chargement des common tasks.
        for res in RESIDENCES:
            common_tasks = build_common_tasks(res, day, task_counter)
            common_total += len(common_tasks)
            distributed = distribute_common_tasks(common_tasks)
            for half_day in ("morning", "afternoon"):
                state.buffers[res.name][half_day].extend(distributed[half_day])

        # Arrivées.
        for event in events:
            res = event.residence
            unit_id = event.unit_id

            if unit_id in state.cleaned_this_week[res]:
                continue
            if unit_id in state.seen_today[res]:
                continue

            state.seen_today[res].add(unit_id)
            living_total += 1

            task = Task(
                id=next(task_counter),
                day=day,
                half_day=event.slot,
                residence=res,
                dorm_unit_id=unit_id,
                unit_code=f"{res}-{unit_id}",
                building="?",
                floor=0,
                task_type="living",
                duration=60 if res in {"R1", "R2", "R3", "R4"} else 30,
                request_id=day * 1_000_000 + unit_id,
            )

            # On récupère la vraie localisation.
            from scheduler_task_sim import unit_location

            res_obj = next(r for r in RESIDENCES if r.name == res)
            building, floor, code = unit_location(res_obj, unit_id)
            task.building = building
            task.floor = floor
            task.unit_code = code
            task.task_type = "apart" if res_obj.unit_duration == 60 else "room"

            state.buffers[res][event.slot].append(task)
            state.pending_living[res][event.slot] += 1

            open_available_shifts(state, rng, threshold, shift_counter)

        # Cutoff : on ouvre les buffers qui atteignent MIN_SHIFT_FILL.
        open_available_shifts(state, rng, MIN_SHIFT_FILL, shift_counter)

        # Les common tasks sont obligatoires : on les place AVANT de vider
        # les derniers living.
        for res in RESIDENCES:
            for half_day in ("morning", "afternoon"):
                open_common_shifts_if_needed(
                    state, res.name, half_day, shift_counter
                )

        # Les opérateurs réservés aux common tasks et non utilisés sont
        # libérés pour les living restants.
        for half_day in ("morning", "afternoon"):
            state.operator_pools[half_day] += state.common_pools[half_day]
            state.common_pools[half_day] = 0

        # Puis on vide les living restants, même si < MIN_SHIFT_FILL.
        # Règle : plus de demandes en attente, égalité -> random.
        while True:
            candidates: List[Tuple[str, str, int]] = []
            for res in RESIDENCES:
                for half_day in ("morning", "afternoon"):
                    if state.operator_pools[half_day] <= 0:
                        continue
                    pending = state.pending_living[res.name][half_day]
                    if pending > 0:
                        candidates.append((res.name, half_day, pending))

            if not candidates:
                break

            max_pending = max(item[2] for item in candidates)
            tied = [item for item in candidates if item[2] == max_pending]
            residence, half_day, _ = rng.choice(tied)

            if not open_shift_from_buffer(
                state, residence, half_day, shift_counter
            ):
                break

        # Ce qui reste est rejeté.
        for res in RESIDENCES:
            for half_day in ("morning", "afternoon"):
                remaining = state.buffers[res.name][half_day]
                state.rejected_living += sum(
                    1 for task in remaining if task.request_id is not None
                )
                state.rejected_common += sum(
                    1 for task in remaining if task.request_id is None
                )
                state.buffers[res.name][half_day] = []
                state.pending_living[res.name][half_day] = 0

        # Allocation online de la journée.
        allocation[day] = {}
        for res in RESIDENCES:
            n_m = sum(
                1
                for shift in state.shifts
                if shift.day == day
                and shift.residence == res.name
                and shift.half_day == "morning"
            )
            n_a = sum(
                1
                for shift in state.shifts
                if shift.day == day
                and shift.residence == res.name
                and shift.half_day == "afternoon"
            )
            allocation[day][res.name] = (n_m, n_a)

    # Reset du pool pour les stats finales : on ne recompte pas.
    for shift in state.shifts:
        accepted_living += sum(
            1 for task in shift.tasks if task.request_id is not None
        )

    elapsed = time.perf_counter() - start
    stats = stats_from_shifts(
        "online",
        state.shifts,
        living_tasks=living_total,
        accepted_living=accepted_living,
        rejected_living=state.rejected_living,
        common_tasks=common_total,
        rejected_common=state.rejected_common,
        elapsed=elapsed,
    )
    return stats, allocation, state.shifts


# ---------------------------------------------------------------------------
# Hybride : allocation online + packing batch
# ---------------------------------------------------------------------------


def simulate_hybrid(
    events_by_day: Sequence[Sequence[Event]],
    allocation: Dict[int, Dict[str, Tuple[int, int]]],
    spatial_swap: bool = False,
) -> Tuple[Stats, List[Shift]]:
    start = time.perf_counter()
    task_counter = itertools.count(1)
    shift_counter = itertools.count(1)
    cleaned_this_week: Dict[str, set[int]] = {
        res.name: set() for res in RESIDENCES
    }

    shifts_all: List[Shift] = []
    living_total = 0
    accepted_living = 0
    rejected_living = 0
    common_total = 0
    rejected_common = 0

    for day_idx, events in enumerate(events_by_day):
        day = day_idx + 1

        if day_idx % 7 == 0:
            cleaned_this_week = {res.name: set() for res in RESIDENCES}

        if day % 7 == 0:
            for res in RESIDENCES:
                common_tasks = build_common_tasks(res, day, task_counter)
                common_total += len(common_tasks)
                shifts, _rej_l, rej_c = pack_day_tasks(
                    [],
                    common_tasks,
                    SUNDAY_STATIC_ALLOC[res.name],
                    SUNDAY_STATIC_ALLOC[res.name],
                    day,
                    res.name,
                    shift_counter,
                    strategy="proximity",
                )
                shifts_all.extend(shifts)
                rejected_common += len(rej_c)
            continue

        # Reconstruction des candidats du jour.
        candidates_by_res: Dict[str, Dict[int, str]] = {
            res.name: {} for res in RESIDENCES
        }
        for event in events:
            res = event.residence
            if event.unit_id in cleaned_this_week[res]:
                continue
            if event.unit_id in candidates_by_res[res]:
                continue
            candidates_by_res[res][event.unit_id] = event.slot

        for res in RESIDENCES:
            living_tasks = build_living_tasks(
                res, candidates_by_res[res.name], day, task_counter
            )
            common_tasks = build_common_tasks(res, day, task_counter)
            living_total += len(living_tasks)
            common_total += len(common_tasks)

            n_m, n_a = allocation.get(day, {}).get(
                res.name, (BASE_ALLOC[res.name], BASE_ALLOC[res.name])
            )

            # Le batch de fin doit au moins pouvoir couvrir les common tasks.
            min_common_half = math.ceil(
                (res.common_minutes / 2) / SHIFT_CAPACITY
            )
            n_m = max(n_m, min_common_half)
            n_a = max(n_a, min_common_half)

            shifts, rej_l, rej_c = pack_day_tasks(
                living_tasks,
                common_tasks,
                n_m,
                n_a,
                day,
                res.name,
                shift_counter,
                strategy="proximity",
            )
            if not shifts:
                # Aucun shift : toutes les living sont rejetées.
                rejected_living += len(
                    [t for t in living_tasks if t.status == "rejected"]
                )
                rejected_common += len(rej_c)
                continue

            shifts = [shift for shift in shifts if shift.tasks]
            shifts_all.extend(shifts)
            accepted_living += sum(
                1 for task in living_tasks if task.status == "assigned"
            )
            rejected_living += sum(
                1 for task in living_tasks if task.status == "rejected"
            )
            rejected_common += len(rej_c)

            for task in living_tasks:
                if task.status == "assigned" and task.dorm_unit_id is not None:
                    cleaned_this_week[res.name].add(task.dorm_unit_id)

    if spatial_swap:
        improve_spatial_swaps(shifts_all)

    elapsed = time.perf_counter() - start
    stats = stats_from_shifts(
        "hybrid",
        shifts_all,
        living_tasks=living_total,
        accepted_living=accepted_living,
        rejected_living=rejected_living,
        common_tasks=common_total,
        rejected_common=rejected_common,
        elapsed=elapsed,
    )
    return stats, shifts_all


# ---------------------------------------------------------------------------
# Zone packing
# ---------------------------------------------------------------------------


def distribute_shifts(
    n_total: int,
    weights: Dict[Tuple[str, ...], int],
) -> Dict[Tuple[str, ...], int]:
    """Répartit n_total shifts entre zones proportionnellement aux minutes."""
    total_weight = sum(weights.values())
    if n_total <= 0 or total_weight <= 0:
        return {key: 0 for key in weights}

    alloc = {
        key: (n_total * weight) // total_weight
        for key, weight in weights.items()
    }
    remaining = n_total - sum(alloc.values())
    ranked = sorted(
        weights,
        key=lambda key: (-((n_total * weights[key]) % total_weight), key),
    )
    for key in ranked[:remaining]:
        alloc[key] += 1
    return alloc


def simulate_zone(
    events_by_day: Sequence[Sequence[Event]],
    spatial_swap: bool = False,
    overflow: bool = False,
) -> Tuple[Stats, List[Shift]]:
    """
    Batch global pour les opérateurs, puis packing par zones de 2 bâtiments.

    - l'allocation des opérateurs reste globale (comme le batch) ;
    - les tâches sont ensuite réparties dans les zones ;
    - chaque zone est packée séparément.
    """
    start = time.perf_counter()
    task_counter = itertools.count(1)
    shift_counter = itertools.count(1)
    cleaned_this_week: Dict[str, set[int]] = {
        res.name: set() for res in RESIDENCES
    }

    shifts_all: List[Shift] = []
    living_total = 0
    accepted_living = 0
    rejected_living = 0
    common_total = 0
    rejected_common = 0

    for day_idx, events in enumerate(events_by_day):
        day = day_idx + 1

        if day_idx % 7 == 0:
            cleaned_this_week = {res.name: set() for res in RESIDENCES}

        # Dimanche : commun uniquement, une zone = un shift par demi-journée.
        if day % 7 == 0:
            for res in RESIDENCES:
                common_tasks = build_common_tasks(res, day, task_counter)
                common_total += len(common_tasks)
                distributed = distribute_common_tasks_by_zone(res, common_tasks)
                zones = zones_for_residence(res)

                for half_day in ("morning", "afternoon"):
                    zone_tasks_by_zone: Dict[Tuple[str, ...], List[Task]] = {}
                    for zone in zones:
                        tasks = [
                            task for task in distributed[half_day]
                            if task.building in zone
                        ]
                        if tasks:
                            zone_tasks_by_zone[tuple(zone)] = tasks

                    weights = {
                        key: sum(task.duration for task in tasks)
                        for key, tasks in zone_tasks_by_zone.items()
                    }
                    alloc = distribute_shifts(
                        SUNDAY_STATIC_ALLOC[res.name], weights
                    )

                    for key, tasks in zone_tasks_by_zone.items():
                        n_shifts = alloc.get(key, 0)
                        if n_shifts <= 0:
                            continue
                        shifts, _rej_l, rej_c = pack_zone_tasks(
                            tasks, n_shifts, day, half_day, res.name, shift_counter
                        )
                        shifts_all.extend([s for s in shifts if s.tasks])
                        rejected_common += len(rej_c)
            continue

        # Construction des demandes du jour.
        candidates_by_res: Dict[str, Dict[int, str]] = {
            res.name: {} for res in RESIDENCES
        }
        for event in events:
            res = event.residence
            if event.unit_id in cleaned_this_week[res]:
                continue
            if event.unit_id in candidates_by_res[res]:
                continue
            candidates_by_res[res][event.unit_id] = event.slot

        living_by_res: Dict[str, List[Task]] = {}
        common_by_res: Dict[str, List[Task]] = {}
        demand_counts: Dict[str, Tuple[int, int]] = {}

        for res in RESIDENCES:
            living_tasks = build_living_tasks(
                res, candidates_by_res[res.name], day, task_counter
            )
            common_tasks = build_common_tasks(res, day, task_counter)
            living_total += len(living_tasks)
            common_total += len(common_tasks)
            living_by_res[res.name] = living_tasks
            common_by_res[res.name] = common_tasks

            morning = sum(
                1 for task in living_tasks if task.half_day == "morning"
            )
            demand_counts[res.name] = (morning, len(living_tasks) - morning)

        # Allocation globale des opérateurs, comme le batch.
        alloc_morning, alloc_afternoon, _moves = optimize_allocation(
            BASE_ALLOC, demand_counts, 40
        )

        for res in RESIDENCES:
            living_tasks = living_by_res[res.name]
            common_tasks = common_by_res[res.name]

            morning_living_minutes = sum(
                task.duration for task in living_tasks
                if task.half_day == "morning"
            )
            afternoon_living_minutes = sum(
                task.duration for task in living_tasks
                if task.half_day == "afternoon"
            )

            assign_common_tasks(
                common_tasks,
                alloc_morning[res.name],
                alloc_afternoon[res.name],
                morning_living_minutes,
                afternoon_living_minutes,
            )

            zones = zones_for_residence(res)
            res_shifts: List[Shift] = []
            res_rejected_common: List[Task] = []
            res_living_total = 0

            for half_day in ("morning", "afternoon"):
                half_living = [
                    task for task in living_tasks
                    if task.half_day == half_day
                ]
                res_living_total += len(half_living)
                half_common = [
                    task for task in common_tasks
                    if task.half_day == half_day
                ]

                zone_tasks_by_zone: Dict[Tuple[str, ...], List[Task]] = {}
                for zone in zones:
                    tasks = [
                        task for task in half_living + half_common
                        if task.building in zone
                    ]
                    if tasks:
                        zone_tasks_by_zone[tuple(zone)] = tasks

                weights = {
                    key: sum(task.duration for task in tasks)
                    for key, tasks in zone_tasks_by_zone.items()
                }
                n_total = (
                    alloc_morning[res.name]
                    if half_day == "morning"
                    else alloc_afternoon[res.name]
                )
                alloc = distribute_shifts(n_total, weights)

                # Si une zone avec des common tasks n'a aucun shift, on fusionne
                # ses tâches dans une zone voisine qui a un shift.
                for key, tasks in list(zone_tasks_by_zone.items()):
                    has_common = any(
                        task.request_id is None for task in tasks
                    )
                    if has_common and alloc.get(key, 0) <= 0:
                        donors = [
                            donor for donor, count in alloc.items()
                            if count > 0
                        ]
                        if donors:
                            donor = max(donors, key=lambda k: alloc[k])
                            zone_tasks_by_zone[donor].extend(tasks)
                            zone_tasks_by_zone[key] = []

                half_shifts: List[Shift] = []

                for key, tasks in zone_tasks_by_zone.items():
                    n_shifts = alloc.get(key, 0)
                    if n_shifts <= 0:
                        continue

                    shifts, _rej_l, rej_c = pack_zone_tasks(
                        tasks,
                        n_shifts,
                        day,
                        half_day,
                        res.name,
                        shift_counter,
                    )

                    half_shifts.extend([s for s in shifts if s.tasks])
                    res_rejected_common.extend(rej_c)

                if overflow:
                    # Hybrid 2.0 : une living task qui ne rentre pas dans sa
                    # zone peut déborder vers un autre shift de la même
                    # résidence/demi-journée.
                    for task in half_living:
                        if task.status == "assigned":
                            continue

                        targets = [
                            shift for shift in half_shifts
                            if shift.remaining >= task.duration
                        ]
                        if not targets:
                            task.status = "rejected"
                            continue

                        target = min(targets, key=lambda shift: shift.remaining)
                        task.status = "assigned"
                        task.shift_id = target.id
                        target.tasks.append(task)

                    for shift in half_shifts:
                        shift.tasks.sort(key=location_key)
                        for order, task in enumerate(shift.tasks, start=1):
                            task.task_order = order

                res_shifts.extend(half_shifts)

            # Réparation des common tasks sur les deux demi-journées.
            res_rejected_common = repair_common_tasks(
                res_shifts, res_rejected_common
            )

            if res_rejected_common and os.environ.get("DEBUG_COMMON"):
                print(
                    "DEBUG common remaining:",
                    f"day={day} res={res.name}",
                    f"rejected={[(t.unit_code, t.duration, t.building) for t in res_rejected_common]}",
                    f"shifts={[(s.half_day, s.fill, sum(1 for t in s.tasks if t.request_id is None)) for s in res_shifts if s.tasks]}"
                )

            shifts_all.extend(res_shifts)
            accepted_res = sum(
                1 for shift in res_shifts for task in shift.tasks
                if task.request_id is not None
            )
            accepted_living += accepted_res
            rejected_living += res_living_total - accepted_res
            rejected_common += len(res_rejected_common)

            for shift in res_shifts:
                for task in shift.tasks:
                    if task.request_id is not None and task.dorm_unit_id is not None:
                        cleaned_this_week[res.name].add(task.dorm_unit_id)

    if spatial_swap:
        improve_spatial_swaps(shifts_all)

    elapsed = time.perf_counter() - start
    stats = stats_from_shifts(
        "zone",
        shifts_all,
        living_tasks=living_total,
        accepted_living=accepted_living,
        rejected_living=rejected_living,
        common_tasks=common_total,
        rejected_common=rejected_common,
        elapsed=elapsed,
    )
    return stats, shifts_all


# ---------------------------------------------------------------------------
# Affichage
# ---------------------------------------------------------------------------


def print_sample_shift(method: str, shifts: Sequence[Shift]) -> None:
    candidates = [
        shift for shift in shifts
        if shift.day % 7 != 0 and shift.tasks
    ]
    if not candidates:
        return

    mixed = [
        shift for shift in candidates
        if any(task.request_id is not None for task in shift.tasks)
        and any(task.request_id is None for task in shift.tasks)
    ]
    pool = mixed or candidates
    shift = pool[0]

    print("=" * 100)
    print(f"EXEMPLE DE SHIFT — {method.upper()}")
    print("=" * 100)
    print(
        f"Shift #{shift.id} | {shift.residence} | jour {shift.day} | "
        f"{shift.half_day} | fill {shift.fill}/{shift.capacity}"
    )
    for task in shift.tasks:
        kind = "living" if task.request_id is not None else "common"
        print(
            f"  {task.task_order:>2}. {task.unit_code:<14} "
            f"{task.task_type:<8} {task.duration:>2} min  ({kind})"
        )
    print()


def print_comparison(stats: Sequence[Stats]) -> None:
    print("=" * 100)
    print("COMPARAISON DES STRATÉGIES")
    print("=" * 100)
    print(
        f"{'Méthode':<10} {'Couv.':>8} {'C.Rej':>7} {'Shifts':>7} "
        f"{'Under':>7} {'AvgFill':>8} {'Spatial':>8} {'Trajet':>8} "
        f"{'Active':>7} {'Valid':>6} {'Invalid':>7} {'Valid%':>7} {'Temps':>7}"
    )
    for stat in stats:
        invalid_days = stat.active_operator_days - stat.valid_days
        print(
            f"{stat.method:<10} {stat.coverage:>7.1f}% "
            f"{stat.rejected_common:>7} {stat.shifts:>7} "
            f"{stat.underfilled:>7} {stat.avg_fill:>8.1f} "
            f"{stat.spatial_score:>7.1f}% {stat.travel_minutes:>8} "
            f"{stat.active_operator_days:>7} {stat.valid_days:>6} "
            f"{invalid_days:>7} {stat.valid_day_rate:>6.1f}% "
            f"{stat.seconds:>6.2f}s"
        )
    print()
    print("Under  = shifts avec 0 < (fill + trajet) < 210 min, hors dimanche.")
    print("Active = opérateur-jours avec au moins un shift, hors dimanche.")
    print("Valid  = opérateur-jours avec (fill+trajet) matin >= 210 ET après-midi >= 210.")
    print("Invalid= Active - Valid = opérateur-jours avec au moins une demi-journée < 210.")
    print("Valid% = Valid / Active.")
    print("Spatial = % de paires consécutives dans le même bâtiment (plus haut = mieux).")
    print("Trajet  = minutes estimées : même bâtiment = 1 min/étage ;")
    print("          bâtiment différent = 1 min/bâtiment + 1 min/étage, plafond 10 min.")
    print()

    by_name = {stat.method: stat for stat in stats}
    if "batch" in by_name and "online" in by_name:
        batch = by_name["batch"]
        online = by_name["online"]
        hybrid = by_name.get("hybride")

        print("Écarts vs batch :")
        print(
            f"  online : {online.accepted_living - batch.accepted_living:+d} "
            f"unités, {online.underfilled - batch.underfilled:+d} underfilled"
        )
        if hybrid is not None:
            print(
                f"  hybride: {hybrid.accepted_living - batch.accepted_living:+d} "
                f"unités, {hybrid.underfilled - batch.underfilled:+d} underfilled"
            )
        zone = by_name.get("zone")
        if zone is not None:
            print(
                f"  zone   : {zone.accepted_living - batch.accepted_living:+d} "
                f"unités, {zone.underfilled - batch.underfilled:+d} underfilled"
            )
        hybrid2 = by_name.get("hybride2")
        if hybrid2 is not None:
            print(
                f"  hybride2: {hybrid2.accepted_living - batch.accepted_living:+d} "
                f"unités, {hybrid2.underfilled - batch.underfilled:+d} underfilled"
            )
        print()


# ---------------------------------------------------------------------------
# Main
# ---------------------------------------------------------------------------


def print_compact_dump(shifts: Sequence[Shift], residences: Sequence[str]) -> None:
    """Dump compact : un shift par ligne — fill + trajet = effectif, * = common."""
    for res in residences:
        print(f"\n===== {res} =====")
        for day in range(1, 8):
            for half, tag in (("morning", "M"), ("afternoon", "A")):
                ss = [
                    s for s in shifts
                    if s.day == day and s.half_day == half
                    and s.residence == res and s.tasks
                ]
                if not ss:
                    print(f"J{day} {tag}: -")
                    continue
                for i, s in enumerate(ss, 1):
                    trav = shift_travel(s)
                    toks = []
                    for t in s.tasks:
                        mark = "*" if t.request_id is None else " "
                        toks.append(f"{t.unit_code}{mark}({t.duration})")
                    print(
                        f"J{day} {tag} #{i:<2} | {s.fill:>3}+{trav:>2}={effective_fill(s):>3}"
                        f" | {' '.join(toks)}"
                    )


def main() -> None:
    parser = argparse.ArgumentParser(description="Compare online / batch / hybride")
    parser.add_argument("--seed", type=int, default=42)
    parser.add_argument("--days", type=int, default=7)
    parser.add_argument("--seconds", type=int, default=10)
    parser.add_argument("--max-req", type=int, default=100)
    parser.add_argument("--max-moves", type=int, default=40)
    parser.add_argument("--spatial-swap", action="store_true",
                        help="échange des tâches de même durée après packing")
    parser.add_argument("--show-shifts", action="store_true",
                        help="affiche un exemple de shift pour chaque méthode")
    parser.add_argument("--dump", type=str, default=None, metavar="METHOD",
                        help="dump compact des shifts (batch|online|hybride|zone|hybride2|algo2|algo2-B)")
    args = parser.parse_args()

    rng = random.Random(args.seed)
    events_by_day = generate_events(
        rng, args.days, args.seconds, args.max_req
    )

    print("=" * 100)
    print("CONFIGURATION")
    print("=" * 100)
    print(f"Opérateurs        : {N_HOUSEKEEPERS}")
    print(f"Shift capacity    : {SHIFT_CAPACITY} min")
    print(f"Min shift fill    : {MIN_SHIFT_FILL} min")
    print(f"Seed              : {args.seed}")
    print(f"Jours             : {args.days}")
    print(f"Seconds/day       : {args.seconds}")
    print(f"Max req/sec       : {args.max_req}")
    print()

    # Batch
    batch_start = time.perf_counter()
    week = week_from_events(events_by_day)
    batch_result = simulate_task_level(
        week,
        "full",
        args.max_moves,
        strategy="proximity",
        idle_pool=True,
        spatial_swap=args.spatial_swap,
    )
    batch_elapsed = time.perf_counter() - batch_start
    batch_shifts = apply_pairing(batch_result.all_shifts)
    batch_stats = rebuild_stats(
        "batch",
        batch_shifts,
        batch_result.total_living_tasks,
        batch_result.total_common_tasks,
        batch_elapsed,
    )

    # Online
    online_rng = random.Random(args.seed * 7919 + 17)
    online_stats, online_allocation, online_shifts = simulate_online(
        events_by_day, online_rng
    )
    online_elapsed = online_stats.seconds
    online_shifts = apply_pairing(online_shifts)
    online_stats = rebuild_stats(
        "online",
        online_shifts,
        online_stats.living_tasks,
        online_stats.common_tasks,
        online_elapsed,
    )

    # Hybride
    hybrid_stats, hybrid_shifts = simulate_hybrid(
        events_by_day,
        online_allocation,
        spatial_swap=args.spatial_swap,
    )
    hybrid_elapsed = hybrid_stats.seconds
    hybrid_shifts = apply_pairing(hybrid_shifts)
    hybrid_stats = rebuild_stats(
        "hybride",
        hybrid_shifts,
        hybrid_stats.living_tasks,
        hybrid_stats.common_tasks,
        hybrid_elapsed,
    )

    # Zone packing
    zone_stats, zone_shifts = simulate_zone(
        events_by_day, spatial_swap=args.spatial_swap
    )
    zone_elapsed = zone_stats.seconds
    zone_shifts = apply_pairing(zone_shifts)
    zone_stats = rebuild_stats(
        "zone",
        zone_shifts,
        zone_stats.living_tasks,
        zone_stats.common_tasks,
        zone_elapsed,
    )

    # Hybride 2.0 : zone packing + overflow cross-zone + batch allocation
    hybrid2_stats, hybrid2_shifts = simulate_zone(
        events_by_day,
        spatial_swap=args.spatial_swap,
        overflow=True,
    )
    hybrid2_elapsed = hybrid2_stats.seconds
    hybrid2_shifts = apply_pairing(hybrid2_shifts)
    hybrid2_stats = rebuild_stats(
        "hybride2",
        hybrid2_shifts,
        hybrid2_stats.living_tasks,
        hybrid2_stats.common_tasks,
        hybrid2_elapsed,
    )

    # Algo 2 : packing séquence-aware (fill + trajet <= 240) + fusion < 210
    algo2_shifts, algo2_living, algo2_common, algo2_elapsed = simulate_algo2(
        events_by_day
    )
    algo2_shifts = apply_pairing(algo2_shifts)
    algo2_stats = rebuild_stats(
        "algo2",
        algo2_shifts,
        algo2_living,
        algo2_common,
        algo2_elapsed,
    )

    # Algo 2 variante "common d'abord" (choix B)
    algo2b_shifts, algo2b_living, algo2b_common, algo2b_elapsed = simulate_algo2(
        events_by_day, common_first=True
    )
    algo2b_shifts = apply_pairing(algo2b_shifts)
    algo2b_stats = rebuild_stats(
        "algo2-B",
        algo2b_shifts,
        algo2b_living,
        algo2b_common,
        algo2b_elapsed,
    )

    if args.dump:
        method_shifts = {
            "batch": batch_shifts,
            "online": online_shifts,
            "hybride": hybrid_shifts,
            "zone": zone_shifts,
            "hybride2": hybrid2_shifts,
            "algo2": algo2_shifts,
            "algo2-B": algo2b_shifts,
        }
        if args.dump not in method_shifts:
            print(f"Méthode inconnue : {args.dump}")
            return
        print("=" * 100)
        print(f"COMPACT DUMP — {args.dump} — seed {args.seed}")
        print("Format : fill + trajet = effectif, * = common")
        print_compact_dump(method_shifts[args.dump], ("R1", "R5", "R9"))
        return

    print_comparison(
        [
            batch_stats,
            online_stats,
            hybrid_stats,
            zone_stats,
            hybrid2_stats,
            algo2_stats,
            algo2b_stats,
        ]
    )

    if args.show_shifts:
        print_sample_shift("batch", batch_shifts)
        print_sample_shift("online", online_shifts)
        print_sample_shift("hybride", hybrid_shifts)
        print_sample_shift("zone", zone_shifts)
        print_sample_shift("hybride2", hybrid2_shifts)
        print_sample_shift("algo2", algo2_shifts)
        print_sample_shift("algo2-B", algo2b_shifts)


if __name__ == "__main__":
    main()
