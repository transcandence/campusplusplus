#!/usr/bin/env python3
"""
scheduler_sim.py
================

Petit simulateur mathématique du scheduler de cleaning (sans DB, sans HTTP).

But
---
Vérifier si l'idée suivante tient la route :

1. Calculer le nombre de femmes de ménage nécessaires pour que tout soit
   nettoyé en 7 jours (zones communes tous les jours, chambres/apparts 1x/semaine).
2. Recevoir des rafales de demandes (0..100 req/s/résidence) avec un ratio
   matin/après-midi aléatoire.
3. Accepter le maximum de demandes.
4. Optimiser dynamiquement :
   - la répartition des zones communes entre matin et après-midi ;
   - la répartition des femmes de ménage entre les résidences.

Modèle (volontairement simple, 100 % entiers)
---------------------------------------------
- 20 résidences, layout exact de services/housing/api/cmd/seed/main.go :
  - R1-R4  : appartements (8 bâtiments A-H, 5 étages, 4 apparts/étage, 4 lits/appart)
  - R5-R8  : chambres (8 bâtiments A-H, 5 étages, 15 chambres/étage)
  - R9-R20 : chambres (3 bâtiments A-C, 5 étages, 15 chambres/étage)
- Zones communes par bâtiment :
  - 1 couloir par étage (15 min)
  - 3 cuisines par bâtiment (45 min)
  - 1 buanderie par résidence (50 min)
  Toutes les zones communes sont nettoyées chaque jour.
- Chambres : 30 min, 1 lit.
- Appartements : 60 min, 4 lits.
- Une femme de ménage = un shift de 8 h = 480 min.
- Un shift est découpé en 2 fenêtres de 240 min : matin / après-midi.
- Chaque demi-journée a sa propre allocation :
      n_matin[r]      = femmes de ménage à la résidence r le matin
      n_apres_midi[r] = femmes de ménage à la résidence r l'après-midi
- Une femme de ménage est affectée à UNE résidence par demi-journée.
- Elle peut changer de résidence entre le matin et l'après-midi pendant la
  pause : ce changement est gratuit (pas de temps de déportation).
- Aucun temps de trajet intra-résidence n'est compté pour l'instant.
- Capacité d'une demi-journée pour une résidence = n_demi_journée * 240 min.
- SHIFT_CAPACITY = 240 min, MIN_SHIFT_FILL = 210 min :
  un shift de moins de 210 min est considéré comme sous-rempli.
- Les zones communes de la résidence consomment C_k minutes/jour.
  On peut les répartir dynamiquement entre matin et après-midi :
      c_matin + c_apres_midi = C_k
  Ce qui libère de la capacité dans la fenêtre la plus demandée.
- Une unité (chambre/appart) ne peut être nettoyée qu'une fois par semaine.
- Le 7e jour de chaque cycle (dimanche) n'accepte aucune demande de ménage
  pour les chambres/apparts. Les zones communes restent nettoyées. Le cycle
  reste de 7 jours.
- Les demandes en double le même jour sont fusionnées.
- Les demandes pour une unité déjà nettoyée cette semaine sont refusées (quota).

Hypothèses de calcul
--------------------
- Le nombre total de femmes de ménage est :
      N = ceil(charge_hebdo_totale / (7 jours * 480 min))
  C'est bien "heures par jour / 8 h" : charge_hebdo / 7 / 8.
- Répartition initiale par capacité de lits (plus grands restes).
- Le mode `full` peut déplacer des femmes de ménage d'une résidence à une autre,
  séparément pour le matin et pour l'après-midi, tout en gardant assez de
  capacité pour couvrir les zones communes de chaque résidence.

Trois modes comparés
--------------------
- `static` : répartition de base, zones communes fixes 50/50.
- `common` : répartition de base, zones communes optimisées par fenêtre.
- `full`   : zones communes optimisées + déplacements dynamiques, matin et
  après-midi séparément. Le score est lexicographique : d'abord maximiser les
  unités acceptées, ensuite minimiser les shifts sous-remplis (< MIN_SHIFT_FILL).

Usage
-----
    python3 tools/scheduler_sim.py
    python3 tools/scheduler_sim.py --seed 7 --days 7 --seconds 10
    python3 tools/scheduler_sim.py --mode full --max-moves 30
    python3 tools/scheduler_sim.py --mode all --seconds 5

Aucune dépendance externe.
"""

from __future__ import annotations

import argparse
import math
import random
from dataclasses import dataclass
from functools import lru_cache
from typing import Dict, List, Sequence, Tuple

# ---------------------------------------------------------------------------
# Constantes du modèle
# ---------------------------------------------------------------------------

SHIFT_MINUTES = 480          # 8 h
WINDOW_MINUTES = SHIFT_MINUTES // 2  # 240 min par fenêtre
SHIFT_CAPACITY = WINDOW_MINUTES      # 240 min par demi-journée
MIN_SHIFT_FILL = 210                 # seuil de remplissage minimum d'un shift
WEEK_DAYS = 7
DAYS = 7
SECONDS_PER_DAY = 10
MAX_REQ_PER_SEC = 100
MAX_MOVES_PER_DAY = 40  # 40 demi-journées déplacées max par jour (20 matin + 20 aprem)
SEED = 42

CORRIDOR_MINUTES = 15
KITCHEN_MINUTES = 45
LAUNDRY_MINUTES = 50


@dataclass(frozen=True)
class Residence:
    name: str
    buildings: int
    floors: int
    units_per_floor: int
    unit_duration: int
    unit_capacity: int  # lits par unité

    @property
    def units(self) -> int:
        return self.buildings * self.floors * self.units_per_floor

    @property
    def beds(self) -> int:
        return self.units * self.unit_capacity

    @property
    def corridors(self) -> int:
        return self.buildings * self.floors

    @property
    def kitchens(self) -> int:
        # Une cuisine par bâtiment sur les étages 0, 2 et 4.
        return self.buildings * 3

    @property
    def laundries(self) -> int:
        # Une seule buanderie par résidence, à l'étage 0.
        return 1

    @property
    def common_minutes(self) -> int:
        return (
            self.corridors * CORRIDOR_MINUTES
            + self.kitchens * KITCHEN_MINUTES
            + self.laundries * LAUNDRY_MINUTES
        )

    @property
    def weekly_minutes(self) -> int:
        # Zones communes chaque jour + unités une fois par semaine.
        return self.common_minutes * WEEK_DAYS + self.units * self.unit_duration

    @property
    def min_common_housekeepers(self) -> int:
        # Minimum pour couvrir les zones communes chaque jour.
        return math.ceil(self.common_minutes / SHIFT_MINUTES)


# Layout exact de services/housing/api/cmd/seed/main.go :
#   - R1-R4  : appartements, bâtiments A-H, 5 étages, 4 apparts/étage, capacité 4 ;
#   - R5-R8  : chambres, bâtiments A-H, 5 étages, 15 chambres/étage ;
#   - R9-R20 : chambres, bâtiments A-C, 5 étages, 15 chambres/étage ;
#   - zones communes : 1 couloir/étage/bâtiment, 3 cuisines/bâtiment (étages 0/2/4),
#     1 buanderie par résidence (étage 0).
RESIDENCES: Tuple[Residence, ...] = (
    # R1-R4 : appartements, bâtiments A-H
    Residence("R1", buildings=8, floors=5, units_per_floor=4, unit_duration=60, unit_capacity=4),
    Residence("R2", buildings=8, floors=5, units_per_floor=4, unit_duration=60, unit_capacity=4),
    Residence("R3", buildings=8, floors=5, units_per_floor=4, unit_duration=60, unit_capacity=4),
    Residence("R4", buildings=8, floors=5, units_per_floor=4, unit_duration=60, unit_capacity=4),
    # R5-R8 : chambres, bâtiments A-H
    Residence("R5", buildings=8, floors=5, units_per_floor=15, unit_duration=30, unit_capacity=1),
    Residence("R6", buildings=8, floors=5, units_per_floor=15, unit_duration=30, unit_capacity=1),
    Residence("R7", buildings=8, floors=5, units_per_floor=15, unit_duration=30, unit_capacity=1),
    Residence("R8", buildings=8, floors=5, units_per_floor=15, unit_duration=30, unit_capacity=1),
    # R9-R20 : chambres, bâtiments A-C
    Residence("R9", buildings=3, floors=5, units_per_floor=15, unit_duration=30, unit_capacity=1),
    Residence("R10", buildings=3, floors=5, units_per_floor=15, unit_duration=30, unit_capacity=1),
    Residence("R11", buildings=3, floors=5, units_per_floor=15, unit_duration=30, unit_capacity=1),
    Residence("R12", buildings=3, floors=5, units_per_floor=15, unit_duration=30, unit_capacity=1),
    Residence("R13", buildings=3, floors=5, units_per_floor=15, unit_duration=30, unit_capacity=1),
    Residence("R14", buildings=3, floors=5, units_per_floor=15, unit_duration=30, unit_capacity=1),
    Residence("R15", buildings=3, floors=5, units_per_floor=15, unit_duration=30, unit_capacity=1),
    Residence("R16", buildings=3, floors=5, units_per_floor=15, unit_duration=30, unit_capacity=1),
    Residence("R17", buildings=3, floors=5, units_per_floor=15, unit_duration=30, unit_capacity=1),
    Residence("R18", buildings=3, floors=5, units_per_floor=15, unit_duration=30, unit_capacity=1),
    Residence("R19", buildings=3, floors=5, units_per_floor=15, unit_duration=30, unit_capacity=1),
    Residence("R20", buildings=3, floors=5, units_per_floor=15, unit_duration=30, unit_capacity=1),
)

RES_BY_NAME: Dict[str, Residence] = {r.name: r for r in RESIDENCES}

TOTAL_UNITS = sum(r.units for r in RESIDENCES)
TOTAL_WEEKLY_MINUTES = sum(r.weekly_minutes for r in RESIDENCES)
LIVING_WEEKLY_MINUTES = sum(r.units * r.unit_duration for r in RESIDENCES)
COMMON_DAILY_MINUTES = sum(r.common_minutes for r in RESIDENCES)

# Formule "7 jours" classique.
N_HOUSEKEEPERS_WEEK = math.ceil(
    TOTAL_WEEKLY_MINUTES / (WEEK_DAYS * SHIFT_MINUTES)
)
# Si le dimanche (jour 7) n'accepte aucune demande de living unit, tout le
# travail des chambres/apparts doit tenir sur 6 jours. Les zones communes,
# elles, restent nettoyées le dimanche. Le minimum devient donc plus élevé.
N_HOUSEKEEPERS_SUNDAY_OFF = math.ceil(
    (LIVING_WEEKLY_MINUTES + COMMON_DAILY_MINUTES * 6)
    / (6 * SHIFT_MINUTES)
)

# Nombre effectivement utilisé.
# Avec dimanche sans requêtes, on prend le minimum calculé sur 6 jours.
N_HOUSEKEEPERS = N_HOUSEKEEPERS_SUNDAY_OFF

SUNDAY_NO_REQUESTS = True

MIN_COMMON_HK: Dict[str, int] = {
    r.name: r.min_common_housekeepers for r in RESIDENCES
}


# ---------------------------------------------------------------------------
# Répartition initiale des femmes de ménage
# ---------------------------------------------------------------------------

def largest_remainder(total: int, weights: Dict[str, int]) -> Dict[str, int]:
    """Répartit `total` entiers proportionnellement à `weights` (plus grands restes)."""
    total_weight = sum(weights.values())
    alloc = {
        name: (total * weight) // total_weight
        for name, weight in weights.items()
    }
    used = sum(alloc.values())
    remaining = total - used

    ranked = sorted(
        weights,
        key=lambda name: (-((total * weights[name]) % total_weight), name),
    )
    for name in ranked[:remaining]:
        alloc[name] += 1
    return alloc


BASE_ALLOC: Dict[str, int] = largest_remainder(
    N_HOUSEKEEPERS,
    {r.name: r.beds for r in RESIDENCES},
)


# ---------------------------------------------------------------------------
# Scheduling d'une résidence
# ---------------------------------------------------------------------------

@lru_cache(maxsize=None)
def schedule_residence_cached(
    res_name: str,
    hk_morning: int,
    hk_afternoon: int,
    demand_morning: int,
    demand_afternoon: int,
    optimize_common: bool,
) -> Tuple[int, int, int, int, int, int, int]:
    """
    Planifie une résidence pour une journée.

    Modèle actuel :
    - une femme de ménage est affectée à UNE résidence par demi-journée ;
    - elle peut changer de résidence entre le matin et l'après-midi gratuitement
      (pendant la pause) ;
    - aucun temps de trajet intra-résidence n'est compté pour l'instant.

    Retourne :
      (acceptes_matin, acceptes_apres_midi, c_matin, c_apres_midi,
       capacite_matin, capacite_apres_midi, acceptes_total)

    Tous les calculs sont en minutes entières.
    """
    res = RES_BY_NAME[res_name]
    unit = res.unit_duration
    common = res.common_minutes
    window_morning = hk_morning * WINDOW_MINUTES
    window_afternoon = hk_afternoon * WINDOW_MINUTES

    # Les zones communes doivent tenir dans la capacité totale des deux
    # demi-journées. Sinon, la résidence n'est pas couvrable ce jour-là.
    if common > window_morning + window_afternoon:
        return (0, 0, 0, 0, 0, 0, 0)

    lower = max(0, common - window_afternoon)
    upper = min(common, window_morning)
    if lower > upper:
        return (0, 0, 0, 0, 0, 0, 0)

    if not optimize_common:
        # Répartition fixe 50/50 des zones communes.
        c_morning = min(max(common // 2, lower), upper)
        c_afternoon = common - c_morning
        cap_morning = window_morning - c_morning
        cap_afternoon = window_afternoon - c_afternoon
        acc_morning = min(demand_morning, cap_morning // unit)
        acc_afternoon = min(demand_afternoon, cap_afternoon // unit)
        return (
            acc_morning,
            acc_afternoon,
            c_morning,
            c_afternoon,
            cap_morning,
            cap_afternoon,
            acc_morning + acc_afternoon,
        )

    # Optimisation exacte (petit domaine : common <= quelques milliers de minutes).
    best_score = (-1, -10**18)
    best = (0, 0, 0, 0, 0, 0, 0)

    for c_morning in range(lower, upper + 1):
        c_afternoon = common - c_morning
        cap_morning = window_morning - c_morning
        cap_afternoon = window_afternoon - c_afternoon

        acc_morning = min(demand_morning, cap_morning // unit)
        acc_afternoon = min(demand_afternoon, cap_afternoon // unit)
        total = acc_morning + acc_afternoon

        # En cas d'égalité, préférer la répartition la plus équilibrée.
        score = (total, -abs(2 * c_morning - common))
        if score > best_score:
            best_score = score
            best = (
                acc_morning,
                acc_afternoon,
                c_morning,
                c_afternoon,
                cap_morning,
                cap_afternoon,
                total,
            )

    return best


def is_feasible(
    alloc_morning: Dict[str, int],
    alloc_afternoon: Dict[str, int],
) -> bool:
    """Vérifie que chaque résidence peut couvrir ses zones communes sur la journée."""
    for res in RESIDENCES:
        capacity = (
            alloc_morning[res.name] + alloc_afternoon[res.name]
        ) * WINDOW_MINUTES
        if res.common_minutes > capacity:
            return False
    return True


def schedule_total(
    alloc_morning: Dict[str, int],
    alloc_afternoon: Dict[str, int],
    demand_counts: Dict[str, Tuple[int, int]],
    optimize_common: bool,
) -> int:
    total = 0
    for res in RESIDENCES:
        d_morning, d_afternoon = demand_counts[res.name]
        result = schedule_residence_cached(
            res.name,
            alloc_morning[res.name],
            alloc_afternoon[res.name],
            d_morning,
            d_afternoon,
            optimize_common,
        )
        total += result[6]
    return total


def count_underfilled(total_minutes: int, shift_count: int) -> int:
    """
    Répartit `total_minutes` le plus équitablement possible sur `shift_count`
    shifts, puis compte ceux qui sont sous MIN_SHIFT_FILL.

    Exemple : 430 min sur 2 shifts -> 215 + 215, donc 0 shift sous 210.
    """
    if shift_count <= 0:
        return 0

    base, remainder = divmod(total_minutes, shift_count)
    # `remainder` shifts reçoivent base+1, les autres base.
    underfilled = 0
    if base + 1 < MIN_SHIFT_FILL:
        underfilled += remainder
    if base < MIN_SHIFT_FILL:
        underfilled += shift_count - remainder
    return underfilled


def schedule_score(
    alloc_morning: Dict[str, int],
    alloc_afternoon: Dict[str, int],
    demand_counts: Dict[str, Tuple[int, int]],
    optimize_common: bool,
) -> Tuple[int, int]:
    """
    Score lexicographique :
      1. nombre d'unités acceptées (à maximiser) ;
      2. -nombre de shifts sous-remplis (à minimiser).
    """
    accepted = 0
    underfilled = 0

    for res in RESIDENCES:
        d_morning, d_afternoon = demand_counts[res.name]
        sched = schedule_residence_cached(
            res.name,
            alloc_morning[res.name],
            alloc_afternoon[res.name],
            d_morning,
            d_afternoon,
            optimize_common,
        )
        acc_morning, acc_afternoon, c_morning, c_afternoon, _cap_m, _cap_a, total = sched
        accepted += total

        assigned_morning = acc_morning * res.unit_duration + c_morning
        assigned_afternoon = acc_afternoon * res.unit_duration + c_afternoon
        underfilled += count_underfilled(assigned_morning, alloc_morning[res.name])
        underfilled += count_underfilled(assigned_afternoon, alloc_afternoon[res.name])

    return accepted, -underfilled


# ---------------------------------------------------------------------------
# Déplacement dynamique des femmes de ménage
# ---------------------------------------------------------------------------

def optimize_allocation(
    base_alloc: Dict[str, int],
    demand_counts: Dict[str, Tuple[int, int]],
    max_moves: int,
) -> Tuple[Dict[str, int], Dict[str, int], List[Tuple[str, str, str, int, int]]]:
    """
    Recherche locale greedy sur les DEUX demi-journées.

    Une femme de ménage est affectée à une résidence pour le matin, et à une
    résidence pour l'après-midi. Les deux affectations sont indépendantes :
    elle peut donc être à R1 le matin et à R3 l'après-midi sans coût.

    À chaque étape, on teste :
    - un déplacement d'une femme de ménage dans l'allocation du matin ;
    - un déplacement d'une femme de ménage dans l'allocation de l'après-midi.

    On garde le meilleur move selon un score lexicographique :
      1. maximiser le nombre d'unités acceptées ;
      2. minimiser le nombre de shifts sous-remplis (< MIN_SHIFT_FILL).

    Contrainte : toutes les résidences doivent rester capables de couvrir leurs
    zones communes sur la journée.
    """
    alloc_morning = dict(base_alloc)
    alloc_afternoon = dict(base_alloc)
    current_score = schedule_score(
        alloc_morning, alloc_afternoon, demand_counts, optimize_common=True
    )
    moves: List[Tuple[str, str, str, int, int]] = []

    for _ in range(max_moves):
        best_score = current_score
        best_move: Tuple[str, str, str] | None = None

        for half in ("morning", "afternoon"):
            alloc = alloc_morning if half == "morning" else alloc_afternoon

            for donor in RESIDENCES:
                if alloc[donor.name] <= 0:
                    continue
                for receiver in RESIDENCES:
                    if donor.name == receiver.name:
                        continue

                    trial_morning = dict(alloc_morning)
                    trial_afternoon = dict(alloc_afternoon)
                    trial = (
                        trial_morning if half == "morning" else trial_afternoon
                    )
                    trial[donor.name] -= 1
                    trial[receiver.name] += 1

                    if not is_feasible(trial_morning, trial_afternoon):
                        continue

                    score = schedule_score(
                        trial_morning,
                        trial_afternoon,
                        demand_counts,
                        optimize_common=True,
                    )

                    if score > best_score:
                        best_score = score
                        best_move = (half, donor.name, receiver.name)

        if best_move is None:
            break

        delta_accepted = best_score[0] - current_score[0]
        underfilled_reduction = best_score[1] - current_score[1]
        current_score = best_score

        half, donor, receiver = best_move
        target = alloc_morning if half == "morning" else alloc_afternoon
        target[donor] -= 1
        target[receiver] += 1
        moves.append(
            (half, donor, receiver, delta_accepted, underfilled_reduction)
        )

    return alloc_morning, alloc_afternoon, moves


# ---------------------------------------------------------------------------
# Génération des demandes
# ---------------------------------------------------------------------------

def generate_week(
    rng: random.Random,
    days: int,
    seconds_per_day: int,
    max_req_per_sec: int,
) -> List[Dict[str, List[Tuple[int, str]]]]:
    """
    Génère une semaine de demandes brutes.

    Pour chaque jour et chaque résidence :
    - à chaque seconde, un nombre entier de demandes entre 0 et max_req_per_sec ;
    - chaque demande cible une unité aléatoire de la résidence ;
    - le créneau est matin/après-midi selon un pourcentage aléatoire entier.

    Le 7e jour de chaque cycle (dimanche) ne reçoit aucune demande de ménage
    pour les chambres/apparts. Le cycle reste de 7 jours.
    """
    week: List[Dict[str, List[Tuple[int, str]]]] = []

    for day_idx in range(days):
        day_number = day_idx + 1
        is_sunday = SUNDAY_NO_REQUESTS and day_number % 7 == 0
        day_data: Dict[str, List[Tuple[int, str]]] = {}

        for res in RESIDENCES:
            if is_sunday:
                # Dimanche : aucune demande de ménage pour les chambres/apparts.
                # Les zones communes restent nettoyées par le scheduler.
                day_data[res.name] = []
                continue

            morning_percent = rng.randint(20, 80)  # ratio aléatoire, en %
            arrivals: List[Tuple[int, str]] = []

            for _second in range(seconds_per_day):
                n = rng.randint(0, max_req_per_sec)
                for _ in range(n):
                    unit_id = rng.randrange(res.units)
                    slot = "morning" if rng.randrange(100) < morning_percent else "afternoon"
                    arrivals.append((unit_id, slot))

            day_data[res.name] = arrivals

        week.append(day_data)

    return week


# ---------------------------------------------------------------------------
# Simulation d'un mode
# ---------------------------------------------------------------------------

@dataclass
class ModeResult:
    mode: str
    arrivals: int = 0
    candidates: int = 0
    accepted: int = 0
    duplicates: int = 0
    quota_rejects: int = 0
    capacity_rejects: int = 0
    underfilled_shifts: int = 0
    total_moves: int = 0
    per_day: List[Dict[str, object]] | None = None
    per_res: Dict[str, Dict[str, int]] | None = None


def empty_res_stats() -> Dict[str, int]:
    return {
        "arrivals": 0,
        "candidates": 0,
        "accepted": 0,
        "duplicates": 0,
        "quota_rejects": 0,
        "capacity_rejects": 0,
        "underfilled_shifts": 0,
        "hk_morning_sum": 0,
        "hk_afternoon_sum": 0,
        "c_morning_sum": 0,
        "c_default_sum": 0,
        "morning_demand": 0,
        "afternoon_demand": 0,
        "days": 0,
    }


def simulate(
    week: Sequence[Dict[str, List[Tuple[int, str]]]],
    mode: str,
    base_alloc: Dict[str, int],
    max_moves: int,
) -> ModeResult:
    if mode not in {"static", "common", "full"}:
        raise ValueError(f"unknown mode: {mode}")

    optimize_common = mode != "static"
    result = ModeResult(mode=mode)
    result.per_day = []
    result.per_res = {r.name: empty_res_stats() for r in RESIDENCES}

    cleaned_this_week: Dict[str, set[int]] = {r.name: set() for r in RESIDENCES}

    for day_idx, day_requests in enumerate(week):
        # Nouvelle semaine -> les quotas sont réinitialisés.
        if day_idx % WEEK_DAYS == 0:
            cleaned_this_week = {r.name: set() for r in RESIDENCES}

        day_arrivals = 0
        day_candidates = 0
        day_accepted = 0
        day_duplicates = 0
        day_quota = 0
        day_capacity = 0
        day_underfilled = 0

        candidates_by_res: Dict[str, Dict[int, str]] = {}
        demand_counts: Dict[str, Tuple[int, int]] = {}

        # 1. Construire les demandes uniques du jour, par résidence.
        for res in RESIDENCES:
            arrivals = day_requests[res.name]
            day_arrivals += len(arrivals)
            result.per_res[res.name]["arrivals"] += len(arrivals)

            candidates: Dict[int, str] = {}
            duplicates = 0
            quota_rejects = 0

            for unit_id, slot in arrivals:
                if unit_id in cleaned_this_week[res.name]:
                    quota_rejects += 1
                elif unit_id in candidates:
                    duplicates += 1
                else:
                    candidates[unit_id] = slot

            candidates_by_res[res.name] = candidates
            day_duplicates += duplicates
            day_quota += quota_rejects

            morning = sum(1 for slot in candidates.values() if slot == "morning")
            afternoon = len(candidates) - morning
            demand_counts[res.name] = (morning, afternoon)

            result.per_res[res.name]["candidates"] += len(candidates)
            result.per_res[res.name]["duplicates"] += duplicates
            result.per_res[res.name]["quota_rejects"] += quota_rejects
            result.per_res[res.name]["morning_demand"] += morning
            result.per_res[res.name]["afternoon_demand"] += afternoon
            result.per_res[res.name]["days"] += 1

        day_candidates = sum(len(c) for c in candidates_by_res.values())

        # 2. Choisir l'allocation des femmes de ménage, par demi-journée.
        if mode == "full":
            alloc_morning, alloc_afternoon, moves = optimize_allocation(
                base_alloc, demand_counts, max_moves
            )
        else:
            alloc_morning = dict(base_alloc)
            alloc_afternoon = dict(base_alloc)
            moves = []

        result.total_moves += len(moves)

        # 3. Planifier chaque résidence.
        day_details: Dict[str, Tuple[int, int, int, int, int, int, int]] = {}
        for res in RESIDENCES:
            d_morning, d_afternoon = demand_counts[res.name]
            sched = schedule_residence_cached(
                res.name,
                alloc_morning[res.name],
                alloc_afternoon[res.name],
                d_morning,
                d_afternoon,
                optimize_common,
            )
            day_details[res.name] = sched

            acc_morning, acc_afternoon, c_morning, c_afternoon, _cap_m, _cap_a, total = sched
            day_accepted += total
            day_capacity += len(candidates_by_res[res.name]) - total

            assigned_morning = acc_morning * res.unit_duration + c_morning
            assigned_afternoon = acc_afternoon * res.unit_duration + c_afternoon
            residence_underfilled = (
                count_underfilled(assigned_morning, alloc_morning[res.name])
                + count_underfilled(assigned_afternoon, alloc_afternoon[res.name])
            )
            day_underfilled += residence_underfilled

            # Marquer les unités acceptées comme nettoyées cette semaine.
            morning_units = [
                unit_id
                for unit_id, slot in candidates_by_res[res.name].items()
                if slot == "morning"
            ]
            afternoon_units = [
                unit_id
                for unit_id, slot in candidates_by_res[res.name].items()
                if slot == "afternoon"
            ]
            cleaned_this_week[res.name].update(morning_units[:acc_morning])
            cleaned_this_week[res.name].update(afternoon_units[:acc_afternoon])

            stats = result.per_res[res.name]
            stats["accepted"] += total
            stats["capacity_rejects"] += len(candidates_by_res[res.name]) - total
            stats["hk_morning_sum"] += alloc_morning[res.name]
            stats["hk_afternoon_sum"] += alloc_afternoon[res.name]
            stats["underfilled_shifts"] += residence_underfilled
            stats["c_morning_sum"] += c_morning
            stats["c_default_sum"] += res.common_minutes // 2

        result.arrivals += day_arrivals
        result.candidates += day_candidates
        result.accepted += day_accepted
        result.duplicates += day_duplicates
        result.quota_rejects += day_quota
        result.capacity_rejects += day_capacity
        result.underfilled_shifts += day_underfilled

        result.per_day.append(
            {
                "day": day_idx + 1,
                "arrivals": day_arrivals,
                "candidates": day_candidates,
                "accepted": day_accepted,
                "duplicates": day_duplicates,
                "quota_rejects": day_quota,
                "capacity_rejects": day_capacity,
                "underfilled_shifts": day_underfilled,
                "alloc_morning": dict(alloc_morning),
                "alloc_afternoon": dict(alloc_afternoon),
                "moves": moves,
                "details": day_details,
            }
        )

    return result


# ---------------------------------------------------------------------------
# Affichage
# ---------------------------------------------------------------------------

def pct(num: int, den: int) -> str:
    if den == 0:
        return "  -  "
    return f"{(100 * num / den):5.1f}%"


def print_configuration() -> None:
    print("=" * 78)
    print("SCHEDULER SIMULATION — configuration")
    print("=" * 78)

    print(f"Résidences           : {len(RESIDENCES)}")
    print(f"Charge hebdo totale  : {TOTAL_WEEKLY_MINUTES} min "
          f"({TOTAL_WEEKLY_MINUTES / 60:.1f} h)")
    print(f"Formule N (7 jours)  : ceil({TOTAL_WEEKLY_MINUTES} / "
          f"({WEEK_DAYS} × {SHIFT_MINUTES})) = {N_HOUSEKEEPERS_WEEK}")
    print(f"N effectif utilisé   : {N_HOUSEKEEPERS}")
    print(f"N si dimanche off    : ceil(({LIVING_WEEKLY_MINUTES} + "
          f"{COMMON_DAILY_MINUTES}×6) / (6 × {SHIFT_MINUTES})) = "
          f"{N_HOUSEKEEPERS_SUNDAY_OFF}")
    if SUNDAY_NO_REQUESTS and N_HOUSEKEEPERS < N_HOUSEKEEPERS_SUNDAY_OFF:
        print(f"  ⚠️  Dimanche sans requêtes : {N_HOUSEKEEPERS} opérateurs ne "
              f"suffisent pas pour tout nettoyer en 6 jours ; "
              f"il en faudrait {N_HOUSEKEEPERS_SUNDAY_OFF}.")
    print(f"Shift                : {SHIFT_MINUTES} min "
          f"({WINDOW_MINUTES} min matin + {WINDOW_MINUTES} min après-midi)")
    print(f"Seuil shift          : plein = {SHIFT_CAPACITY} min, "
          f"sous-rempli < {MIN_SHIFT_FILL} min")
    print()

    print("Résidences :")
    print(f"{'Nom':<4} {'Type':<12} {'Bât.':>4} {'Unités':>7} {'Lits':>6} "
          f"{'Commun/j':>9} {'MinHK':>6} {'BaseHK':>7} {'Part':>6}")
    for res in RESIDENCES:
        kind = "appart" if res.unit_duration == 60 else "chambre"
        share = 100 * BASE_ALLOC[res.name] / N_HOUSEKEEPERS
        print(f"{res.name:<4} {kind:<12} {res.buildings:>4} {res.units:>7} "
              f"{res.beds:>6} {res.common_minutes:>9} "
              f"{MIN_COMMON_HK[res.name]:>6} {BASE_ALLOC[res.name]:>7} "
              f"{share:>5.1f}%")

    total_units = sum(r.units for r in RESIDENCES)
    total_beds = sum(r.beds for r in RESIDENCES)
    print(f"{'TOTAL':<4} {'':<12} {'':>4} {total_units:>7} {total_beds:>6} "
          f"{sum(r.common_minutes for r in RESIDENCES):>9} "
          f"{sum(MIN_COMMON_HK.values()):>6} {sum(BASE_ALLOC.values()):>7} 100.0%")
    print()


def print_mode_summary(results: Sequence[ModeResult]) -> None:
    print("=" * 78)
    print("RÉSULTATS PAR MODE")
    print("=" * 78)
    print(f"{'Mode':<8} {'Arrivées':>9} {'Uniques':>8} {'Acceptés':>9} "
          f"{'Couv.':>7} {'Cand.':>7} {'Req.':>7} {'Moves':>6} {'Under':>6}")
    for r in results:
        print(f"{r.mode:<8} {r.arrivals:>9} {r.candidates:>8} {r.accepted:>9} "
              f"{pct(r.accepted, TOTAL_UNITS):>7} "
              f"{pct(r.accepted, r.candidates):>7} "
              f"{pct(r.accepted, r.arrivals):>7} {r.total_moves:>6} "
              f"{r.underfilled_shifts:>6}")
    print()
    print("Couv. = unités nettoyées / unités totales (le vrai objectif 7 jours)")
    print("Cand. = demandes uniques acceptées / demandes uniques du jour")
    print("Req.  = demandes brutes acceptées / demandes brutes (doublons inclus)")
    print(f"Under = shifts < {MIN_SHIFT_FILL} min (sous-remplis)")
    print()

    for r in results:
        print(f"{r.mode:<8} doublons={r.duplicates:<6} "
              f"quota={r.quota_rejects:<6} capacité={r.capacity_rejects:<6}")
    print()

    by_mode = {r.mode: r for r in results}
    if "static" in by_mode and "full" in by_mode:
        static = by_mode["static"]
        full = by_mode["full"]
        common = by_mode.get("common")

        print("Gain du mode full vs static :")
        gain = full.accepted - static.accepted
        print(f"  unités nettoyées        : {gain:+d} ({pct(gain, static.accepted)})")
        print(f"  couverture 7 jours      : "
              f"{pct(full.accepted, TOTAL_UNITS)} vs {pct(static.accepted, TOTAL_UNITS)}")
        print(f"  taux demandes uniques   : "
              f"{pct(full.accepted, full.candidates)} vs "
              f"{pct(static.accepted, static.candidates)}")
        print(f"  shifts sous-remplis     : "
              f"{static.underfilled_shifts} -> {full.underfilled_shifts}")
        if common is not None:
            gain_common = common.accepted - static.accepted
            gain_hk = full.accepted - common.accepted
            print(f"  dont zones communes dynamiques : {gain_common:+d}")
            print(f"  dont déplacement de femmes     : {gain_hk:+d}")
        print()


def summarize_moves(
    moves: Sequence[Tuple[str, str, str, int, int]],
) -> List[Tuple[str, str, str, int, int, int]]:
    """
    Regroupe les moves :
    (half, donor, receiver, count, delta_accepted_total, underfilled_reduction_total)
    """
    agg: Dict[Tuple[str, str, str], Tuple[int, int, int]] = {}
    for half, donor, receiver, delta_accepted, underfilled_reduction in moves:
        count, total_accepted, total_underfilled = agg.get(
            (half, donor, receiver), (0, 0, 0)
        )
        agg[(half, donor, receiver)] = (
            count + 1,
            total_accepted + delta_accepted,
            total_underfilled + underfilled_reduction,
        )
    return [
        (half, donor, receiver, count, accepted, underfilled)
        for (half, donor, receiver), (count, accepted, underfilled)
        in sorted(agg.items())
    ]


def print_per_day(result: ModeResult) -> None:
    print("=" * 78)
    print(f"DÉTAIL PAR JOUR — mode {result.mode}")
    print("=" * 78)
    print(f"{'Jour':>4} {'Arrivées':>9} {'Uniques':>8} {'Acceptés':>9} "
          f"{'Cand.':>7} {'Moves':>6} {'Under':>6}  Exemple de moves")
    assert result.per_day is not None
    for day in result.per_day:
        moves = day["moves"]
        assert isinstance(moves, list)
        grouped = summarize_moves(moves)
        move_parts = []
        for h, d, r, c, acc, under in grouped[:3]:
            label = "M" if h == "morning" else "A"
            detail = []
            if acc:
                detail.append(f"+{acc}")
            if under:
                detail.append(f"-{under} under")
            text = f"{label}:{d}->{r}"
            if c > 1:
                text += f" x{c}"
            if detail:
                text += f"({','.join(detail)})"
            move_parts.append(text)
        move_txt = ", ".join(move_parts)
        if len(grouped) > 3:
            move_txt += ", ..."
        if not move_txt:
            move_txt = "-"
        print(f"{day['day']:>4} {day['arrivals']:>9} {day['candidates']:>8} "
              f"{day['accepted']:>9} "
              f"{pct(int(day['accepted']), int(day['candidates'])):>7} "
              f"{len(moves):>6} {int(day['underfilled_shifts']):>6}  {move_txt}")
    print()


def print_per_residence(result: ModeResult) -> None:
    print("=" * 78)
    print(f"DÉTAIL PAR RÉSIDENCE — mode {result.mode}")
    print("=" * 78)
    print(f"{'Nom':<4} {'BaseHK':>7} {'AvgM':>6} {'AvgA':>6} {'MinHK/j':>8} "
          f"{'Uniques':>8} {'Acceptés':>9} {'Couv.':>7} {'Cand.':>7} "
          f"{'Matin%':>7} {'CM_def':>7} {'CM_avg':>7} {'Under':>6}")
    assert result.per_res is not None
    for res in RESIDENCES:
        s = result.per_res[res.name]
        days = max(1, s["days"])
        avg_m = s["hk_morning_sum"] / days
        avg_a = s["hk_afternoon_sum"] / days
        avg_cm = s["c_morning_sum"] / days
        def_cm = s["c_default_sum"] / days
        total_demand = s["morning_demand"] + s["afternoon_demand"]
        morning_pct = 100 * s["morning_demand"] / total_demand if total_demand else 0
        print(f"{res.name:<4} {BASE_ALLOC[res.name]:>7} {avg_m:>6.1f} "
              f"{avg_a:>6.1f} {MIN_COMMON_HK[res.name]:>8} "
              f"{s['candidates']:>8} {s['accepted']:>9} "
              f"{pct(s['accepted'], res.units):>7} "
              f"{pct(s['accepted'], s['candidates']):>7} "
              f"{morning_pct:>6.1f}% {def_cm:>7.0f} {avg_cm:>7.0f} "
              f"{s['underfilled_shifts']:>6}")
    print()
    print("BaseHK = allocation de départ par demi-journée (matin et après-midi).")
    print("AvgM / AvgA = moyenne des femmes de ménage affectées à cette résidence.")
    print("MinHK/j = minimum de femmes de ménage sur la journée pour les zones communes.")
    print("Une femme peut avoir une résidence différente le matin et l'après-midi (coût 0).")
    print("Couv. = unités nettoyées / unités de la résidence.")
    print(f"Under = nombre de shifts < {MIN_SHIFT_FILL} min sur la semaine.")
    print("CM_def = zones communes le matin avec un split 50/50 ; CM_avg = moyenne")
    print("choisie par le scheduler. L'effet se lit jour par jour : le split s'adapte")
    print("à la fenêtre la plus demandée, l'agrégat hebdo peut masquer les variations.")
    print()


def print_moves(result: ModeResult, day_number: int = 1) -> None:
    if result.mode != "full" or not result.per_day:
        return
    day = result.per_day[min(day_number - 1, len(result.per_day) - 1)]
    moves = day["moves"]
    assert isinstance(moves, list)
    if not moves:
        return
    print("=" * 78)
    print(f"MOUVEMENTS DE FEMMES DE MÉNAGE — jour {day['day']}")
    print("=" * 78)
    for half, donor, receiver, count, accepted, underfilled in summarize_moves(moves):
        label = "Matin" if half == "morning" else "Après-midi"
        details = []
        if accepted:
            details.append(f"+{accepted} unité(s)")
        if underfilled:
            details.append(f"-{underfilled} shift(s) sous-rempli(s)")
        suffix = ", ".join(details) if details else "aucun gain direct"
        if count == 1:
            print(f"  [{label}] {donor} -> {receiver} : {suffix}")
        else:
            print(f"  [{label}] {donor} -> {receiver} : x{count}, {suffix}")
    print()


# ---------------------------------------------------------------------------
# Main
# ---------------------------------------------------------------------------

def main() -> None:
    global N_HOUSEKEEPERS, BASE_ALLOC

    parser = argparse.ArgumentParser(description="Simulateur du scheduler de cleaning")
    parser.add_argument("--seed", type=int, default=SEED, help="graine aléatoire")
    parser.add_argument("--days", type=int, default=DAYS, help="nombre de jours simulés")
    parser.add_argument("--seconds", type=int, default=SECONDS_PER_DAY,
                        help="secondes de rafale par jour")
    parser.add_argument("--max-req", type=int, default=MAX_REQ_PER_SEC,
                        help="nombre max de requêtes par seconde et par résidence")
    parser.add_argument("--max-moves", type=int, default=MAX_MOVES_PER_DAY,
                        help="nombre max de déplacements (demi-journées) par jour")
    parser.add_argument("--housekeepers", type=int, default=None,
                        help="nombre de femmes de ménage (défaut: formule 7 jours)")
    parser.add_argument("--mode", choices=["static", "common", "full", "all"],
                        default="all", help="mode à simuler")
    args = parser.parse_args()

    if args.housekeepers is not None:
        if args.housekeepers <= 0:
            parser.error("--housekeepers doit être > 0")
        N_HOUSEKEEPERS = args.housekeepers
        BASE_ALLOC = largest_remainder(
            N_HOUSEKEEPERS,
            {r.name: r.beds for r in RESIDENCES},
        )

    rng = random.Random(args.seed)
    week = generate_week(rng, args.days, args.seconds, args.max_req)

    print_configuration()

    modes = ["static", "common", "full"] if args.mode == "all" else [args.mode]
    results = [
        simulate(week, mode, BASE_ALLOC, args.max_moves)
        for mode in modes
    ]

    print_mode_summary(results)

    full = next((r for r in results if r.mode == "full"), None)
    if full is not None:
        print_per_day(full)
        print_per_residence(full)
        print_moves(full, day_number=1)


if __name__ == "__main__":
    main()
