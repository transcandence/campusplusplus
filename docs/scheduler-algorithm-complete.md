# Algorithme de planification du ménage — référence complète

> **Lecture du code au 2026-12-13.**
> Ce document est autonome : il ne s’appuie sur aucun autre fichier `.md`
> existant. Il décrit le comportement réellement implémenté dans
> `services/housing/api`, du modèle de données jusqu’aux tests, et termine par
> ce qui a été exécuté et ce qui ne l’a pas encore été.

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
14. CLI et daemon — `cmd/scheduler`
15. Mode démo
16. Tests — inventaire complet
17. Résultats observés lors des exécutions
18. Ce qui a été exécuté
19. Ce qui n’a PAS encore été exécuté
20. Points de vigilance non couverts par les tests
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
  `OverBudget` et `WritePlan` refuse de l’écrire.
- **Les demandes étudiantes sont optionnelles** : elles peuvent être acceptées
  (`scheduled`) ou rejetées (`no_capacity`, `no_shift`, `expired`,
  `stay_ended`).
- **Le calcul est pur** : `BuildPlan` ne touche ni la base, ni HTTP, ni le temps.
  Il prend un `PlanInput` et rend un `Plan`.
- **La persistance est séparée** : `WritePlan` traduit le `Plan` en lignes
  `cleaning_shifts`, `cleaning_tasks` et met à jour les `cleaning_requests`.
- **Aucun endpoint HTTP ne déclenche le scheduler** : le déclenchement passe par
  le binaire `cmd/scheduler` (dry-run, write, close, daemon). C’est un choix de
  scope, pas un oubli de câblage.

Fichiers centraux :

| Fichier | Rôle |
|---|---|
| `internal/scheduler/model.go` | types d’entrée/sortie, durées, blocs, raisons de rejet |
| `internal/scheduler/allocate.go` | répartition alpha + plus grands restes |
| `internal/scheduler/plan.go` | `BuildPlan`, contexte, recherche locale, assemblage |
| `internal/scheduler/pack.go` | remplissage des shifts d’une résidence |
| `internal/scheduler/valid.go` | fusion des shifts trop vides, remplissage, équilibrage local |
| `internal/scheduler/balance.go` | équilibrage global matin/après-midi |
| `internal/scheduler/pair.go` | appairage matin + après-midi |
| `internal/scheduler/surplus.go` | phase 2 de réallocation ciblée |
| `internal/scheduler/travel.go` | modèle de trajet et tri des tâches |
| `internal/repository/scheduler.go` | lecture des unités et des demandes |
| `internal/repository/scheduler_write.go` | écriture transactionnelle du plan |
| `cmd/scheduler/main.go` | CLI, daemon, retries, catch-up, clôture |
| `internal/repository/cleaning.go` | cycle de vie demande/tâche/shift, 7 jours |
| `internal/service/cleaning.go` | fenêtre de réservation, dimanche, règles démo |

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
    AllowSunday bool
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

`NMax` est le nombre d’opérateurs-jours disponibles. Il peut être :

- calculé automatiquement : nombre d’opérateurs distincts affectés à au moins
  une résidence du campus (`CountAssignedOperators`) ;
- forcé par `--nmax`.

`AllowSunday` lève la règle « dimanche = common only ». Il est destiné au mode
démo.

### 1.5 Lecture des données — `LoadPlanInput`

Le repository fait deux lectures.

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
J    07:00         le daemon calcule et écrit le plan de J
J    08:00–12:00   shifts du matin
J    13:00–17:00   shifts de l’après-midi
J    19:55         clôture des shifts de J encore ouverts
J+7               l’unité redevient `due`
```

### 2.2 Création d’une demande

`CleaningService.CreateCleaningRequest` :

1. vérifie que le slot est `morning` ou `afternoon` ;
2. résout la date cible ;
3. vérifie le dimanche ;
4. calcule `isoYear`, `isoWeek` ;
5. appelle `CreateFromActiveStay`.

#### Résolution de date — mode normal

- Si l’heure locale est **strictement avant 20:00** :
  `ErrOutsideBookingWindow`.
- Sinon, la cible est **demain**.
- Si le client fournit une date explicite, elle doit être exactement demain,
  sinon `ErrNotTomorrow`.

La fenêtre est donc `20:00–23:59` heure locale du campus. Il n’y a pas de cas
« aujourd’hui » en mode normal.

#### Résolution de date — mode démo

Si `demoBookForToday` est vrai :

- la cible est **aujourd’hui** ;
- la fenêtre `20:00–23:59` est ignorée ;
- la date explicite fournie par le client est ignorée.

Ensuite, si la date cible est un dimanche et que `demoAllowSunday` est faux :
`ErrSundayNoLiving`.

#### Repository — `CreateFromActiveStay`

1. Cherche le stay `active` de l’étudiant (un seul par étudiant, garanti par
   `uq_student_active_stay`).
2. Si `last_cleaned_at > now() - interval '7 days'` :
   `ErrUnitCleanedRecently`.
3. Insère une demande `pending`.
4. L’index `uq_unit_one_live_request` empêche une deuxième demande vivante sur
   la même unité.

### 2.3 Cutoff et plan

Le daemon se réveille à **07:00** heure locale :

1. charge l’état du campus pour la date du jour ;
2. `BuildPlan` ;
3. `WritePlan` ;
4. met les demandes acceptées en `scheduled`, les autres en `rejected`.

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
sunday := input.Date.Weekday() == time.Sunday && !input.AllowSunday
```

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

`WritePlan` refuse tout plan avec `OverBudget` non vide : il vaut mieux ne rien
écrire qu’un plan qui perd des zones communes.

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

Propriété : le nombre d’opérateurs nécessaires est `len(pairs) + len(singles)`.
L’algorithme garantit, via la recherche locale et l’équilibrage, que ce nombre
ne dépasse pas `NMax` quand le plan n’est pas `OverBudget`.

---

## 13. Persistance — `WritePlan`

`WritePlan(date, plan, supervisorID)` écrit le plan pour un campus et une date.

### 13.1 Refus immédiat

Si `plan.OverBudget` n’est pas vide, retourne une erreur. Aucun shift n’est
écrit.

### 13.2 Transaction et verrou

1. `tx := pool.Begin()` ;
2. charge `residenceID → campusID` ;
3. groupe les shifts par campus ;
4. pour chaque campus, prend un verrou consultatif PostgreSQL :
   `cleaning-plan:<date>:<campusID>` ;
5. vérifie s’il existe déjà un shift pour `(date, campus)` :
   - si oui → erreur « a plan already exists » ;
6. charge `housekeeper_assignments` : `residenceID → []operatorID`.

Le verrou sérialise deux runs concurrents sur le même couple campus/date.

### 13.3 Sélection des opérateurs

Pour chaque campus :

1. `PairShifts` ;
2. `campusOperatorPool` : union triée et dédupliquée des opérateurs affectés
   aux résidences qui ont des shifts ;
3. `pickOperators` :
   - un opérateur distinct par pair et par single ;
   - préfère les opérateurs affectés à la résidence du pair (ou aux deux
     résidences si le pair est inter-résidences) ;
   - sinon, prend le premier opérateur libre du pool campus ;
   - si le pool est épuisé → erreur « not enough operators ».

C’est ici que se manifeste un `NMax` supérieur au pool réel : le plan peut être
calculé par `BuildPlan`, mais `WritePlan` échoue faute d’opérateurs.

### 13.4 Écriture des shifts

Pour chaque pair :

- un shift matin ;
- un shift après-midi ;
- même `operatorID` pour les deux.

Pour chaque single :

- un shift dans son bloc.

`insertShift` écrit :

```text
operator_id, supervisor_id, campus_id, shift_date,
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
campus/date est refusé**. Ce n’est pas une idempotence au sens « rejouer donne
le même succès », mais un refus explicite. Le test d’intégration
`TestWritePlanPersistsHalfDayPlan` attend cette erreur.

Conséquence opérationnelle : le catch-up du daemon traite ce refus comme une
erreur transitoire et retente 5 fois. C’est un point de vigilance, pas un bug
de calcul.

---

## 14. CLI et daemon — `cmd/scheduler`

### 14.1 Flags

| Flag | Défaut | Rôle |
|---|---|---|
| `--campus` | `rabat` | code campus |
| `--date` | vide | date `YYYY-MM-DD` ; en dry-run, vide = demain |
| `--nmax` | `0` | opérateurs-jours ; `0` = count des affectations |
| `--supervisor` | `0` | user ID superviseur, requis pour `--write`/`--daemon` |
| `--tz` | `Africa/Casablanca` | fuseau du daemon et de la date par défaut |
| `--write` | `false` | calcule et persiste |
| `--close` | `false` | annule les shifts obsolètes et sort |
| `--daemon` | `false` | boucle 07:00 + 19:55 |
| `--verbose` | `false` | affiche tous les shifts et tâches |
| `--plan-file` | vide | écrit la sortie verbose dans un fichier |

### 14.2 Modes

#### Dry-run

1. résout la date : demain si `--date` est vide ;
2. `loadInput` ;
3. `BuildPlan` ;
4. `printPlan` ou `writePlanFile`.

Aucune écriture en base.

#### Write

`runOnce` :

1. `loadInput` ;
2. `BuildPlan` ;
3. `WritePlan` ;
4. si `--plan-file`, écrit le fichier **après** le commit (le fichier et la base
   restent cohérents) ;
5. affiche le résumé.

#### Close

`--close` :

- `through = time.Now().In(loc)` ;
- `CloseStaleShifts(through)` ;
- affiche le nombre de shifts/tâches/demandes annulés.

Attention : `--close` manuel utilise **la date du jour**, donc il annule aussi
les shifts du jour encore ouverts. Le daemon, lui, attend 19:55.

#### Daemon

`daemonLoop` :

1. **Catch-up au démarrage** :
   - `catchUpCutoff(now)` retourne aujourd’hui 07:00 si
     `07:00 <= now < 12:00` ;
   - dans ce cas, `runWithRetry` pour la date du jour ;
2. **Close catch-up** :
   - `through = hier` ;
   - si `now >= 19:55`, `through = aujourd’hui` ;
   - `closeWithRetry(through)` ;
3. boucle :
   - calcule `nextCutoff` (prochain 07:00) et `nextCloseCutoff` (prochain 19:55) ;
   - exécute le prochain événement ;
   - plan → `runWithRetry` ;
   - close → `closeWithRetry` ;
   - continue jusqu’à annulation du contexte.

`runWithRetry` et `closeWithRetry` :

- **5 tentatives** ;
- backoff `5s, 10s, 20s, 40s, 60s` (plafonné à 60s).

### 14.3 `loadInput`

1. `CampusIDByCode` ;
2. `operatorDays = nmax` ;
3. si `nmax == 0` : `CountAssignedOperators(campusID)` ;
4. si 0 → erreur explicite ;
5. `LoadPlanInput(campusID, date)` ;
6. `input.NMax = operatorDays` ;
7. `input.AllowSunday = DEMO_ALLOW_SUNDAY` (lu directement dans
   l’environnement, sans garde `ENV=prod`).

### 14.4 Affichage

`printPlanTo` affiche :

- date, campus, résidences, demandes, opérateurs-jours ;
- shifts, acceptés, rejetés ;
- rejets par raison ;
- phase 2 (`phase2 moves`, `no_capacity avant → après`, cap atteint) ;
- zones communes placées / total ;
- `slot demand` : demande matin / après-midi ;
- `common by block` : communes matin / après-midi ;
- `rejected by slot` : rejets par bloc ;
- `reject rate` : rejets / demandes du bloc ;
- minutes de tâches et de trajet ;
- `WARNING` si `OverBudget` ;
- `shifts by block`, `pairs`, `singles`, `operators` ;
- shifts par résidence ;
- en verbose : chaque shift avec ses tâches ordonnées.

### 14.5 Compose et daemon

Le service compose `housing-scheduler` :

- utilise la même image que housing ;
- commande `./scheduler --daemon --write --campus ... --tz ... --supervisor ...` ;
- est dans le profil `scheduler` ;
- `SCHEDULER_SUPERVISOR_ID` vaut `0` par défaut, donc le conteneur échoue si la
  variable n’est pas fournie ;
- `make up` ne démarre pas ce profil.

Il n’y a **aucune route HTTP** pour lancer le scheduler. Le déclenchement est
uniquement CLI/daemon/compose.

---

## 15. Mode démo

Le mode démo **ne change pas l’algorithme**. Il ne change que le calendrier.

### 15.1 Configuration housing

`config.Load` :

```text
DemoMode         = DEMO_MODE (défaut false)
DemoBookForToday = DEMO_BOOK_FOR_TODAY (défaut DemoMode)
DemoAllowSunday  = DEMO_ALLOW_SUNDAY (défaut DemoMode)
```

Garde-fou :

```go
if Env == "prod" && (DemoMode || DemoBookForToday || DemoAllowSunday) {
    return error
}
```

Ce garde-fou existe **uniquement dans le service housing**. `cmd/scheduler` lit
`DEMO_ALLOW_SUNDAY` directement, sans vérifier `ENV`.

### 15.2 Service housing

`WithDemoRules(bookForToday, allowSunday)` :

- `demoBookForToday` : cible aujourd’hui, ignore la fenêtre `20:00–23:59` ;
- `demoAllowSunday` : autorise le living le dimanche.

### 15.3 Scheduler

`AllowSunday` est passé par `loadInput` depuis `DEMO_ALLOW_SUNDAY`.

Quand il est vrai, `newPlanContext` ne traite pas le dimanche comme
common-only : les demandes living sont packées normalement.

### 15.4 Compose démo

`infra/compose/docker-compose.demo.yml` surcharge **uniquement** le service
`housing` :

```yaml
ENV: demo
DEMO_MODE: "true"
DEMO_BOOK_FOR_TODAY: "true"
DEMO_ALLOW_SUNDAY: "true"
```

Le service `housing-scheduler` n’est pas surchargé.

### 15.5 `tools/demo/demo.sh`

Quatre modes.

#### `seed`

1. `reset_demo` ;
2. compte les unités éligibles :
   - `room` ou `apart` ;
   - sans stay `planned`/`active` ;
   - sans demande non annulée sur la même année/semaine ISO ;
3. `N=0` → toutes les unités éligibles ;
4. sélection :
   - `spread` : round-robin par résidence ;
   - `concentrated` : `ORDER BY id LIMIT N` (premières résidences) ;
   - remet `last_cleaned_at = NULL` sur les unités sélectionnées, pour que la
     règle des 7 jours ne bloque pas la démo ;
5. insère un stay `active` par unité, pour des students synthétiques
   `900000000 + rn`, `end_date = plan_date + 30` ;
6. insère une demande `pending` par unité, slot réparti selon `SLOT_RATIO`
   (`student_id % 100 < morningPercent`) ;
7. lance le vrai scheduler avec `DEMO_ALLOW_SUNDAY=true` par défaut,
   `--write --supervisor`, `--plan-file <repo>/plan.txt` ;
8. assigne un shift matin et un shift après-midi au compte worker via l’API ;
9. affiche un résumé.

#### `reset`

1. supprime les tâches et shifts du plan du jour pour le campus ;
2. supprime les tâches, demandes et stays des students synthétiques
   (`900000000..900999999`).

Limite : ne cancelle pas les demandes `scheduled` réelles (par exemple
`student1`) ; `demo-student` le fait.

#### `student`

1. `reset` ;
2. annule les demandes `pending`/`scheduled` de `student1` ;
3. utilise son stay actif, ou en crée un sur une unité libre ;
4. annule les demandes de la semaine sur cette unité ;
5. remet `last_cleaned_at = NULL` ;
6. affiche les étapes du parcours cliquable.

#### `schedule`

1. vérifie qu’aucune demande `scheduled` n’existe pour la date — la requête ne
   filtre **pas** le campus ;
2. supprime le plan du jour ;
3. relance le scheduler ;
4. assigne le shift contenant la tâche de `student1` au worker ;
5. assigne le shift le plus chargé de l’autre bloc au worker.

Date par défaut : `TZ=Africa/Casablanca date +%F`.

---

## 16. Tests — inventaire complet

### 16.1 Fixtures

- `buildResidence` : résidence synthétique, `floors` étages, un corridor par
  étage, `unitsPerFloor` living par étage, une cuisine et une buanderie au
  rez-de-chaussée.
- `scene` : 3 résidences, 12 opérateurs-jours, une demande par unité living,
  blocs alternés matin/après-midi.
- `demandScene` : une résidence, 230 min de communes (6 corridors, 2 cuisines,
  1 buanderie), 24 chambres toutes demandées l’après-midi, `NMax=3`.
- `dbSeedResidence` / `dbSeedInput` : layout réel Rabat :
  - 20 résidences, 5 étages ;
  - R1–R4 : 8 bâtiments, 4 appartements par étage ;
  - R5–R8 : 8 bâtiments, 15 chambres par étage ;
  - R9–R20 : 3 bâtiments, 15 chambres par étage ;
  - un corridor par étage ;
  - cuisines aux étages 0, 2, 4 ;
  - une buanderie par résidence ;
  - 820 unités communes, 5 740 unités living ;
  - `NMax=113`.

### 16.2 Tests unitaires du scheduler

| Test | Ce qu’il vérifie |
|---|---|
| `TestCommonNeverRejected` | toutes les zones communes sont placées |
| `TestCapacity` | aucun shift ne dépasse `fill + travel <= 240` |
| `TestRequestsPartitioned` | accepted + rejected = toutes les demandes ; accepted placée exactement une fois |
| `TestDeterministic` | deux `BuildPlan` donnent le même plan canonique |
| `TestCommonWithoutRequests` | les communes sont nettoyées même sans demande |
| `TestTravelModel` | 0 même étage ; 3 même bâtiment étages 1→4 ; 1 bâtiment adjacent ; 10 plafonné |
| `TestAllocateAlpha` | exemple 9600/18000/6750 + communes 1730/1730/680, `N=10` → 3/5/2 |
| `TestScale` | layout réel, 5 740 demandes, 113 opérateurs-jours : capacité, `shifts <= 2N`, pas d’`OverBudget`, communes placées, partition, rejets `no_capacity` |
| `TestBalancedBlocks` | layout réel sans demande : chaque shift >= 210, écart matin/après-midi <= 1 par résidence, les deux blocs utilisés, communes placées |
| `TestDemandAwareBlockAllocation` | 24 demandes après-midi + 230 min communes, `N=3` : 1 shift matin / 3 après-midi, les 9 communes vont le matin, 24/24 acceptées |
| `TestPairShiftsPrefersSameResidence` | paires intra-résidence d’abord, puis inter-résidences |
| `TestPairShiftsLeavesOddShiftSingle` | un bloc impair devient un single |
| `TestGlobalPairingBalance` | layout réel sans demande : matin == après-midi, 0 single, `pairs == morning` |
| `TestRebalanceMovesUnusedOperatorDays` | R1 8 demandes après-midi, R2 40 unités dues sans demande, `N=2` : les 8 sont acceptées grâce à la recherche locale |
| `TestExplicitRejectReasons` | `stay_ended` / `expired` sont conservés et jamais acceptés |
| `TestWeeklyCoverage` | 6 jours, toutes les unités dues demandent, état due/nettoyée glissant : seuil couverture >= 92 %, shifts valides >= 95 % |
| `TestDailyCoverage` | une demande tous les 7 unités + communes : seuil couverture >= 90 %, validité >= 95 % |
| `TestSundayIsCommonOnly` | dimanche : 0 living accepté, communes toutes placées, rejets `no_shift` |
| `TestSundayAllowSundayAcceptsLiving` | `AllowSunday=true` : living accepté |
| `TestMissingOperatorForCommonIsOverBudget` | 3 résidences communes, `N=1` → `OverBudget` |
| `TestOverBudgetResidence` | 20 cuisines + 2 buanderies = 1000 min, `N=1` → `OverBudget`, plus de shifts que `2N` |

### 16.3 Invariants globaux — `checkPlanInvariants`

Utilisé par les tests compréhensifs. Il vérifie :

1. `accepted + rejected = nombre de demandes` ;
2. pas de doublon accepté/rejeté ;
3. une demande acceptée apparaît exactement une fois ;
4. une demande rejetée n’apparaît nulle part ;
5. chaque tâche a la bonne unité, le bon bloc, la bonne durée ;
6. aucun shift vide ;
7. `Effective() <= 240` ;
8. communes toutes placées si le plan n’est pas `OverBudget` ;
9. `shifts <= 2*NMax` ;
10. `morning <= NMax` et `afternoon <= NMax` ;
11. `len(pairs) + len(singles) <= NMax` (le plan est staffable) ;
12. `no_capacity` est un sous-ensemble des rejets avec la bonne raison ;
13. toute demande rejetée a une raison valide.

### 16.4 Tests compréhensifs

| Test | Contenu |
|---|---|
| `TestComprehensiveScenarios` | petits scénarios + layout réel : common only, toutes les demandes, tout matin, tout après-midi, 1 opérateur, 0 opérateur ; invariants + déterminisme |
| `TestComprehensiveRandomizedWeeks` | 10 seeds par défaut (`SCHEDULER_WEEK_SEEDS`), 6 jours, 90 % des unités dues demandent, ratio matin 20–80 % par résidence, `NMax=113` ; seuils couverture >= 80 %, validité >= 95 % |
| `TestComprehensiveInfeasibleBudget` | 20 cuisines + 2 buanderies, `N=1` → `OverBudget` et invariants |
| `TestComprehensiveForeignCampusRequests` | une demande dont l’unité n’est pas dans le plan n’est ni acceptée, ni rejetée, ni annotée |
| `BenchmarkBuildPlanRealSeed` | benchmark sur le layout réel |

### 16.5 Tests de la phase 2

| Test | Contenu |
|---|---|
| `TestReallocateSurplusMovesHalfDayFromIdleResidence` | R1 10 appartements matin, R2 10 chambres sans demande, `N=6`, allocation 1/1 + 2/2 : la phase déplace un matin de R2 vers R1, augmente les acceptés, conserve la somme |
| `TestBuildPlanSkipsSurplusPhaseWhenNothingIsRejected` | une commune, `N=1` : `NoCapacityBefore=0`, `Phase2Moves=0` |

### 16.6 Tests CLI

| Test | Contenu |
|---|---|
| `TestPrintPlanToIncludesDetailedShiftsWhenVerbose` | le mode verbose affiche les shifts et les tâches |
| `TestPrintPlanToOmitsDetailedShiftsWhenNotVerbose` | le mode normal ne les affiche pas |
| `TestWritePlanFile` | écriture du fichier plan |
| `TestPrintPlanToIncludesCommonBlockRatios` | ratios communes matin/après-midi |
| `TestPrintPlanToIncludesRejectedBlockRatios` | ratios de rejet par bloc |
| `TestPrintPlanToIncludesPairingBreakdown` | pairs/singles/operators |
| `TestNextCutoff` | prochain 07:00 (avant, exactement, après, tard) |
| `TestNextCloseCutoff` | prochain 19:55 |
| `TestCatchUpCutoff` | fenêtre 07:00–12:00 |

### 16.7 Tests repository — unitaires

| Test | Contenu |
|---|---|
| `TestPickOperatorsPrefersResidenceThenCampus` | priorité résidence, puis pool campus, puis single |
| `TestPickOperatorsFailsWhenCampusPoolIsShort` | erreur si le pool est trop petit |

### 16.8 Tests repository — intégration DB

Ces tests sont **skippés** si `TEST_DATABASE_URL` n’est pas défini.

| Test | Contenu |
|---|---|
| `TestCompleteTaskClosesCleaningAndStampsUnit` | start → complete : tâche `done`, demande `completed`, shift `completed`, `last_cleaned_at` estampillé, nouvelle demande refusée pour 7 jours |
| `TestSupervisorViewsAndSkip` | listes superviseur (demandes, shifts, affectations), localisation dénormalisée de la tâche, start → `in_progress`, skip → tâche `skipped`, demande `cancelled`, shift `cancelled`, suppression d’affectation |
| `TestWritePlanPersistsHalfDayPlan` | plan → shifts + tâches, planned start/end, travel, demande `scheduled`, second `WritePlan` refusé |
| `TestLoadPlanInputKeepsOtherCampusesPending` | un run campus A ne touche pas les demandes `pending` du campus B |
| `TestCloseStaleShifts` | shifts obsolètes annulés, tâches `skipped`, demandes `cancelled`, shifts `completed` intacts |

### 16.9 Tests service et stays

| Test | Contenu |
|---|---|
| `TestResolveScheduledDateBookingWindow` | 19:59 refusé, 20:00–23:59 accepté, cible demain |
| `TestResolveScheduledDateExplicitDate` | date explicite = demain, sinon refus |
| `TestCreateCleaningRequestUsesTomorrowInWindow` | création dans la fenêtre → demain |
| `TestCreateCleaningRequestRejectsOutsideWindowBeforeRepo` | refus avant d’appeler le repository |
| `TestCreateCleaningRequestRejectsSunday` | dimanche production → `ErrSundayNoLiving` |
| `TestCreateCleaningRequestDemoBooksToday` | démo → aujourd’hui |
| `TestCreateCleaningRequestDemoAllowsSunday` | démo → dimanche autorisé |
| `TestTodayUsesServiceTimezoneAndDateOnly` | date locale sans heure |
| `TestValidateCheckInWindow` | fenêtre de check-in |
| `TestValidateCheckOutWindow` | fenêtre de check-out |
| `TestValidateCreateRequiresStrictlyIncreasingDates` | `end_date > start_date` |

---

## 17. Résultats observés lors des exécutions

Les valeurs suivantes viennent d’exécutions réelles du 2026-12-13.

### 17.1 `TestScale`

```text
scale: 5740 requests, 226 shifts, 840 accepted,
       4900 rejected (4900 no_capacity), 59.7 ms
```

Interprétation : **toutes** les unités living demandent le même jour. C’est un
stress de capacité, pas une journée réaliste. La capacité disponible
(`113 × 480 = 54 240 min`) ne peut pas couvrir les ~191 400 minutes de living
plus ~22 000 minutes de communes. Les 4 900 rejets `no_capacity` sont donc
attendus.

### 17.2 `TestWeeklyCoverage`

```text
weekly: 5443/5740 living accepted (94.8% coverage),
        1355 valid shifts (99.9%)
```

Six jours, toutes les unités dues demandent, l’état `due` est remis à `false`
après acceptation : les unités non acceptées peuvent redemander les jours
suivants.

### 17.3 `TestDailyCoverage`

```text
daily: 820 requests, 781 accepted, 39 rejected (95.2% coverage),
       215 shifts, 215 valid (100.0%), 820 common,
       reasons=map[no_capacity:26 no_shift:13]
```

### 17.4 Semaines aléatoires — 3 seeds exécutés

```text
seed=1 coverage=94.2% valid=99.9% accepted=5407/5740 shifts=1356
seed=2 coverage=94.0% valid=100.0% accepted=5397/5740 shifts=1356
seed=3 coverage=94.2% valid=100.0% accepted=5405/5740 shifts=1356
```

Le test par défaut utilise 10 seeds ; `SCHEDULER_WEEK_SEEDS=30` permet de
monter à 30.

---

## 18. Ce qui a été exécuté

### 18.1 Tests Go — tous les modules

Commande :

```bash
make test target=go
```

Résultat : **succès** pour :

- `api-gateway` ;
- `platform/go` ;
- `services/identity/api` ;
- `services/housing/api`.

### 18.2 Housing — tests unitaires

Commandes :

```bash
cd services/housing/api
go test ./... -count=1
go vet ./...
```

Résultat :

- `internal/scheduler` : **ok**, ~10,9 s ;
- `cmd/scheduler` : **ok** ;
- `internal/repository` : **ok** (mais les tests d’intégration sont skippés,
  voir §19) ;
- `internal/service` : **ok** ;
- `go vet` : **aucun problème**.

### 18.3 Tests ciblés avec logs

Commandes :

```bash
go test ./internal/scheduler \
  -run 'TestScale|TestDailyCoverage|TestWeeklyCoverage' -v -count=1

SCHEDULER_WEEK_SEEDS=3 go test ./internal/scheduler \
  -run TestComprehensiveRandomizedWeeks -v -count=1
```

Résultats : voir §17.

---

## 19. Ce qui n’a PAS encore été exécuté

Cette section est volontairement explicite : elle liste ce qui reste à valider,
pour que personne ne suppose que c’est déjà couvert.

### 19.1 Tests d’intégration base de données

**Non exécutés** car `TEST_DATABASE_URL` n’est pas défini. Le helper
`integrationPool` fait `t.Skip("TEST_DATABASE_URL is not set")`.

Tests concernés :

- `TestCompleteTaskClosesCleaningAndStampsUnit` ;
- `TestSupervisorViewsAndSkip` ;
- `TestWritePlanPersistsHalfDayPlan` ;
- `TestLoadPlanInputKeepsOtherCampusesPending` ;
- `TestCloseStaleShifts`.

Pour les lancer :

```bash
cd services/housing/api
TEST_DATABASE_URL='postgres://campus:123456@localhost:5432/campus_housing?sslmode=disable' \
  go test ./... -count=1 -v
```

Prérequis : PostgreSQL démarré, migrations housing appliquées.

### 19.2 Test spécifique 7 jours

**Non exécuté** dans cette session.

```bash
make test-7day
```

Ce test prouve :

- tâche `done` ;
- demande `completed` ;
- `dorm_units.last_cleaned_at` estampillé ;
- nouvelle demande refusée avec `ErrUnitCleanedRecently`.

### 19.3 E2E HTTP

**Non exécuté** dans cette session.

```bash
make up
make e2e-housing
```

Le script `tools/e2e/cleaning.sh` :

- crée un campus/résidence jetable ;
- teste la fenêtre de réservation ;
- insère des demandes ;
- lance le vrai binaire scheduler ;
- vérifie `scheduled`, puis `completed` après start/complete ;
- nettoie.

Il doit être lancé en **calendrier production** (`make up`), pas après
`make demo-up`.

### 19.4 Stress test 30 seeds

**Non exécuté** : seulement 3 seeds ont été lancés ici.

```bash
cd services/housing/api
SCHEDULER_WEEK_SEEDS=30 go test ./internal/scheduler \
  -run TestComprehensiveRandomizedWeeks -v -count=1
```

### 19.5 Détecteur de data races

**Non exécuté**.

```bash
cd services/housing/api
go test -race ./internal/scheduler -count=1
```

### 19.6 Frontend — typecheck

**Non exécuté** : l’environnement local utilise Node.js `v20.20.2`, alors que
le repo demande Node `>=24` et que pnpm `11.28.8` exige au moins Node
`v22.13`. La commande a échoué au démarrage de pnpm avec :

```text
ERR_UNKNOWN_BUILTIN_MODULE: No such built-in module: node:sqlite
```

Ce n’est pas un échec du code frontend : c’est un problème d’environnement.
À relancer avec un Node conforme :

```bash
pnpm --filter ./frontend exec tsc --noEmit -p tsconfig.json
```

### 19.7 Tests TypeScript

**Non exécutés**.

```bash
pnpm --recursive test
```

### 19.8 Lint

**Non exécuté**.

```bash
make lint
```

### 19.9 Vérification de la génération OpenAPI

**Non exécutée** : `make gen ... check=1` régénère les fichiers puis fait un
`git diff --exit-code`. Comme elle peut modifier le worktree, elle n’a pas été
lancée ici.

```bash
make gen target=go check=1 service=housing
make gen target=ts check=1 service=housing
```

À exécuter si on veut prouver que `generated.go` et `generated/housing.ts` sont
bien à jour par rapport à `openapi.yaml`.

### 19.10 Démo live

**Non exécutés** :

- `make demo-up` ;
- `N=20 make demo` ;
- `make demo-student` ;
- `make demo-schedule` ;
- parcours UI `/cleaning/request` et `/housekeeper` ;
- `make demo-reset`.

Ces commandes modifient la base et nécessitent la stack Docker.

### 19.11 Référence Python

**Non exécuté** :

```bash
python3 tools/algo2_test.py
```

C’est un harness séparé, avec un générateur de demande différent ; il ne fait
pas partie des tests Go.

### 19.12 CI

**Inexistante** : `.github/workflows` ne contient qu’un `.gitkeep`. Aucun test
n’est lancé automatiquement sur une PR.

---

## 20. Points de vigilance non couverts par les tests

Ces points sont issus de la lecture du code. Ils ne sont pas tous des bugs de
calcul, mais ils ne sont pas couverts par la suite actuelle.

1. **`cmd/scheduler` et `DEMO_ALLOW_SUNDAY`** : la variable est lue sans garde
   `ENV=prod`. Le service housing a ce garde, pas le binaire scheduler.
2. **Catch-up et plan déjà existant** : `WritePlan` refuse un second plan ;
   `runWithRetry` traite ce refus comme une erreur transitoire et retente
   5 fois. Le comportement est sûr mais bruyant.
3. **`demo.sh reset`** : ne cancelle pas les demandes `scheduled` réelles
   (`student1`). `demo-student` le fait, `demo-reset` non.
4. **`demo.sh schedule`** : la vérification « demandes déjà `scheduled` » ne
   filtre pas le campus.
5. **`--nmax` > pool réel** : `BuildPlan` peut produire un plan que
   `WritePlan` refusera faute d’opérateurs. Il n’y a pas de validation en
   amont.
6. **`NMax <= 0` avec des communes** : le early-return rejette toutes les
   demandes sans marquer `OverBudget`, donc les zones communes ne sont pas
   signalées. Ce cas est difficilement atteignable via la CLI, mais il existe
   dans le code.
7. **Phase 2 locale** : elle s’arrête au premier receiver non améliorable sans
   essayer le suivant. C’est un optimum local.
8. **Métriques phase 2** : `NoCapacityBefore`, `Phase2Moves`,
   `Phase2CapReached` ne sont pas persistés en base ; ils n’existent que dans
   l’objet `Plan` et dans `plan.txt`.
9. **Absences** : `NMax` est le nombre d’opérateurs affectés, pas le nombre
   réellement présents.
10. **Fairness par opérateur** : alpha assure la fairness inter-jours et
    inter-résidences ; la variance de charge entre opérateurs n’est pas
    optimisée.
11. **Trajet** : heuristique `1 min/bâtiment + 1 min/étage`, plafonnée à 10,
    pas de TSP. Les codes bâtiment doivent être des lettres pour que l’écart
    de bâtiment soit significatif.
12. **Common all-or-nothing** : si les communes ne rentrent pas, `OverBudget`
    et refus du plan ; pas de report partiel.
13. **Pas d’endpoint HTTP** : le scheduler n’est déclenchable que par CLI,
    daemon ou compose. Ce n’est pas un bug de câblage ; c’est le scope
    implémenté.

---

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
| `WritePlan` | `repository/scheduler_write.go` | persistance transactionnelle |
| `pickOperators` | `repository/scheduler_write.go` | affectation des opérateurs |
| `CreateFromActiveStay` | `repository/cleaning.go` | création de demande + 7 jours |
| `StartTask` / `CompleteTask` / `SkipTask` | `repository/cleaning.go` | exécution |
| `CloseStaleShifts` | `repository/cleaning.go` | clôture des shifts obsolètes |
| `resolveScheduledDate` | `service/cleaning.go` | fenêtre de réservation |
| `daemonLoop` | `cmd/scheduler/main.go` | 07:00 / 19:55 / catch-up |
| `printPlanTo` | `cmd/scheduler/main.go` | sortie humaine et `plan.txt` |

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
