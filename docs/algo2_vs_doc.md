# Algo2 — Écarts et manques par rapport au doc

> Document de travail. Répond à : « algo2 est-il 100 % fidèle à
> `cleaning__algorithm.md` ? » → **Non.** Ce doc liste ce qui est fait,
> ajouté, écarté, et ce qui manque encore.

Références :
- `docs/cleaning__algorithm.md` — la spec algorithmique (Algo 1 live + Algo 2).
- `docs/housing_server.md`, `docs/fix.md` §6 — contexte service.
- `tools/scheduler_compare.py`, `tools/algo2_test.py` — la simulation algo2.
- `services/housing/api/...` — le microservice (scheduler implémenté).

---

## 1. Ce que algo2 EST (le sous-ensemble implémenté)

```text
- allocation par résidence (optimize_allocation : charge + recherche locale)
- packing séquence-aware par insertion (fill + trajet ≤ 240)
- living d'abord, common « dans les trous » (choix C)
- fusion des shifts < 210 (no_shift)
- pairing matin ⇒ après-midi (global, changement de résidence autorisé)
- common obligatoires : 0 rejet (garanti par réserve C_k + déplacement)
```

Ce n'est pas l'Algo 1 du doc : c'est **l'Algo 2 (packing) + un bout d'allocation**.

---

## 2. Ce qui a été AJOUTÉ (absent du doc)

| Ajout | Pourquoi |
|---|---|
| Modèle de trajet chiffré (1 min/bâtiment + 1 min/étage, plafond 10) | le doc dit juste « walking consumes time », sans formule |
| Trajet soustrait de la capacité (`fill + trajet ≤ 240`) | le doc l'ignore dans sa faisabilité (T_tot ≥ T_r sans trajet) |
| Valid day : `fill + trajet ≥ 210` + fusion des shifts < 210 | règle produit « des journées pleines » |
| Pairing global matin ⇒ après-midi | absent du doc |
| Fenêtre de réservation **20:00–23:59** locales, cible = demain | le doc parle d’une fenêtre 20:00 → 07:00 avec admission live ; on garde la simplicité du cutoff batch et on évite le cas “aujourd’hui” après minuit |
| Dimanche statique (aucune demande living, plan common-only) | absent du doc |
| Allocation par demi-journée (recherche locale matin/après-midi) | le doc raisonne en n_k opérateurs par résidence ; ici une demi-journée peut être déplacée seule |
| N_MAX (113), N_jour ≤ N_MAX (headcount dynamique) | le doc prend N en entrée fixe |
| Common « dans les trous » (choix C) | le doc les admet en premier |

---

## 3. Ce qui DÉVIE du doc

| Point | Doc | algo2 |
|---|---|---|
| Ordre de placement | common admises **en premier** | living d'abord, common dans les trous |
| Faisabilité | `T_tot = N×480 ≥ T_r` (durées seules, pas de trajet) | `fill + trajet ≤ 240` par bloc |
| Déplacement d'opérateur | entier, **FCFS** vers la plus vieille requête | rebalance par charge (`optimize_allocation`) |
| Waiting list | oui (tampon, abandon à 07:00) | non (décision au cutoff) |
| 7 jours | glissant depuis le dernier nettoyage | `last_cleaned_at`, fenêtre glissante de 7 jours |

---

## 4. Ce qui reste / écarts assumés par rapport au doc

### 4.1 — Algo 1 (live), volontairement absent

```text
- [ ] admission 20:00 → 07:00 en temps réel
- [ ] waiting list séparée (le batch utilise la file des requêtes "pending")
- [ ] FCFS
- [ ] « déplacer un opérateur » FCFS (n_k ← n_k−1, n_j ← n_j+1)
```

Le produit retenu est un **batch au cutoff 07:00** : les demandes restent
`pending` pendant la fenêtre 20:00–23:59, puis sont acceptées/refusées à 07:00.
Ce n’est pas un oubli : c’est l’écart volontaire principal.

### 4.2 — Règles métier / algo

```text
- [x] 7 jours glissants depuis `dorm_units.last_cleaned_at`
- [ ] fairness (charge égale entre opératrices) — optionnelle, non mesurée
- [x] start times réels (08:00…17:00) calculés au WritePlan
- [x] C1 / C2 / C3 remplacés par la capacité par shift
- [x] C4 documenté : `fill + trajet ≤ 240` et valid day `≥ 210`
      (`docs/cleaning__algorithm.md` §5.4–5.5 ; `valid.go` / `travel.go`)
- [ ] absences (N dynamique < N_MAX, par opératrice)
- [x] fenêtre de réservation 20:00–23:59, hors fenêtre → 422
- [x] catch-up du daemon après 07:00
```


### 4.3 — Service housing (code Go)

```text
- [x] le scheduler lui-même (BuildPlan) — internal/scheduler
- [x] migration 0010 (residence_id, block, planned_*, travel_seconds,
      last_cleaned_at) + 0011 (un shift = une demi-journée)
- [x] repository : LoadPlanInput, WritePlan, CreateShift/CreateTasks,
      ScheduleRequest (pending → scheduled), rejets par raison
- [x] cmd/scheduler + daemon 07:00 + cibles Makefile
- [x] motifs de rejet : no_shift, no_capacity, stay_ended, expired
- [x] règle 7 jours : last_cleaned_at mis à jour à la complétion et vérifié
      à la création de requête
- [x] rejectionReason / rejectedAt / rejectedBy exposés dans l’API
- [x] vues superviseur/manager : requêtes, shifts, affectations
- [x] skip de tâche (requête liée → cancelled)
- [x] fenêtre de réservation 20:00–23:59 + catch-up daemon
```

### 4.4 — Correctifs 2026-12-09

```text
- [x] scope campus : LoadPlanInput ne charge que les requêtes du campus
      (jointure residences.campus_id) + garde-fou dans BuildPlan ; un run
      ne peut plus rejeter les pending d’un autre campus
- [x] budget par bloc : balanceBlocks ne relabelle plus un shift common-only
      au-delà du budget matin/après-midi ; invariant dur
      max(matin, après-midi) ≤ N (sinon WritePlan ne peut pas staffer le plan)
- [x] daemon : 5 tentatives avec backoff exponentiel au cutoff ; catch-up
      limité à la fenêtre 07:00–12:00
- [x] nettoyage : ensureCommonCoverage, PackResidence, blockBudget et ceilDiv
      supprimés (code mort) + test associé
```

---

## 5. Checklist / roadmap

```text
Bloc A — faisabilité du service (non optionnel)
  [x] migration 0010 + 0011 (quota glissant, block, residence_id, timings)
  [x] repository (LoadPlanInput, WritePlan, CreateShift, CreateTasks,
      ScheduleRequest)
  [x] service scheduler = portage de pack_algo2 en Go (BuildPlan)
  [x] cmd/scheduler + daemon/cron + cibles Makefile

Bloc B — fidélité au doc (recommandé)
  [x] 7 jours glissants (last_cleaned_at)
  [x] C4 explicite
  [x] start times + règle de bloc (calculés au WritePlan)
  [x] dimanche common-only
  [x] fenêtre 20:00–23:59 + catch-up 07:00

Bloc C — optionnel (pour le « Major » / la soutenance)
  [ ] fairness (variance de charge)
  [ ] admission live 20:00→07:00 + waiting list + FCFS
  [ ] absences (headcount dynamique par opératrice)
  [ ] POST /scheduler/run + GET /scheduler/plan (si bouton UI exigé)
```

---

## 6. Réponse courte

```text
algo2 = (Algo 2 du doc, implémenté et rendu plus strict)
        + des règles produit (trajet, valid day, pairing, dimanche, N_MAX)
        + allocation par demi-journée + rebalancing
        + la règle des 7 jours glissants et le cycle de vie complet
        + fenêtre 20:00–23:59 + cutoff batch à 07:00 + catch-up daemon
        − toute la partie Algo 1 du doc (live, waiting list, FCFS)

Donc : le packing et les règles métier sont en place ; l'admission live
(Algo 1) reste un écart volontaire, à assumer dans la soutenance ou à
implémenter comme lot séparé.
```
