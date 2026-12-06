# Algo2 — Écarts et manques par rapport au doc

> Document de travail. Répond à : « algo2 est-il 100 % fidèle à
> `cleaning__algorithm.md` ? » → **Non.** Ce doc liste ce qui est fait,
> ajouté, écarté, et ce qui manque encore.

Références :
- `docs/cleaning__algorithm.md` — la spec algorithmique (Algo 1 live + Algo 2).
- `docs/housing_server.md`, `docs/fix.md` §6 — contexte service.
- `tools/scheduler_compare.py`, `tools/algo2_test.py` — la simulation algo2.
- `services/housing/api/...` — le microservice (où le scheduler reste à écrire).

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
| Dimanche statique (aucune demande living, plan common-only) | absent du doc |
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
| 7 jours | glissant depuis le dernier nettoyage | cycle hebdo en simu / semaine ISO en prod |

---

## 4. Ce qui MANQUE (dans le doc, pas encore fait)

### 4.1 — Algo 1 (live), entièrement absent

```text
- [ ] admission 20:00 → 07:00 (flux de requêtes en continu)
- [ ] waiting list (tampon intra-fenêtre, abandon à 07:00)
- [ ] FCFS (la plus vieille requête servie en premier)
- [ ] « déplacer un opérateur » FCFS (n_k ← n_k−1, n_j ← n_j+1)
```

### 4.2 — Règles métier / algo

```text
- [ ] 7 jours glissants « depuis le dernier nettoyage » (completed_at)
      → aujourd'hui : UNIQUE(dorm_unit_id, year, iso_week) = semaine ISO
- [ ] fairness (charge égale entre opératrices) — optionnelle, non mesurée
- [ ] start times réels (08:00…17:00) + règle de bloc stricte (12:00/17:00)
- [ ] C1 / C2 / C3 explicites (remplacés par la capacité par shift)
- [ ] C4 (condition de séquencement/trajet) — à écrire
- [ ] absences (N dynamique < N_MAX, par opératrice)
```

### 4.3 — Service housing (code Go)

```text
- [ ] le scheduler lui-même (Schedule) — n'existe pas, 0 ligne de planning
- [ ] migration 0010 : residence_id sur shifts, block + planned_start/end_time
      + travel_seconds sur tasks, durée estimée, quota 7 jours glissants
- [ ] repository : ListPendingRequestsForDate, CreateShift, CreateTasks,
      ScheduleRequest (pending → scheduled)
- [ ] cmd/scheduler + déclencheur (cron)
- [ ] motif de rejet : réutiliser no_shift (= no_valid_shift)
```

---

## 5. Checklist / roadmap

```text
Bloc A — faisabilité du service (non optionnel)
  [ ] migration 0010 (quota glissant + block + residence_id + durée)
  [ ] repository (ListPending, CreateShift, CreateTasks, ScheduleRequest)
  [ ] service Schedule(date) = portage de pack_algo2 en Go
  [ ] cmd/scheduler + cron

Bloc B — fidélité au doc (recommandé)
  [ ] 7 jours glissants (depuis le dernier nettoyage)
  [ ] C4 explicite
  [ ] start times + règle de bloc

Bloc C — optionnel (pour le « Major » / la soutenance)
  [ ] fairness (variance de charge)
  [ ] admission live 20:00→07:00 + waiting list + FCFS
  [ ] absences (headcount dynamique par opératrice)
```

---

## 6. Réponse courte

```text
algo2 = (Algo 2 du doc, implémenté et rendu plus strict)
        + des règles produit (trajet, valid day, pairing, dimanche, N_MAX)
        − toute la partie Algo 1 du doc (live, waiting list, FCFS, 7 jours glissants)

Donc : non, pas 100 % basé sur le doc. ~50 % du doc est couvert (le packing),
le reste (l'admission live + les règles métier) est à faire ou à assumer
comme écart volontaire.
```
