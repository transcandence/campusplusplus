# Algorithme de planification du ménage — référence complète

> **Lecture du code au 2026-12-16.**
> Ce document est autonome : il ne s’appuie sur aucun autre fichier `.md`
> existant. Il décrit le comportement réellement implémenté dans
> `services/housing/api`, du modèle de données jusqu’à la persistance et au
> déclenchement.

## Sommaire

0. Résumé exécutif
1. Modèle de données
2. Cycle de vie complet
3. `BuildPlan` — vue d’ensemble
4. Étape 1 — `newPlanContext`
5. Étape 2 — allocation initiale alpha
6. Étape 3 — recherche locale matin / après-midi
7. Étape 4 — packing d’une résidence
8. Étape 5 — journée valide et consolidation
9. Étape 6 — équilibrage global
10. Étape 7 — assemblage du plan
11. Étape 8 — phase 2 de réallocation ciblée
12. Pairing
13. Persistance — `WritePlan`
14. Déclenchement — `scheduler-job`
21. Carte des fonctions clés
22. Glossaire

---

## 0. Résumé exécutif

Le module de planification est un **batch** : il reçoit l’état d’un campus pour
une date, calcule un plan de ménage pour la journée, puis l’écrit en base.

- **Un shift = une demi-journée d’un opérateur** :
  - matin `08:00–12:00` = 240 minutes ;
  - après-midi `13:00–17:00` = 240 minutes.
- **Un opérateur peut faire au plus un shift le matin et un shift l’après-midi.**
  Donc `N` opérateurs donnent au plus `N` shifts matin et `N` shifts
  après-midi, soit `2N` demi-journées et `N × 480` minutes.
- **Les zones communes sont obligatoires** : corridor, cuisine, buanderie. Elles
  ne sont jamais rejetées. Si elles ne rentrent pas, le plan est marqué
  `OverBudget` et `WritePlan` refuse de l’écrire en renvoyant
  `ErrPlanInfeasible`.
- **Les demandes étudiantes sont optionnelles** : elles peuvent être acceptées
  (`scheduled`) ou rejetées (`no_capacity`, `no_shift`, `expired`,
  `stay_ended`).
- **Le calcul est pur** : `BuildPlan` ne touche ni la base, ni HTTP, ni le temps.
  Il prend un `PlanInput` et rend un `Plan`.
- **La persistance est séparée** : `WritePlan` traduit le `Plan` en lignes
  `cleaning_shifts`, `cleaning_tasks` et met à jour les `cleaning_requests`.
  Les shifts sont écrits **non assignés** (`operator_id = NULL`) ; l’affectation
  des opérateurs est faite plus tard par un superviseur.
- **Le déclenchement est embarqué** : plus de binaire `cmd/scheduler`. Le job
  tourne dans le processus du serveur housing (`internal/scheduler-job`), activé
  par `SCHEDULER_ENABLED=true`, et il existe un endpoint HTTP de dev
  (`POST /housing/dev/run-scheduler`, `ENV=dev` seulement).

Fichiers centraux :

| Fichier | Rôle |
|---|---|
| `internal/scheduler/model.go` | types d’entrée/sortie, durées, blocs, raisons de rejet |
| `internal/scheduler/allocate.go` | répartition alpha + plus grands restes |
| `internal/scheduler/plan.go` | `BuildPlan`, contexte, recherche locale, assemblage |
| `internal/scheduler/pack.go` | remplissage des shifts d’une résidence |
| `internal/scheduler/valid.go` | fusion des shifts trop vides, remplissage, équilibrage local |
| `internal/scheduler/balance.go` | équilibrage global matin/après-midi |
| `internal/scheduler/pair.go` | appairage matin + après-midi (ordre d’insertion) |
| `internal/scheduler/surplus.go` | phase 2 de réallocation ciblée |
| `internal/scheduler/travel.go` | modèle de trajet et tri des tâches |
| `internal/scheduler-job/scheduler_job.go` | boucle quotidienne, retries, catch-up, clôture |
| `internal/handler/dev_scheduler.go` | endpoint HTTP de dev pour lancer le plan |
| `internal/repository/scheduler.go` | lecture des unités, des demandes et des campus |
| `internal/repository/scheduler_write.go` | écriture transactionnelle du plan |
| `internal/repository/cleaning.go` | cycle de vie demande/tâche/shift, 7 jours |
| `internal/service/cleaning.go` | fenêtre de réservation, dimanche, offset de date |
| `internal/client/identity.go` | compte des opérateurs actifs et liste des superviseurs |

---

## 1. Modèle de données

### 1.1 Hiérarchie spatiale

```text
Campus
  └── Residence            (code numérique, ex. "12")
        └── Building       (code lettre, ex. "A")
              └── Floor     (numéro, ex. 2)
                    └── DormUnit
```

Un `dorm_unit` est soit :

- **living** : `room` ou `apart` ;
- **common** : `corridor`, `kitchen` ou `laundry`.

La table `dorm_units` porte `last_cleaned_at`, estampillé quand une tâche de
ménage est **complétée**. C’est cette colonne qui pilote :

- la règle des **7 jours** à la création d’une demande ;
- le flag **`due`** utilisé par l’allocation alpha.

Une unité est `due` quand :

```sql
last_cleaned_at IS NULL
OR last_cleaned_at <= now() - interval '7 days'
```

### 1.2 Durées utilisées par l’algorithme

Les durées sont des constantes Go, pas des colonnes SQL :

| Type | Durée |
|---|---:|
| `room` | 30 min |
| `apart` | 60 min |
| `corridor` | 15 min |
| `kitchen` | 45 min |
| `laundry` | 50 min |

`DurationFor` dans `model.go` est la seule source de vérité pour ces valeurs.

### 1.3 Entités et statuts

#### Demande de ménage — `cleaning_requests`

Statuts :

```text
pending → scheduled → completed
pending → rejected
scheduled → cancelled
pending → cancelled
```

Champs utiles au scheduler :

- `dorm_unit_id` ;
- `student_id`, `stay_id` ;
- `scheduled_date`, `slot` (`morning` / `afternoon`) ;
- `status` ;
- `rejection_reason`, `rejected_at`, `rejected_by` ;
- `year`, `iso_week` (héritage de l’ancien quota, encore remplis mais le quota
  n’est plus porté par ces colonnes).

Contraintes importantes :

- `uq_unit_one_live_request` : une unité ne peut avoir **qu’une seule demande
  vivante** (`pending` ou `scheduled`) à la fois.
- La règle des 7 jours est vérifiée dans le repository au moment de la création
  (`last_cleaned_at > now() - interval '7 days'` → refus).

#### Shift — `cleaning_shifts`

Un shift est une **demi-journée** :

- `block` ∈ `morning` / `afternoon` ;
- `start_time` / `end_time` imposés par un CHECK :
  - morning : `08:00–12:00` ;
  - afternoon : `13:00–17:00` ;
- `residence_id` obligatoire ;
- `operator_id` nullable (un shift peut être désassigné) ;
- `status` ∈ `planned` / `in_progress` / `completed` / `cancelled` ;
- index unique `(operator_id, shift_date, block)` : un opérateur ne peut pas
  avoir deux shifts dans le même bloc le même jour.

#### Tâche — `cleaning_tasks`

- `shift_id`, `dorm_unit_id` ;
- `cleaning_request_id` : `NULL` pour une zone commune, non nul pour une
  demande étudiante ;
- `block` : recopie du bloc du shift ;
- `task_order` : ordre d’exécution dans le shift ;
- `planned_start_time`, `planned_end_time` ;
- `travel_seconds` : trajet **avant** la tâche ;
- `status` ∈ `pending` / `in_progress` / `done` / `skipped` ;
- `started_at`, `completed_at`, `actual_duration_seconds`.

### 1.4 Ce que le scheduler reçoit exactement

`PlanInput` (dans `model.go`) :

```go
type PlanInput struct {
    Date       time.Time
    Residences []ResidenceInput
    Requests   []RequestInput
    NMax       int
}
```

Avec :

```go
type ResidenceInput struct {
    ID    int64
    Units []UnitInput
}

type UnitInput struct {
    ID       int64
    Code     string
    Building string
    Floor    int
    Type     UnitType
    Due      bool
}

type RequestInput struct {
    RequestID    int64
    UnitID       int64
    Block        Block
    RejectReason string
}
```

`NMax` est le nombre d’opérateurs-jours disponibles. Il n’est **pas** calculé
par le repository : `LoadPlanInput` le laisse à zéro et c’est l’appelant
(`scheduler-job`) qui le remplit avant d’appeler `BuildPlan`. Deux sources :

- le compte des **opérateurs actifs** du campus, remonté par Identity
  (`Identity.CountHousekeeperOperators` → `CountActiveHousekeeperOperators`) :
  `role = 'worker'`, `worker_role = 'housekeeper_operator'`,
  `status = 'active'`, `deleted_at IS NULL`, `campus_id` ;
- une valeur forcée via le endpoint de dev (`?nmax=`), utilisée uniquement en
  local pour planifier l’inventaire complet avec peu de vrais opérateurs.

Il n’y a plus de flag `--nmax` ni de `CountAssignedOperators`.

### 1.5 Lecture des données — `LoadPlanInput`

`LoadPlanInput(campusID, date)` fait deux lectures (unités et demandes). À côté,
`ListCampuses` renvoie `(id, code)` de tous les campus, ordonnés par id ; c’est
ce qui permet au job de planifier **tous les campus** d’une exécution, et non un
seul. `NMax` n’est **pas** lu par le repository (voir §1.4).

**1. Les unités du campus**

```sql
SELECT du.id, du.code, du.unit_type::text, b.code,
       fl.floor_number, b.residence_id,
       (du.last_cleaned_at IS NULL
        OR du.last_cleaned_at <= now() - interval '7 days') AS due
FROM dorm_units du
JOIN floors fl    ON fl.id = du.floor_id
JOIN buildings b  ON b.id = fl.building_id
JOIN residences r ON r.id = b.residence_id
WHERE r.campus_id = $1
ORDER BY b.residence_id, b.code, fl.floor_number, du.unit_number
```

Chaque `UnitInput.Due` est donc calculé par PostgreSQL, pas par Go.

**2. Les demandes en attente**

```sql
SELECT cr.id, cr.dorm_unit_id, cr.slot::text, cr.scheduled_date,
       s.status::text, s.end_date,
       (cr.scheduled_date < $1::date) AS expired,
       (s.status <> 'active' OR s.end_date < $1::date) AS stay_ended
FROM cleaning_requests cr
JOIN stays s        ON s.id = cr.stay_id
JOIN dorm_units du  ON du.id = cr.dorm_unit_id
JOIN floors fl      ON fl.id = du.floor_id
JOIN buildings b    ON b.id = fl.building_id
JOIN residences r   ON r.id = b.residence_id
WHERE cr.status = 'pending'
  AND cr.scheduled_date <= $1::date
  AND r.campus_id = $2
ORDER BY cr.id
```

Conséquences :

- on charge **toutes** les demandes `pending` dont la date est **inférieure ou
  égale** à la date planifiée (donc aussi le backlog des jours précédents) ;
- `expired` : la demande est datée avant le jour planifié ;
- `stay_ended` : le stay n’est plus `active`, ou sa `end_date` est antérieure à
  la date planifiée ;
- une demande avec `RejectReason` est conservée dans le plan pour être rejetée,
  mais elle n’est pas proposée au packing.

---

## 2. Cycle de vie complet

### 2.1 Ligne du temps normale

```text
J-1  20:00–23:59   l’étudiant crée une demande pour J
J    07:00         le scheduler-job calcule et écrit le plan de J
J    08:00–12:00   shifts du matin
J    13:00–17:00   shifts de l’après-midi
J    19:55         clôture des shifts de J encore ouverts (bookingStart − 5 min)
J+7               l’unité redevient `due`
```

### 2.2 Création d’une demande

`CleaningService.CreateCleaningRequest` :

1. vérifie que le slot est `morning` ou `afternoon` ;
2. résout la date cible ;
3. vérifie le dimanche ;
4. calcule `isoYear`, `isoWeek` ;
5. appelle `CreateFromActiveStay`.

#### Résolution de date

La fenêtre de réservation et le décalage de date sont **configurables** (voir
`config.Load`) :

- `BOOKING_WINDOW_START` / `BOOKING_WINDOW_END` : défaut `20:00` / `23:59`
  (inclus), heure locale du campus (`TIMEZONE`, défaut `Africa/Casablanca`).
- `BOOKING_DATE_OFFSET_DAYS` : défaut `1` (= demain). `0` = réservation pour
  aujourd’hui (démo), refusé si `ENV=prod`.

`resolveScheduledDate` :

1. calcule `now` en heure locale ;
2. si `nowMinutes < start` ou `nowMinutes > end` : `ErrOutsideBookingWindow` ;
3. la cible est `aujourd’hui + offset` (donc **demain** par défaut) ;
4. si le client fournit une date explicite, elle doit être exactement la cible,
   sinon `ErrNotTomorrow`.

Il n’y a plus de mode démo par flag `DEMO_*` ni de `WithDemoRules` : seul le
couple fenêtre/offset configure le calendrier.

Ensuite, si la date cible est un dimanche : `ErrSundayNoLiving`. Cette règle est
**toujours** appliquée dans le service, sans exception démo (et l’algorithme
fait de même, voir §4.2).

#### Repository — `CreateFromActiveStay`

1. Cherche le stay `active` de l’étudiant (un seul par étudiant, garanti par
   `uq_student_active_stay`).
2. Si `last_cleaned_at > now() - interval '7 days'` :
   `ErrUnitCleanedRecently`.
3. Insère une demande `pending`.
4. L’index `uq_unit_one_live_request` empêche une deuxième demande vivante sur
   la même unité.

### 2.3 Cutoff et plan

Le scheduler-job se réveille à **07:00** heure locale et, pour **chaque campus** :

1. résout le budget : `Identity.CountHousekeeperOperators(campusID)` ;
2. résout le superviseur : `Identity.ListHousekeeperSupervisors(campusID)`
   (premier id actif) ;
3. charge l’état du campus pour la date du jour (`LoadPlanInput`) ;
4. `BuildPlan` ;
5. `WritePlan` ;
6. les demandes acceptées passent `scheduled`, les autres `rejected` (fait par
   `WritePlan`, voir §13).

### 2.4 Exécution

Un opérateur voit ses tâches via l’API :

| Méthode | Route | Rôle |
|---|---|---|
| `GET` | `/housing/cleaning-tasks` | lister les tâches de l’opérateur |
| `POST` | `/housing/cleaning-tasks/{taskId}/start` | `pending → in_progress` |
| `POST` | `/housing/cleaning-tasks/{taskId}/complete` | `in_progress → done` |
| `POST` | `/housing/cleaning-tasks/{taskId}/skip` | `pending|in_progress → skipped` |

Transitions :

- **Start** : tâche `pending`, propriétaire = opérateur du shift. Écrit
  `started_at`, recalcule le statut du shift.
- **Complete** : tâche `in_progress`. Dans une transaction :
  - tâche `done`, `completed_at`, `actual_duration_seconds` ;
  - demande liée → `completed` ;
  - `dorm_units.last_cleaned_at = now()` ;
  - statut du shift recalculé.
- **Skip** : tâche `pending` ou `in_progress` → `skipped`. Si la tâche vient
  d’une demande :
  - demande → `cancelled` ;
  - l’unité **n’est pas** estampillée comme nettoyée ;
  - elle redevient donc bookable.
- **Close stale** : les shifts `planned`/`in_progress` dont la date est
  `<= through` voient leurs tâches non terminées passer `skipped`, leurs
  demandes `cancelled`, puis le shift passe `cancelled`. Les shifts déjà
  `completed` ne sont pas touchés.

#### Recalcul du statut d’un shift

`resolveShiftAfterTask` :

- s’il reste une tâche `pending` ou `in_progress` → `in_progress` ;
- sinon, s’il existe au moins une tâche `done` → `completed` ;
- sinon (toutes les tâches sont `skipped`) → `cancelled`.

La mise à jour ne s’applique qu’aux shifts `planned` ou `in_progress`.

### 2.5 Règle des 7 jours

Deux endroits, volontairement cohérents :

- **création de demande** : refus si
  `last_cleaned_at > now() - interval '7 days'` ;
- **allocation** : une unité est `due` si
  `last_cleaned_at IS NULL OR last_cleaned_at <= now() - interval '7 days'`.

Une unité nettoyée à l’instant `T` est donc refusée jusqu’à `T + 7 jours`, puis
redevient `due`. Le stamp est fait uniquement sur **complete**, jamais sur
**skip** ni sur une clôture de shift.

---

## 3. `BuildPlan` — vue d’ensemble

`BuildPlan` est le point d’entrée pur. Pseudo-code réel :

```go
func BuildPlan(input PlanInput) Plan {
    if input.NMax <= 0 || len(input.Residences) == 0 {
        // rejette toutes les demandes du campus, sans shift
        return plan
    }

    c := newPlanContext(input)
    morning, afternoon := c.initialHalfDayAlloc(input.NMax)
    c.optimizeHalfDays(morning, afternoon, 40)

    plan := c.buildHalfDays(morning, afternoon)
    if len(plan.NoCapacity) == 0 {
        return plan
    }

    // phase 2 ciblée
    moves, capReached := c.reallocateSurplus(morning, afternoon, 2*input.NMax)
    if moves == 0 {
        plan.NoCapacityBefore = len(plan.NoCapacity)
        return plan
    }

    final := c.buildHalfDays(morning, afternoon)
    if final est pire que plan {
        return plan // jamais de régression
    }
    final.NoCapacityBefore = ...
    final.Phase2Moves = moves
    final.Phase2CapReached = capReached
    return final
}
```

Les sections suivantes détaillent chaque étape.

---

## 4. Étape 1 — `newPlanContext`

Cette étape construit les index et les agrégats utilisés par toutes les
évaluations suivantes.

### 4.1 Index

Pour chaque résidence :

- `unitsByID` : `unitID → UnitInput` ;
- `unitResidence` : `unitID → residenceID` ;
- `unitsByResidence` : `residenceID → []UnitInput` ;
- `requestsByResidence` : `residenceID → []RequestInput` packables.

`resIDs` est trié par ID croissant. C’est essentiel : **aucune décision ne doit
dépendre de l’ordre d’itération d’une map Go**, sinon le plan ne serait pas
déterministe.

### 4.2 Dimanche

```go
sunday := input.Date.Weekday() == time.Sunday
```

Le dimanche est **toujours** common-only : il n’y a plus de `AllowSunday` dans
`PlanInput`.

Si `sunday` est vrai :

- `dueMinutes` de toutes les résidences reste à 0 ;
- aucune demande living n’entre dans `requestsByResidence`.

Les demandes restent dans `c.requests` pour être rejetées à la fin, avec la
raison `no_shift` (sauf raison explicite).

### 4.3 Minutes communes et minutes dues

Pour chaque unité :

- si `Type.IsCommon()` :
  `commonMinutes[residence] += DurationFor(type)` ;
- sinon, si `Due` et pas dimanche :
  `dueMinutes[residence] += DurationFor(type)`.

Les zones communes comptent donc **toujours**, qu’elles soient dues ou non :
elles sont nettoyées chaque jour.

Les `dueMinutes` comptent **toutes** les unités living dues, même celles qui
n’ont pas fait de demande. C’est la base de la fairness inter-jours : une
résidence dont beaucoup d’unités viennent d’être nettoyées pèse moins lourd le
lendemain.

### 4.4 Demandes retenues

Pour chaque `RequestInput` :

- si son `UnitID` n’appartient pas aux résidences du plan → **ignorée
  totalement** : elle n’est ni acceptée, ni rejetée. C’est le garde-fou
  inter-campus ;
- sinon elle entre dans `c.requests` ;
- si `RejectReason` est non vide (`stay_ended`, `expired`), elle n’est pas
  packée ;
- si on est dimanche, elle n’est pas packée non plus ;
- sinon elle entre dans `requestsByResidence[residence]`.

### 4.5 Tâches

Deux listes de tâches sont préparées :

- **communes** : une tâche par unité commune, `RequestID = nil`, bloc initial
  `morning` (le bloc pourra être changé par l’équilibrage) ;
- **living** : une tâche par demande packable, `RequestID` non nil, bloc imposé
  par la demande.

Le champ `Duration` est rempli avec `DurationFor`.

---

## 5. Étape 2 — allocation initiale alpha

### 5.1 Principe

Chaque résidence reçoit une part de l’effort :

```text
poids(k) = dueMinutes(k) + commonMinutes(k)
alpha(k) = poids(k) / somme(poids)
```

On répartit `NMax` opérateurs-jours entiers entre les résidences.

### 5.2 `AllocateAlpha`

1. Si `NMax <= 0`, retourne une map vide.
2. Calcule `poids` et `total`.
3. Si `total <= 0`, retourne une map vide.
4. Part entière :

   ```text
   n_k = floor(poids(k) * NMax / total)
   ```

5. Calcule les restes :

   ```text
   reste_k = (poids(k) * NMax) % total
   ```

6. Distribue les opérateurs-jours restants aux plus grands restes.
7. En cas d’égalité :
   - plus grande `commonMinutes` d’abord ;
   - puis plus petit `residenceID`.
8. Retourne la map.

Le résultat est déterministe et la somme vaut `NMax` quand `total > 0`.

### 5.3 Initialisation matin / après-midi

`initialHalfDayAlloc` :

```text
morning   = AllocateAlpha(...)
afternoon = copie de morning
```

Quand `total > 0`, chaque bloc somme donc à `NMax` séparément. C’est cohérent
avec la contrainte « un opérateur = au plus un shift par bloc ». Si
`total == 0`, `AllocateAlpha` retourne une map vide et aucun shift n’est ouvert.

### 5.4 `ensureCommonHalfDays`

Cette réparation garantit qu’aucune résidence n’a moins de demi-journées que ce
que ses **zones communes obligatoires** exigent.

`commonHalfDaysNeeded(k)` :

- prend les tâches communes de la résidence ;
- les packe seules, sans living, dans `PackResidenceBlocks(k, nil, common, 0, 0)` ;
- retourne le nombre de shifts ouverts.

Puis, tant qu’une résidence `receiver` a
`morning + afternoon < minDays` :

1. cherche un `donor` avec le plus grand surplus
   `morning[donor] + afternoon[donor] - minDays[donor]` ;
2. s’il n’y en a pas, abandonne (le plan sera probablement `OverBudget`) ;
3. déplace une demi-journée du bloc le plus rempli du donor vers le même bloc
   du receiver.

Cette étape ne crée ni ne détruit de demi-journée : elle conserve la somme par
bloc.

---

## 6. Étape 3 — recherche locale matin / après-midi

### 6.1 Objectif

`optimizeHalfDays` effectue au plus **40 transferts** d’une demi-journée entre
résidences. Un transfert ne concerne qu’un bloc à la fois : on peut déplacer un
matin sans déplacer l’après-midi.

Le score est lexicographique :

1. **maximiser le nombre de demandes living acceptées** ;
2. **minimiser le nombre de shifts sous-remplis**
   (`fill + travel < 210`).

### 6.2 `minDays` et contraintes de move

Pour chaque résidence :

```text
minDays[k] = commonHalfDaysNeeded(k)
```

Un move `(bloc, donor, receiver)` est valide si :

- `donor != receiver` ;
- `alloc[donor] > 0` ;
- après le move, le donor garde au moins `minDays[donor]` demi-journées au
  total ;
- ni le donor ni le receiver ne deviennent `OverBudget`.

### 6.3 Évaluation d’une résidence

`evaluateResidence(residence, morning, afternoon)` :

1. `PackResidenceBlocks(residence, living, common, morning, afternoon)` ;
2. `shifts := len(shifts)` ;
3. `overBudget := shifts > morning + afternoon` ;
4. `EnforceValidDays(shifts)` pour fusionner/réparer/équilibrer ;
5. compte :
   - `accepted` : tâches living encore présentes ;
   - `commonPlaced` : tâches communes encore présentes ;
   - `underfilled` : shifts non vides avec `Effective() < 210` ;
6. si `overBudget`, applique `accepted -= 1_000_000` : un état infaisable ne
   doit jamais paraître attractif.

Les résultats sont mis en cache par
`(residence, morning, afternoon)` : la recherche réévalue souvent les mêmes
états.

### 6.4 Boucle

À chaque itération :

1. calcule le score courant
   `(accepted, underfilled)` sur toutes les résidences ;
2. essaie tous les moves :
   - pour `half ∈ {morning, afternoon}` ;
   - pour chaque `donor` ;
   - pour chaque `receiver` ;
3. retient le meilleur move strictement meilleur :
   - `accepted` plus grand ;
   - ou `accepted` égal et `underfilled` plus petit ;
4. applique le move ;
5. s’arrête si aucun move n’améliore le score, ou après 40 moves.

---

## 7. Étape 4 — packing d’une résidence

`PackResidenceBlocks(residenceID, living, common, nMorning, nAfternoon)` est le
cœur du remplissage.

### 7.1 Ouverture des shifts

- `nMorning` shifts `morning`, slots `1..nMorning` ;
- `nAfternoon` shifts `afternoon`, slots `1..nAfternoon`.

### 7.2 Réserve pour les zones communes

```text
commonMinutes = somme des durées communes
capacité totale = (nMorning + nAfternoon) * 240
livingCap = max(0, capacité totale - commonMinutes)
```

Cette réserve empêche le living de consommer la place des zones communes.

### 7.3 Placement du living

Les tâches living sont triées par `Building`, `Floor`, `UnitCode`.

Pour chaque tâche :

1. si `livingPlaced + Duration > livingCap` → rejetée (`no_capacity`) ;
2. sinon `insertTask` :
   - seuls les shifts du **même bloc** que la demande sont candidats ;
   - `sortedFit` vérifie `fill + travel <= 240` après insertion et tri ;
   - choisit le shift avec le **trajet résultant le plus petit**, puis, à
     égalité, celui qui a le **plus gros fill actuel** (pour remplir les bins
     avant d’en ouvrir d’autres) ;
3. si aucun shift ne convient → rejetée (`no_capacity`).

### 7.4 Placement des zones communes

Les communes sont triées par durée décroissante, puis par code.

Pour chaque tâche commune :

1. `insertCommon` choisit d’abord le bloc avec le **plus d’espace effectif
   restant**, puis l’autre ;
2. dans ce bloc, `insertTaskInBlock` applique la même règle que `insertTask`
   (trajet minimal, puis fill maximal) ;
3. si aucune place :
   - `displaceForCommon` essaie de libérer de la place en retirant une tâche
     living, **la plus courte d’abord** ;
   - la tâche living déplacée est ensuite replacée ailleurs dans son bloc ; si
     elle ne rentre plus, elle est rejetée `no_capacity` ;
   - si aucune victime ne permet de placer la commune, on passe au shift
     suivant ;
4. en dernier recours, ouvre **un shift supplémentaire** dans le bloc le plus
   léger et y met la commune. Ce shift fait dépasser le budget
   `nMorning + nAfternoon` → le caller marquera la résidence `OverBudget`.

### 7.5 Sortie

- les shifts vides sont supprimés ;
- chaque shift est trié par `Building`, `Floor`, `UnitCode` ;
- retourne `(shifts, rejectedLiving)`.

Les zones communes ne sont **jamais** dans `rejectedLiving` : elles sont soit
placées, soit à l’origine d’un shift supplémentaire / `OverBudget`.

---

## 8. Étape 5 — journée valide et consolidation

`EnforceValidDays(shifts)` traite chaque résidence séparément.

### 8.1 `mergeUnderfilled`

Pour chaque bloc :

1. collecte les shifts non vides avec `Effective() < 210` ;
2. les trie par `Effective()` croissant ;
3. pour chaque shift source, vide-le :
   - chaque tâche est proposée à `placeForMerge` ;
   - living : uniquement dans son bloc ;
   - common : n’importe quel bloc ;
   - `placeForMerge` choisit le shift non vide avec le trajet minimal puis le
     fill maximal ;
4. si une tâche living ne peut pas être replacée → **rejetée** (`no_shift`) ;
5. si une commune ne peut pas être replacée → elle reste dans le shift source
   (elle est obligatoire).

Les shifts devenus vides sont supprimés.

### 8.2 `repairFill`

Tant qu’il existe un shift non vide sous 210 :

1. prend le shift le moins rempli ;
2. cherche une tâche d’un autre shift qui :
   - rentre dans le shift bas (`fill + travel <= 240`) ;
   - améliore son `Effective()` ;
   - ne rend pas le donor sous 210 (sauf s’il devient vide) ;
3. déplace la tâche qui donne le meilleur gain ;
4. s’arrête si aucun move n’améliore.

C’est du best-effort : un shift peut rester sous 210 si le volume total ne
permet pas de faire mieux.

### 8.3 `balanceBlocks`

Objectif : dans une résidence, les shifts matin et après-midi diffèrent d’au
plus 1, sans dépasser les budgets par bloc donnés au packer.

1. compte `maxMorning`, `maxAfternoon` avant consolidation ;
2. sépare les shifts :
   - ceux qui portent du living ont un bloc **fixe** ;
   - les shifts common-only sont **libres** ;
3. calcule une cible matin :
   - au moins `fixedMorning` ;
   - au plus `total - fixedAfternoon` ;
   - bornée par `maxMorning` et `total - maxAfternoon` ;
   - cible naturelle `(total+1)/2` ;
4. assigne les shifts libres pour atteindre la cible ;
5. recopie `task.Block = shift.Block` et renumérote les slots par bloc.

Cela garantit qu’une résidence ne transforme pas un après-midi en un matin
supplémentaire au-delà du budget.

---

## 9. Étape 6 — équilibrage global

`balanceGlobally(shifts)` travaille sur tout le campus.

- Si `morning - afternoon > 1`, cherche une résidence où `morning > afternoon`
  et un shift **common-only** dans le bloc matin ; le bascule en après-midi.
- Symétrique si `afternoon - morning > 1`.
- Ne touche jamais un shift qui porte du living.
- Si aucun basculement n’est possible, renumérote et s’arrête.

But : rendre le pairing global possible (assez de matins et d’après-midis pour
former des journées complètes), sans casser l’équilibre local d’une résidence.

---

## 10. Étape 7 — assemblage du plan

`buildHalfDays(morning, afternoon)` :

1. Pour chaque résidence (ordre trié) :
   - si `morning+afternoon == 0` :
     - si `commonMinutes > 0` → `OverBudget` ;
     - toutes ses demandes packables → `noCapacity` ;
     - continue ;
   - `PackResidenceBlocks` avec les budgets ;
   - si le nombre de shifts retournés dépasse `morning+afternoon` →
     `OverBudget` ;
   - les tâches living rejetées par le pack → `noCapacity` ;
   - `EnforceValidDays` (les tâches living abandonnées à ce stade ne sont pas
     dans `noCapacity` ; elles finiront `no_shift`) ;
   - ajoute les shifts au plan.
2. `balanceGlobally` sur tous les shifts.
3. Construit `accepted` à partir des tâches avec `RequestID`.
4. Pour chaque demande de `c.requests` :
   - si dans `accepted` → `plan.Accepted` ;
   - sinon → `plan.Rejected`, avec la raison explicite si elle existe.
5. Pour chaque rejet :
   - si dans `noCapacity` → `no_capacity` ;
   - sinon, si aucune raison → `no_shift`.
6. Trie `Accepted` et `Rejected` par ID.

### 10.1 Raisons de rejet

| Raison | Origine |
|---|---|
| `no_capacity` | le pack n’a pas pu placer la tâche dans la résidence (capacité, trajet, réserve commune), ou la résidence n’a aucune demi-journée |
| `no_shift` | la demande n’a pas trouvé de place après consolidation, ou c’est un dimanche, ou aucune autre raison |
| `expired` | `scheduled_date < date planifiée` |
| `stay_ended` | stay non `active` ou `end_date < date planifiée` |

### 10.2 `OverBudget`

`OverBudget` contient les résidences dont les zones communes obligatoires
demandent plus de demi-journées que le budget, ou pour lesquelles le pack a dû
ouvrir un shift supplémentaire.

`WritePlan` refuse tout plan avec `OverBudget` non vide en renvoyant
`ErrPlanInfeasible` : il vaut mieux ne rien écrire qu’un plan qui perd des zones
communes.

---

## 11. Étape 8 — phase 2 de réallocation ciblée

La phase 2 ne s’exécute que si le plan initial contient au moins un
`no_capacity`.

### 11.1 Principe

Déplacer une demi-journée d’une résidence **sans rejet** vers une résidence qui
a encore des rejets.

### 11.2 Entrées

- `morning`, `afternoon` courants ;
- `minDays[k] = commonHalfDaysNeeded(k)` ;
- borne `maxMoves = 2 × NMax`.

### 11.3 Boucle

À chaque itération :

1. `rejectedCounts` : pour chaque résidence,
   `len(requestsByResidence) - eval.accepted` (clampé à 0) ;
2. choisit le **receiver** avec le plus de rejets ; si 0 → fin ;
3. essaie chaque `half` et chaque `donor != receiver` :
   - `alloc[donor] > 0` ;
   - le donor garde `minDays[donor]` ;
   - le donor n’a **aucun rejet** ;
   - après le move, le donor ne perd aucune demande acceptée ;
   - ni donor ni receiver ne deviennent `OverBudget` ;
   - les zones communes du donor et du receiver restent toutes placées ;
4. score :
   - `deltaAccepted` doit être `>= 0` ;
   - si `deltaAccepted == 0`, il faut `deltaUnderfilled < 0` ;
   - retient le meilleur `deltaAccepted`, puis le meilleur
     `deltaUnderfilled` ;
5. applique le meilleur move ; incrémente `moves`.

La fonction retourne `moves` et `capReached` (vrai si la borne `2×NMax` a été
atteinte).

### 11.4 Garde-fou final

Après reconstruction :

- si le nouveau plan a **plus** de `no_capacity` que l’ancien ;
- ou **plus** de `OverBudget` ;

alors l’ancien plan est conservé. La phase 2 ne peut jamais dégrader le plan.

### 11.5 Limite connue

La phase 2 choisit **le receiver avec le plus de rejets** et s’arrête si aucun
donor ne l’améliore. Elle n’essaie pas le deuxième receiver. C’est un optimum
local, pas un optimum global.

---

## 12. Pairing

`PairShifts(shifts)` :

1. groupe les shifts par résidence ;
2. trie chaque bloc par résidence, bloc, slot, code de première tâche ;
3. dans chaque résidence, apparie les `min(morning, afternoon)` premiers
   shifts : `pair[i] = (morning[i], afternoon[i])` ;
4. les matins et après-midis restants sont appariés **entre résidences** dans
   l’ordre trié ;
5. les shifts qui restent sont des **singles**.

Un `Pair` représente une journée complète pour un opérateur : matin + après-midi,
éventuellement dans deux résidences différentes du même campus. Un `single` est
une demi-journée isolée.

Depuis que les shifts sont écrits **non assignés**, `PairShifts` ne sert plus à
affecter un opérateur commun aux deux blocs : il ne fait que fixer un ordre
d’insertion déterministe dans `WritePlan` (les pairs d’abord, puis les singles).
L’affectation réelle des opérateurs est faite ensuite par un superviseur.

Propriété : le nombre d’opérateurs nécessaires est `len(pairs) + len(singles)`.
L’algorithme garantit, via la recherche locale et l’équilibrage, que ce nombre
ne dépasse pas `NMax` quand le plan n’est pas `OverBudget`.

---

## 13. Persistance — `WritePlan`

`WritePlan(ctx, date, plan, supervisorID)` écrit le plan pour un campus et une
date. Le `supervisorID` est passé par l’appelant (`scheduler-job`) : c’est le
premier id de `Identity.ListHousekeeperSupervisors(campusID)`.

### 13.1 Refus immédiat

Si `plan.OverBudget` n’est pas vide, `WritePlan` retourne `ErrPlanInfeasible`.
Aucun shift n’est écrit.

### 13.2 Transaction et verrou

1. `tx := pool.Begin()` ;
2. charge `residenceID → campusID` (`loadResidenceCampus`) ;
3. groupe les shifts par campus ;
4. pour chaque campus, prend un verrou consultatif PostgreSQL :
   `cleaning-plan:<date>:<campusID>` ;
5. vérifie s’il existe déjà un shift pour `(date, campus)` sur l’un des campus
   concernés :
   - si oui → retourne `ErrPlanAlreadyExists`.

Le verrou sérialise deux runs concurrents sur le même couple campus/date. Il n’y
a **plus** de lecture de `housekeeper_assignments` : les shifts sont écrits non
assignés.

### 13.3 Affectation des opérateurs

Il n’y a plus de sélection d’opérateurs dans `WritePlan`. Les shifts sont créés
avec `operator_id = NULL` ; un superviseur les affecte plus tard via
`AssignShiftOperator` (qui valide le compte dans Identity puis écrit
`cleaning_shifts.operator_id` et, le cas échéant, la `housekeeper_assignments`
du partenaire). Le budget `NMax` est donc un plafond de planification : si le
nombre d’opérateurs actifs est trop petit, `WritePlan` n’échoue pas faute
d’opérateurs — c’est le plan qui rejette des demandes (`no_capacity`), ou qui
devient `OverBudget` quand les communes ne rentrent pas.

### 13.4 Écriture des shifts

Pour chaque campus :

1. `PairShifts(shifts)` (uniquement pour un ordre d’insertion déterministe) ;
2. pour chaque `Pair` : un shift `morning` puis un shift `afternoon` ;
3. pour chaque `single` : un shift dans son bloc.

`insertShift` écrit :

```text
operator_id = NULL, supervisor_id, campus_id, shift_date,
start_time, end_time, status='planned', residence_id, block
```

Avec `08:00–12:00` pour `morning` et `13:00–17:00` pour `afternoon`.

### 13.5 Écriture des tâches

`insertBlock` :

1. insère le shift ;
2. `insertTasks` :
   - `task_order` commence à 1 pour chaque shift ;
   - curseur initial `08:00` ou `13:00` ;
   - pour chaque tâche :
     - `travel = TravelMinutes(précédente, courante)` (0 pour la première) ;
     - `planned_start = curseur + travel` ;
     - `planned_end = planned_start + Duration` ;
     - `cursor = planned_end` ;
     - insère `block`, `planned_start_time`, `planned_end_time`,
       `travel_seconds = travel*60` ;
     - `status = 'pending'` ;
     - `cleaning_request_id` = `NULL` pour une commune, l’ID sinon.

Le tri des tâches est celui de `sortTasks` : `Building`, `Floor`, `UnitCode`.
Le trajet est donc calculé sur cet ordre, pas sur un ordre TSP.

### 13.6 Mise à jour des demandes

- **acceptées** :

  ```sql
  UPDATE cleaning_requests
     SET status = 'scheduled'
   WHERE id = ANY($1)
     AND status = 'pending'
  ```

- **rejetées** :

  ```sql
  UPDATE cleaning_requests
     SET status = 'rejected',
         rejected_at = now(),
         rejection_reason = $2
   WHERE id = ANY($1)
     AND status = 'pending'
  ```

  Groupées par raison. `rejected_by` n’est pas rempli par le scheduler : la
  colonne reste `NULL`, ce qui signifie « décision système ».

### 13.7 Commit et résumé

Tout est dans une seule transaction. En cas d’erreur, rien n’est écrit.

`WriteSummary` retourne :

- `Shifts` : nombre de shifts demi-journée ;
- `Tasks` : nombre de tâches ;
- `Scheduled` : nombre de demandes acceptées ;
- `Rejected` : nombre de demandes rejetées.

### 13.8 « Idempotence »

Le comportement réel est : **un second `WritePlan` pour le même couple
campus/date est refusé** avec `ErrPlanAlreadyExists`. Ce n’est pas une
idempotence au sens « rejouer donne le même succès », mais un refus explicite.

Conséquence opérationnelle : le scheduler-job classe `ErrPlanAlreadyExists`
comme **erreur permanente** (`isPermanentPlanError`) et **ne la retente pas** —
un run en double (redémarrage + catch-up, ou second réplica) est simplement
loggé « plan already exists, skipping ».

---

## 14. Déclenchement — `scheduler-job`

Il n’y a plus de binaire ni de flags CLI. Le plan est calculé par le processus
du serveur housing, dans `internal/scheduler-job`, lancé en goroutine si
`SCHEDULER_ENABLED=true` (`cmd/server/main.go`). La boucle vit jusqu’à
l’annulation du contexte (arrêt du serveur) ; un panic est récupéré et n’arrête
que le job, pas l’API.

### 14.1 Configuration

| Variable | Défaut | Rôle |
|---|---|---|
| `SCHEDULER_ENABLED` | `false` | active la goroutine du job |
| `TIMEZONE` | `Africa/Casablanca` | fuseau des cutoffs |
| `BOOKING_WINDOW_START` | `20:00` | base de l’heure de clôture (start − 5 min) |
| `BOOKING_WINDOW_END` | `23:59` | borne haute de la fenêtre de réservation |
| `BOOKING_DATE_OFFSET_DAYS` | `1` | offset de la date cible de réservation |

### 14.2 Boucle quotidienne (`Run`)

1. **Catch-up plan** : si l’heure est dans `[07:00, 12:00)` (fenêtre
   `catchUpWindow = 5 h`), lance immédiatement le plan pour la date du jour.
2. **Catch-up close** : clôture les shifts obsolètes (`through = hier`, ou
   `aujourd’hui` si l’heure de clôture du jour est déjà passée).
3. **Boucle** : calcule le prochain cutoff plan (07:00) et le prochain cutoff
   close (`bookingStart − 5 min`, soit 19:55 par défaut) ; exécute le plus
   proche des deux ; recommence.

### 14.3 Plan d’un campus (`planCampus`)

1. budget = `Identity.CountHousekeeperOperators(campusID)` (ou `?nmax=` du dev) ;
2. `supervisors = Identity.ListHousekeeperSupervisors(campusID)` ;
3. si budget `<= 0` → erreur permanente « no active housekeeper operators » ;
4. si aucun superviseur → erreur permanente « no active housekeeper supervisor » ;
5. `LoadPlanInput(campusID, date)` ;
6. `input.NMax = budget` ;
7. `plan := scheduler.BuildPlan(input)` ;
8. `WritePlan(ctx, date, plan, supervisors[0])`.

### 14.4 Retries et erreurs permanentes

`planCampusWithRetry` / `closeWithRetry` : **5 tentatives**, backoff exponentiel
`5s` doublé à chaque essai, plafonné à `60s`.

`isPermanentPlanError` arrête les retries dès la première tentative pour :

- `ErrPlanAlreadyExists` (plan déjà écrit) ;
- `ErrPlanInfeasible` (communes hors budget) ;
- pas d’opérateurs actifs / pas de superviseur actif ;
- `model.ErrDirectoryMisconfigured` (auth/token Identity).

`ListCampuses` est lui-même retenté (un échec transitoire à 07:00 ne doit pas
faire perdre la journée de tous les campus).

### 14.5 Endpoint de dev

`POST /housing/dev/run-scheduler`, enregistré **seulement si `ENV=dev`** :

- auth Bearer requise ; rôle `worker` + (`housekeeper_supervisor` ou
  `housing_manager`), statut vérifié dans Identity ;
- paramètres optionnels : `?date=YYYY-MM-DD` (défaut : demain, en heure locale)
  et `?nmax=` (1..10000) qui remplace le budget Identity pour tous les campus ;
- appelle `PlanAllCampusesWithBudget` et renvoie un résultat par campus
  (`planned`, `already_exists`, ou `failed` avec l’erreur).

## 21. Carte des fonctions clés

| Fonction | Fichier | Rôle |
|---|---|---|
| `BuildPlan` | `plan.go` | orchestration complète |
| `newPlanContext` | `plan.go` | index, dimanche, minutes dues/communes |
| `initialHalfDayAlloc` | `plan.go` | alpha + réparation communes |
| `ensureCommonHalfDays` | `plan.go` | minimum de demi-journées communes |
| `optimizeHalfDays` | `plan.go` | recherche locale 40 moves |
| `evaluateResidence` | `plan.go` | score d’une résidence |
| `buildHalfDays` | `plan.go` | packing + consolidation + raisons |
| `reallocateSurplus` | `surplus.go` | phase 2 ciblée |
| `PackResidenceBlocks` | `pack.go` | packing d’une résidence |
| `insertTask` / `insertCommon` | `pack.go` | placement trajet-aware |
| `displaceForCommon` | `pack.go` | libérer de la place pour une commune |
| `EnforceValidDays` | `valid.go` | fusion/remplissage/équilibrage local |
| `mergeUnderfilled` | `valid.go` | fusion des shifts < 210 |
| `repairFill` | `valid.go` | remontée des shifts sous 210 |
| `balanceBlocks` | `valid.go` | équilibre matin/après-midi par résidence |
| `balanceGlobally` | `balance.go` | équilibre global campus |
| `PairShifts` | `pair.go` | appairage matin/après-midi |
| `TravelMinutes` / `sortTasks` | `travel.go` | trajet et ordre des tâches |
| `AllocateAlpha` | `allocate.go` | alpha + plus grands restes |
| `LoadPlanInput` | `repository/scheduler.go` | lecture des unités/demandes |
| `ListCampuses` | `repository/scheduler.go` | liste des campus (id, code) |
| `WritePlan` | `repository/scheduler_write.go` | persistance transactionnelle (shifts non assignés) |
| `insertShift` / `insertTasks` | `repository/scheduler_write.go` | écriture shifts/tâches |
| `CreateFromActiveStay` | `repository/cleaning.go` | création de demande + 7 jours |
| `StartTask` / `CompleteTask` / `SkipTask` | `repository/cleaning.go` | exécution |
| `CloseStaleShifts` | `repository/cleaning.go` | clôture des shifts obsolètes |
| `SetShiftOperator` | `repository/cleaning.go` | affectation/désaffectation d’un shift |
| `resolveScheduledDate` | `service/cleaning.go` | fenêtre de réservation + offset |
| `Run` / `planCampus` | `scheduler-job/scheduler_job.go` | boucle quotidienne 07:00 / close, retries |
| `PlanAllCampusesWithBudget` | `scheduler-job/scheduler_job.go` | plan de tous les campus (dev endpoint) |
| `DevRunSchedulerHandler` | `handler/dev_scheduler.go` | `POST /housing/dev/run-scheduler` |
| `CountHousekeeperOperators` | `client/identity.go` | budget opérateurs actifs |
| `ListHousekeeperSupervisors` | `client/identity.go` | liste des superviseurs actifs |

---

## 22. Glossaire

- **Living** : unité habitable (`room`, `apart`).
- **Common** : zone commune (`corridor`, `kitchen`, `laundry`).
- **Due** : unité living non nettoyée depuis au moins 7 jours.
- **Shift** : demi-journée d’un opérateur (`morning` ou `afternoon`).
- **Block** : synonyme de demi-journée.
- **Pair** : matin + après-midi d’un même opérateur.
- **Single** : demi-journée non appairée.
- **OverBudget** : résidence dont les communes obligatoires dépassent le budget.
- **no_capacity** : rejet par manque de place dans la résidence.
- **no_shift** : rejet faute de shift valide après consolidation.
- **expired** : demande dont la date est passée.
- **stay_ended** : stay terminé/non actif avant la date planifiée.
