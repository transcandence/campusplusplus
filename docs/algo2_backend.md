# Algo2 — Décisions backend (Phase 0)

> Statut : **implémenté (2026-12-08).**
> Les décisions de cette page ont été portées dans le service housing Go.
> Voir `docs/housing-cleaning-request.md` pour le comportement API actuel et
> `docs/algo2_vs_doc.md` pour les écarts restants.
>
> Résumé de l’état :
> - scheduler `BuildPlan` + `WritePlan` en place ;
> - migrations 0010 et 0011 appliquées ;
> - shifts = demi-journées (morning/afternoon) ;
> - allocation par demi-journée + rebalancing ;
> - fenêtre de réservation 20:00–23:59, cutoff 07:00 + catch-up ;
> - rejets `no_capacity`, `no_shift`, `stay_ended`, `expired` ;
> - vues superviseur/manager et skip de tâche disponibles.

Références :
- `docs/cleaning__algorithm.md` — spec du doc.
- `docs/algo2_vs_doc.md` — écarts et manques vs le doc.
- `tools/algo2_test.py` — invariants + mesure de valeur (référence de test).
- `README.md` — justification « module of choice Major ».

---

## 1. État vérifié du code et du schéma (historique Phase 0)

> Ce tableau décrit l’état **avant** l’implémentation. Pour l’état actuel, voir
> la section 4 et `docs/housing-cleaning-request.md`.

| Élément | État constaté | Réf. |
|---|---|---|
| enum `cleaning_slot` (`morning`, `afternoon`) | existe | 0005 |
| enum `dorm_unit_type` (`room`,`apart`,`corridor`,`kitchen`,`laundry`) | existe | 0001 |
| enum `cleaning_request_status` (`pending`,`scheduled`,`completed`,`cancelled`,`rejected`) | existe | 0001 + 0007 |
| enum `cleaning_task_status` (`pending`,`in_progress`,`done`,`skipped`) | existe | 0001 |
| quota actuel | **index partiel unique** `uq_unit_weekly_cleaning_quota` sur `(dorm_unit_id, year, iso_week)` `WHERE status NOT IN ('cancelled','rejected')` | 0004 + 0008 |
| extension `btree_gist` | **déjà installée** | 0006 |
| pattern `EXCLUDE USING gist` | déjà utilisé (`ex_student_stay_overlap`) | 0006 |
| `cleaning_shifts` | `operator_id`, `supervisor_id`, `campus_id`, `shift_date`, `start_time`, `end_time`, `status` — **pas de `residence_id`** | 0001 |
| `cleaning_tasks` | `shift_id`, `dorm_unit_id`, `cleaning_request_id`, `task_order`, `status`, `started_at`, `completed_at`, `actual_duration_seconds`, `notes` — **pas de `block` / `planned_*` / `travel`** | 0001 + 0009 |
| raisons de rejet | `no_capacity`, `no_shift`, `expired`, `stay_ended` | `internal/model/cleaning.go` |
| runner de migrations | golang-migrate (`cmd/migrate`), fichiers `NNNN_name.up.sql` / `.down.sql` | `cmd/migrate/main.go` |

---

## 2. Les 6 décisions

### D1 — Modèle de shift

> **État implémenté (2026-12-08).** La migration 0011 a finalement découpé
> `cleaning_shifts` en **une ligne par demi-journée** (`block`, `residence_id`,
> 08:00–12:00 ou 13:00–17:00). Une opératrice peut donc faire le matin dans une
> résidence et l’après-midi dans une autre ; le pairing est global par campus.

**Choix**
```text
1 cleaning_shift = 1 opératrice-jour (08:00–17:00).
cleaning_tasks gagne : block (cleaning_slot), planned_start_time,
planned_end_time, travel_seconds.
cleaning_shifts gagne : residence_id.
```

**Justification**
Le doc modélise un shift de 480 min en **deux blocs de 240** séparés par la pause
12:00–13:00. La DB actuelle a déjà `cleaning_shifts.start_time/end_time` (08:00–17:00) :
on garde ce shift-journée et on porte les blocs **sur les tâches**, pas sur le shift.
C'est aussi ce que fait la simulation algo2 (deux demi-journées = un opérateur-jour).

**Conséquences**
```text
- migration 0010 : ALTER cleaning_shifts ADD residence_id ;
                   ALTER cleaning_tasks ADD block / planned_start_time /
                   planned_end_time / travel_seconds.
- la pause 12:00–13:00 est implicite : aucune tâche ne chevauche la pause.
- le valid-day se mesure par bloc : fill + trajet ≥ 210.
- pas de ligne existante dans cleaning_shifts → residence_id peut être NOT NULL.
```

### D2 — Durées des tâches

**Choix**
```text
Constantes par unit_type : room 30, apart 60, corridor 15, kitchen 45, laundry 50.
Pas de colonne en v1.
```

**Justification**
Le doc parle d'« average task time » (ATT), pas d'une valeur exacte. Une map en Go
suffit et évite une migration. Les durées réelles sont déjà collectées à l'exécution
(`actual_duration_seconds`, 0009) et pourront servir en v2 (apprentissage).

**Conséquences**
```text
- une map unit_type → minutes dans le package scheduler (pas de migration).
- v2 possible : colonne dorm_units.estimated_minutes, ou moyenne des
  actual_duration_seconds.
```

### D3 — Quota : fenêtre glissante de 7 jours

> **État implémenté (2026-12-08).** L’`EXCLUDE` ci-dessous n’a pas été retenu.
> La migration 0010 crée `uq_unit_one_live_request` (une seule requête
> `pending`/`scheduled` par unité) et le service refuse une unité dont
> `last_cleaned_at` date de moins de 7 jours (`409 cleaning_too_soon`).

**Choix**
```text
Remplace la semaine ISO par une fenêtre glissante de 7 jours sur les
requêtes NON REJETÉES :

EXCLUDE USING gist (
  dorm_unit_id WITH =,
  daterange(scheduled_date, scheduled_date + 7, '[)') WITH &&
) WHERE (status <> 'rejected')
```

**Justification**
Le doc dit « nettoyée au plus une fois tous les 7 jours, depuis le dernier
nettoyage ». La semaine ISO autorise un nettoyage dimanche puis lundi (deux
semaines différentes), ce qui viole la règle. `btree_gist` est déjà là (0006).

**Conséquences**
```text
- migration 0010 : DROP INDEX uq_unit_weekly_cleaning_quota ;
                   CREATE EXTENSION IF NOT EXISTS btree_gist ;  (idempotent)
                   ADD CONSTRAINT exq_unit_7day_cleaning ... ;
- les colonnes year / iso_week restent (reporting) mais ne portent plus le quota.
- sémantique v1 = « fenêtre de requête » (2 requêtes non rejetées à < 7 jours).
  La lecture stricte « depuis le dernier nettoyage » (completed_at) = v2.
```

### D4 — Allocation : alpha + raffinement

> **État implémenté (2026-12-08).** L’allocation commence par alpha (backlog +
> common), puis une recherche locale déplace des **demi-journées** séparément
> entre matin et après-midi. Elle maximise les demandes acceptées puis minimise
> les shifts sous-remplis.

**Choix**
```text
alpha (base) = part d'opératrices par résidence, proportionnelle aux unités
« dues » (non nettoyées depuis 7 j) + zones communes.
+ raffinement glouton borné pour la couverture.
```

**Justification**
L'alpha est le mécanisme de fairness multi-jours du doc : une résidence servie
aujourd'hui a moins de « due » demain et cède des opératrices. Le glouton seul
(actuel) laisse des résidences systématiquement délaissées (cf. R1 sans shift
matin pendant 4 jours dans le dump batch).

**Conséquences**
```text
- pas de migration : alpha est une fonction pure (calcul + largest remainder).
- nécessite le calcul « due » par unité (unités sans cleaning_task 'done'
  dans les 7 derniers jours) → méthode repository dédiée.
- le raffinement réutilise optimize_allocation, borné pour ne pas casser
  l'équité (une résidence ne descend pas sous alpha − seuil).
- dépend de D3 pour une notion de « due » cohérente.
```

### D5 — Trajet

**Choix**
```text
trajet = 1 min / bâtiment + 1 min / étage, plafond 10 min.
Soustrait de la capacité : fill + trajet ≤ 240.
```

**Justification**
Modèle validé dans la simulation (`tools/algo2_test.py` : le trajet explique
5,7 pts de couverture). Sans cette contrainte, les plans dépassent 240 min
physiquement.

**Conséquences**
```text
- fonction pure en Go (pas de migration).
- la colonne cleaning_tasks.travel_seconds stocke le trajet par tâche
  (utile pour l'affichage / l'audit), calculée à la planification.
- le seuil de validité inclut le trajet : fill + trajet ≥ 210.
```

### D6 — Déclencheur

**Choix**
```text
Binaire cmd/scheduler + cron. Pas d'endpoint en v1.
```

**Justification**
Le scheduler est un job batch : il lit les requêtes pending, calcule le plan,
l'écrit en base. Aucune API n'est nécessaire. Le cron n'est que le « réveil »
à 07:00 ; le travail est dans `cmd/scheduler run`.

**Conséquences**
```text
- nouveau binaire services/housing/api/cmd/scheduler.
- déclenchement : crontab, systemd timer, CronJob k8s, ou goroutine interne.
- aucun changement d'API/handler.
- v2 optionnel : POST /scheduler/run + GET /scheduler/plan (démonstrabilité).
```

---

## 3. Conflits / risques détectés

```text
1. cleaning_shifts n'a pas residence_id  → D1 le corrige (migration 0010).
2. Le quota est un INDEX partiel, pas une contrainte
   → D3 doit faire DROP INDEX puis ADD CONSTRAINT EXCLUDE.
3. btree_gist déjà installé (0006) → ne pas le re-créer sans IF NOT EXISTS.
4. La sémantique « requête » vs « dernier nettoyage » n'est pas tranchée
   en DB → D3 fixe v1 = fenêtre de requête ; v2 = last_cleaned.
5. cleaning_tasks n'a ni block ni horaires planifiés → D1 (migration 0010).
6. La pause 12:00–13:00 n'est pas modélisée → implicite (aucune tâche ne la
   chevauche) ; pas de colonne.
7. Les durées ne sont stockées nulle part → D2 (constante Go) ; risque de
   divergence avec un futur seed, à documenter.
8. no_shift existe déjà → pas de nouvelle valeur d'enum pour les rejets.
9. Aucun shift n'existe encore → residence_id peut être NOT NULL dès 0010.
```

---

## 4. État final et suites

```text
[x] migration 0010 (residence_id, block, planned_*, travel_seconds,
    last_cleaned_at)
[x] migration 0011 (un shift = une demi-journée)
[x] repository LoadPlanInput / WritePlan / rejection reasons
[x] scheduler BuildPlan (allocation demi-journée, packing travel-aware,
    valid day, pairing)
[x] cmd/scheduler + daemon 07:00 + catch-up
[x] daemon : retry avec backoff au cutoff + catch-up limité à 07:00–12:00
[x] scope campus de LoadPlanInput (aucun rejet inter-campus)
[x] invariant dur max(matin, après-midi) ≤ N par campus
[x] seed-assignments
[x] fenêtre 20:00–23:59 + 422 outside_booking_window
[x] rejets no_capacity / no_shift / stay_ended / expired
[x] vues superviseur/manager + skip de tâche
[ ] POST /scheduler/run + GET /scheduler/plan (si bouton UI exigé)
[ ] fairness / local search 2-opt
[ ] absences
```

Pour le détail API et le cycle de vie, voir
`docs/housing-cleaning-request.md`.
