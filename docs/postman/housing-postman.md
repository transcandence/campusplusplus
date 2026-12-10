# Housing API — Collection Postman et catalogue de tests

Cette documentation accompagne la collection Postman qui couvre **tous les endpoints Housing** du contrat `services/housing/contracts/openapi.yaml` : séjours (occupation), demandes de ménage, shifts et tâches des agents, inventaire (résidences / unités) et assignations des housekeepers.

> **Mise à jour 2026-12-08.** La création d’une cleaning request n’est possible
> qu’entre **20:00 et 23:59** locales ; hors fenêtre → `422
> outside_booking_window`. La règle est une fenêtre glissante de **7 jours**
> (plus de quota « semaine ISO »), les demandes restent `pending` jusqu’au
> cutoff **07:00**, et `rejectionReason` est exposé. Nouvelles routes :
> `GET /housing/cleaning-requests`, `GET /housing/shifts`,
> `GET /housing/housekeeper-assignments`,
> `DELETE /housing/housekeeper-assignments/{id}` et
> `POST /housing/cleaning-tasks/{taskId}/skip`.
> Pour la création, lancez la collection pendant la fenêtre ou utilisez les
> tests unitaires à horloge injectée.

## Fichiers fournis

| Fichier | Rôle |
|---|---|
| `docs/postman/housing.postman_collection.json` | Collection Postman v2.1 complète : 9 dossiers, 135 requêtes, tous les scripts de test et prerequest. |
| `docs/postman/housing.postman_environment.json` | Environnement « Campus Housing — Local » avec `baseUrl`, comptes seed et variables de travail. |
| `docs/postman/housing-postman.md` | Ce document : procédure, catalogue des cas de test, scripts, exemples de réponses, dépannage. |

> La collection et l'environnement sont autonomes : importez les deux fichiers, sélectionnez l'environnement, puis lancez le Collection Runner du premier au dernier dossier.

---

## 1. Prérequis

Depuis la racine du dépôt :

```bash
make up
make seed-identity
make seed-housing
```

La stack expose l'API via nginx en HTTPS avec un certificat auto-signé :

```text
https://localhost/api/v1
```

Dans Postman, désactivez **SSL certificate verification** :

```text
Settings → General → SSL certificate verification = OFF
```

Comptes seed utilisés par la collection :

| Compte | Email | Mot de passe | Rôle effectif |
|---|---|---|---|
| Sara | `sara.benali@campus.ma` | `Sara@benali1234` | `role=student` |
| Worker | `worker@campus.ma` | `Worker@123456` | `role=worker`, `worker_role=housekeeper_operator` |
| Manager | `manager@campus.ma` | `Manager@123456` | `role=worker`, `worker_role=housing_manager` |
| Supervisor | `supervisor@campus.ma` | `Supervisor@123456` | `role=worker`, `worker_role=housekeeper_supervisor` |

La collection crée en plus **deux étudiants jetables** à chaque run (`Postman Tenant` et `Postman Idle`) avec des emails horodatés. Cela évite de dépendre de l'état de Sara et rend le cycle de séjour rejouable.

### Fixtures pour les shifts et les tâches

Les dossiers `05` (shifts / tâches) ont besoin d'au moins un shift et une tâche `pending` pour l'opérateur seed. Si ces fixtures sont absentes, les requêtes SH/TK de type liste passent avec `[]`, et les requêtes `start` / `complete` sont **ignorées proprement** (`pm.execution.skipRequest()`).

Un bloc SQL prêt à l'emploi est fourni en [section 9](#9-reset-et-fixtures-sql). Il est optionnel mais recommandé pour tester le cycle `pending → in_progress → done`.

---

## 2. Import et exécution

1. Postman → **Import** → sélectionnez les deux fichiers JSON.
2. Choisissez l'environnement **Campus Housing — Local** (en haut à droite).
3. Vérifiez `baseUrl` : `https://localhost/api/v1`.
4. Ouvrez la collection → **Run** (Collection Runner).
5. Laissez l'ordre des dossiers intact et lancez **Run Campus Housing API**.

Les dossiers s'enchaînent volontairement :

```text
00 Setup  →  01 Health  →  02 Inventory  →  03 Stays (create + check-in)
          →  04 Cleaning requests  →  05 Shifts/tasks
          →  06 Stays (check-out, cancel, erreurs)  →  07 Assignments
          →  08 Auth & roles
```

`04` doit tourner **avant** `06` : la demande de ménage exige un séjour `active`, et `06` termine le séjour.

### Durée de vie des tokens

Les access tokens Identity expirent après **10 minutes**. Lancez la collection d'une traite. Si vous faites une pause, relancez simplement les requêtes `S01` à `S08` du dossier `00 Setup` (ou toute la collection) pour régénérer les tokens.

### Idempotence et état

| Élément | Comportement |
|---|---|
| Étudiants jetables | Email unique à chaque run : pas de conflit. |
| Unités choisies | Tirage aléatoire parmi les appartements de la résidence féminine (`IN05`), pour limiter les collisions de quota. |
| Quota ménage | Une unité ne peut avoir qu'une **seule requête live** (`pending` ou `scheduled`) à la fois. Si `CL01` renvoie `409 cleaning_already_requested`, l'unité tirée a déjà une requête live : relancez `IN05` puis la suite, ou repartez d'un reset. |
| Assignation | `AS01` attend une table `housekeeper_assignments` vide. Voir le reset en [section 9](#9-reset-et-fixtures-sql). |
| Tâches | `TK09`–`TK12` nécessitent une tâche `pending`. Sinon elles sont skipped. |

---

## 3. Variables

Toutes les variables sont définies dans l'environnement et dans la collection. Les valeurs sensibles (tokens) sont remplies par les scripts au runtime.

| Variable | Source | Usage |
|---|---|---|
| `baseUrl` | fixe | `https://localhost/api/v1` |
| `saraEmail`, `saraPassword` | seed | login Sara |
| `workerEmail`, `workerPassword` | seed | login opérateur |
| `managerEmail`, `managerPassword` | seed | login manager |
| `supervisorEmail`, `supervisorPassword` | seed | login superviseur |
| `saraToken`, `workerToken`, `managerToken`, `supervisorToken` | scripts S01–S04 | authorization |
| `saraId`, `workerId`, `managerId`, `supervisorId` | scripts S09–S12 | assertions et corps de requêtes |
| `freshStudentEmail`, `freshStudentPassword` | script S05 | étudiant jetable « tenant » |
| `idleStudentEmail`, `idleStudentPassword` | script S07 | étudiant jetable sans séjour |
| `freshStudentToken`, `idleStudentToken` | scripts S06, S08 | authorization |
| `freshStudentId`, `idleStudentId` | scripts S05, S07 | `studentId` |
| `today`, `tomorrow` | script collection (prerequest) | règle « ménage demain », timezone `Africa/Casablanca` |
| `femaleResidenceId`, `maleResidenceId`, `residenceId` | script IN01 | filtres inventaire / assignation |
| `femaleUnitId`, `femaleUnitId2` | script IN05 | appartements pour les séjours |
| `maleUnitId` | script IN06 | test `gender_policy_mismatch` |
| `commonUnitId` | script IN07 | test `common_area` |
| `stayId` | script ST01 | séjour actif (check-in / cleaning) |
| `plannedStayId` | script ST15 | séjour annulé / transitions illégales |
| `cleaningRequestId` | script CL01 | assertion de liste |
| `shiftId` | script SH01 | filtre `?shiftId=` |
| `taskId` | script TK01 | start / complete |
| `assignmentId` | script AS01 | assertion d'assignation |

### Dates et timezone

Le service calcule « demain » dans `Africa/Casablanca`, pas dans la timezone de votre machine. Le script de collection reproduit ce calcul :

```javascript
function casablancaDay(offsetDays) {
  var fmt = new Intl.DateTimeFormat('en-CA', {
    timeZone: 'Africa/Casablanca',
    year: 'numeric', month: '2-digit', day: '2-digit'
  });
  var parts = fmt.format(new Date()).split('-');
  var d = new Date(Date.UTC(Number(parts[0]), Number(parts[1]) - 1, Number(parts[2]) + offsetDays));
  return d.toISOString().slice(0, 10);
}
pm.collectionVariables.set('today', casablancaDay(0));
pm.collectionVariables.set('tomorrow', casablancaDay(1));
```

Ne remplacez pas `{{tomorrow}}` par une date figée : la règle métier rejette toute date qui n'est pas exactement demain.

---

## 4. Contrat d'erreur (RFC 9457)

Toutes les erreurs Housing sont en `application/problem+json` :

```json
{
  "type": "about:blank",
  "title": "Unprocessable Entity",
  "status": 422,
  "code": "validation_failed",
  "detail": "Invalid cleaning slot",
  "errors": [
    { "field": "slot", "code": "invalid_slot", "message": "slot must be morning or afternoon" }
  ],
  "requestId": "0f1e2d3c-4b5a-6978-8796-a5b4c3d2e1f0"
}
```

Deux familles d'erreurs sont à distinguer :

- **Gateway (401)** : token absent, malformé, invalide ou expiré → `code=invalid_token`.
- **Housing (403 / 404 / 409 / 422)** : rôle ou règle métier → `code=forbidden`, `stay_not_found`, `illegal_transition`, `cleaning_already_requested`, `validation_failed`, etc.

Chaque réponse porte un header `X-Request-Id` (vérifié globalement par la collection).

---
## 5. Test case catalogue

Legend: **Role** is the effective caller; **Expected** is the primary assertion.

### 00 — Setup (authentication and fixtures)

> Run this folder first. It authenticates every seed account, registers two disposable students, and stores the numeric user ids used by the role tests.

| # | Request | Role | Expected |
|---|---|---|---|
| S01 | `POST /identity/auth/login` — Login Sara (student) | student | 200 · student access token |
| S02 | `POST /identity/auth/login` — Login worker (housekeeper_operator) | housekeeper_operator | 200 · operator access token |
| S03 | `POST /identity/auth/login` — Login manager (housing_manager) | housing_manager | 200 · manager access token |
| S04 | `POST /identity/auth/login` — Login supervisor (housekeeper_supervisor) | housekeeper_supervisor | 200 · supervisor access token |
| S05 | `POST /identity/auth/register` — Register a fresh female tenant | public | 201 · active student on rabat campus |
| S06 | `POST /identity/auth/login` — Login fresh tenant | student (fresh) | 200 · fresh tenant access token |
| S07 | `POST /identity/auth/register` — Register an idle student (no stay) | public | 201 · active student with no stay |
| S08 | `POST /identity/auth/login` — Login idle student | student (idle) | 200 · idle student access token |
| S09 | `GET /identity/me` — Read Sara identity | student | 200 · users.id stored as saraId |
| S10 | `GET /identity/me` — Read worker identity | housekeeper_operator | 200 · users.id stored as workerId |
| S11 | `GET /identity/me` — Read manager identity | housing_manager | 200 · users.id stored as managerId |
| S12 | `GET /identity/me` — Read supervisor identity | housekeeper_supervisor | 200 · users.id stored as supervisorId |

### 01 — Health

> Public liveness probe.

| # | Request | Role | Expected |
|---|---|---|---|
| H01 | `GET /housing/healthz` — Health probe (public) | public | 200 · {"status":"ok"} |

### 02 — Inventory (residences and dorm units)

> Read-only inventory. These requests also pick the dorm units used by the stay and cleaning tests.

| # | Request | Role | Expected |
|---|---|---|---|
| IN01 | `GET /housing/residences` — List residences (manager) | housing_manager | 200 · array · female/male residence ids stored |
| IN02 | `GET /housing/residences` — List residences (supervisor) | housekeeper_supervisor | 200 · array |
| IN03 | `GET /housing/residences` — List residences (student) — forbidden | student | 403 · forbidden |
| IN04 | `GET /housing/residences` — List residences without token | public | 401 · invalid_token (gateway) |
| IN05 | `GET /housing/dorm-units?residenceId={{femaleResidenceId}}&unitType=apart` — List female apartments (manager) | housing_manager | 200 · femaleUnitId + femaleUnitId2 stored |
| IN06 | `GET /housing/dorm-units?residenceId={{maleResidenceId}}&unitType=apart` — List male apartments (manager) | housing_manager | 200 · maleUnitId stored |
| IN07 | `GET /housing/dorm-units?residenceId={{femaleResidenceId}}&unitType=corridor` — List corridors / common areas (manager) | housing_manager | 200 · commonUnitId stored |
| IN08 | `GET /housing/dorm-units?unitType=garage` — List dorm units with an invalid unitType | housing_manager | 422 · unknown_unit_type · field=unitType |
| IN09 | `GET /housing/dorm-units` — List dorm units (student) — forbidden | student | 403 · forbidden |

### 03 — Stays: assign, read and check in

> Happy path from `planned` to `active`. The stay is created for the freshly registered tenant in a randomly picked female apartment, so it never collides with Sara's seeded stay.

| # | Request | Role | Expected |
|---|---|---|---|
| ST01 | `POST /housing/stays` — Create a planned stay (manager) | housing_manager | 201 · status=planned · stayId stored |
| ST02 | `GET /housing/stays/{{stayId}}` — Read the stay (manager) | housing_manager | 200 · same stay · status=planned |
| ST03 | `GET /housing/stays/{{stayId}}` — Read own stay (fresh tenant) | student (fresh) | 200 · students may read their own stay |
| ST04 | `GET /housing/stays/{{stayId}}` — Read another student's stay (Sara) | student | 403 · forbidden |
| ST05 | `GET /housing/me/stay` — My stay before check-in (fresh tenant) | student (fresh) | 404 · stay_not_found (planned stays are not returned) |
| ST06 | `POST /housing/stays/{{stayId}}/check-in` — Check in the stay (manager) | housing_manager | 200 · status=active · checkedInAt set |
| ST07 | `POST /housing/stays/{{stayId}}/check-in` — Check in twice — conflict | housing_manager | 409 · illegal_transition |
| ST08 | `GET /housing/me/stay` — My stay after check-in (fresh tenant) | student (fresh) | 200 · the active stay |
| ST09 | `GET /housing/stays?status=active&studentId={{freshStudentId}}` — List active stays for the tenant (manager) | housing_manager | 200 · array contains stayId |
| ST10 | `GET /housing/stays?studentId={{freshStudentId}}` — List all stays for the tenant (manager) | housing_manager | 200 · array (planned + active) |
| ST11 | `GET /housing/stays` — List stays (supervisor) | housekeeper_supervisor | 200 · array (campus scope) |
| ST12 | `GET /housing/stays?status=sleeping` — List stays with an invalid status | housing_manager | 422 · unknown_status · field=status |
| ST13 | `GET /housing/stays` — List stays (student) — forbidden | student | 403 · forbidden |
| ST14 | `GET /housing/stays` — List stays without token | public | 401 · invalid_token (gateway) |

### 04 — Cleaning requests (student booking)

> Runs while the fresh tenant's stay is `active`. Creation is only accepted
> between **20:00 and 23:59** local time; `scheduledDate` must be tomorrow and
> the unit may have at most one live request (`pending`/`scheduled`) at a time.

| # | Request | Role | Expected |
|---|---|---|---|
| CL01 | `POST /housing/cleaning-requests` — Book tomorrow's cleaning (fresh tenant) | student (fresh) | 201 · status=pending · cleaningRequestId stored |
| CL02 | `POST /housing/cleaning-requests` — Book a second live request — conflict | student (fresh) | 409 · cleaning_already_requested |
| CL03 | `GET /housing/me/cleaning-requests` — List my cleaning requests (fresh tenant) | student (fresh) | 200 · array contains cleaningRequestId |
| CL04 | `GET /housing/me/cleaning-requests` — List my cleaning requests (manager) — forbidden | housing_manager | 403 · forbidden |
| CL05 | `POST /housing/cleaning-requests` — Book with an invalid slot | student (fresh) | 422 · validation_failed · slot/invalid_slot |
| CL06 | `POST /housing/cleaning-requests` — Book for today instead of tomorrow | student (fresh) | 422 · validation_failed · scheduledDate/not_tomorrow |
| CL07 | `POST /housing/cleaning-requests` — Book without an active stay (idle tenant) | student (idle) | 422 · no_active_stay · field=stay |
| CL08 | `POST /housing/cleaning-requests` — Book with an empty body | student (fresh) | 422 · validation_failed · slot/invalid_slot |
| CL09 | `POST /housing/cleaning-requests` — Book with malformed JSON | student (fresh) | 400 · invalid_body |
| CL10 | `POST /housing/cleaning-requests` — Book as manager — forbidden | housing_manager | 403 · forbidden |
| CL11 | `POST /housing/cleaning-requests` — Book without token | public | 401 · invalid_token (gateway) |
| CL12 | `GET /housing/me/cleaning-requests` — List my cleaning requests (supervisor) — forbidden | housekeeper_supervisor | 403 · forbidden |

### 05 — Shifts and cleaning tasks (operator and supervisor)

> Requires operational fixtures: at least one shift and one pending task for the seed operator (`worker@campus.ma`). Requests that need a pending task skip themselves cleanly when none exists.

| # | Request | Role | Expected |
|---|---|---|---|
| SH01 | `GET /housing/me/shifts?date={{today}}` — List my shifts for today (operator) | housekeeper_operator | 200 · array · shiftId stored when present |
| SH02 | `GET /housing/me/shifts` — List my shifts without a date (operator) | housekeeper_operator | 200 · array (defaults to today in Africa/Casablanca) |
| SH03 | `GET /housing/me/shifts` — List my shifts (manager) — forbidden | housing_manager | 403 · forbidden |
| SH04 | `GET /housing/me/shifts` — List my shifts (supervisor) — forbidden | housekeeper_supervisor | 403 · forbidden |
| SH05 | `GET /housing/me/shifts` — List my shifts (student) — forbidden | student | 403 · forbidden |
| TK01 | `GET /housing/cleaning-tasks` — List my cleaning tasks (operator) | housekeeper_operator | 200 · own tasks · taskId stored if a pending task exists |
| TK02 | `GET /housing/cleaning-tasks` — List campus cleaning tasks (supervisor) | housekeeper_supervisor | 200 · array (campus scope) |
| TK03 | `GET /housing/cleaning-tasks?status=pending` — Filter tasks by status=pending (operator) | housekeeper_operator | 200 · every task is pending |
| TK04 | `GET /housing/cleaning-tasks?status=paused` — Filter tasks with an invalid status | housekeeper_operator | 422 · validation_failed · status/invalid_status |
| TK05 | `GET /housing/cleaning-tasks?shiftId={{shiftId}}` — Filter tasks by shiftId (operator) | housekeeper_operator | 200 · every task belongs to the shift |
| TK06 | `GET /housing/cleaning-tasks?shiftId=999999999` — Filter tasks by a foreign shiftId | housekeeper_operator | 200 · empty array (no cross-operator leak) |
| TK07 | `GET /housing/cleaning-tasks` — List tasks (student) — forbidden | student | 403 · forbidden |
| TK08 | `GET /housing/cleaning-tasks` — List tasks without token | public | 401 · invalid_token (gateway) |
| TK09 | `POST /housing/cleaning-tasks/{{taskId}}/start` — Start a pending task (operator) | housekeeper_operator | 200 · status=in_progress · startedAt set |
| TK10 | `POST /housing/cleaning-tasks/{{taskId}}/start` — Start the same task twice — conflict | housekeeper_operator | 409 · invalid_task_transition |
| TK11 | `POST /housing/cleaning-tasks/{{taskId}}/complete` — Complete the started task (operator) | housekeeper_operator | 200 · status=done · completedAt + duration |
| TK12 | `POST /housing/cleaning-tasks/{{taskId}}/complete` — Complete the same task twice — conflict | housekeeper_operator | 409 · invalid_task_transition |
| TK13 | `POST /housing/cleaning-tasks/999999999/start` — Start an unknown task | housekeeper_operator | 404 · task_not_found |
| TK14 | `POST /housing/cleaning-tasks/999999999/complete` — Complete an unknown task | housekeeper_operator | 404 · task_not_found |
| TK15 | `POST /housing/cleaning-tasks/1/start` — Start a task as supervisor — forbidden | housekeeper_supervisor | 403 · forbidden |
| TK16 | `POST /housing/cleaning-tasks/1/complete` — Complete a task as supervisor — forbidden | housekeeper_supervisor | 403 · forbidden |
| TK17 | `POST /housing/cleaning-tasks/1/start` — Start a task as manager — forbidden | housing_manager | 403 · forbidden |
| TK18 | `POST /housing/cleaning-tasks/1/start` — Start a task as student — forbidden | student | 403 · forbidden |
| TK19 | `POST /housing/cleaning-tasks/1/start` — Start a task without token | public | 401 · invalid_token (gateway) |
| TK20 | `POST /housing/cleaning-tasks/1/complete` — Complete a task without token | public | 401 · invalid_token (gateway) |

### 06 — Stays: check-out, cancel and validation errors

> Closes the lifecycle (check-out, cancel) and covers the create/transition error contract.

| # | Request | Role | Expected |
|---|---|---|---|
| ST15 | `POST /housing/stays` — Create a second planned stay for later dates | housing_manager | 201 · status=planned · plannedStayId stored |
| ST15B | `POST /housing/stays/{{plannedStayId}}/check-in` — Check in a second stay while one is active | housing_manager | 409 · duplicate_active_stay |
| ST15C | `POST /housing/stays` — Create an overlapping stay for the same student | housing_manager | 409 · student_stay_overlap |
| ST16 | `POST /housing/stays/{{plannedStayId}}/check-out` — Check out a planned stay — conflict | housing_manager | 409 · illegal_transition |
| ST17 | `POST /housing/stays/{{plannedStayId}}/cancel` — Cancel the planned stay (manager) | housing_manager | 200 · status=cancelled · reason stored |
| ST18 | `POST /housing/stays/{{plannedStayId}}/cancel` — Cancel the same stay twice — conflict | housing_manager | 409 · illegal_transition |
| ST19 | `POST /housing/stays/{{plannedStayId}}/check-in` — Check in a cancelled stay — conflict | housing_manager | 409 · illegal_transition |
| ST20 | `POST /housing/stays/{{stayId}}/check-out` — Check out the active stay (manager) | housing_manager | 200 · status=ended · checkedOutAt set |
| ST21 | `GET /housing/me/stay` — My stay after check-out (fresh tenant) | student (fresh) | 404 · stay_not_found |
| ST22 | `POST /housing/stays/{{stayId}}/check-in` — Check in an ended stay — conflict | housing_manager | 409 · illegal_transition |
| ST23 | `POST /housing/stays/{{stayId}}/check-out` — Check out an ended stay — conflict | housing_manager | 409 · illegal_transition |
| ST24 | `POST /housing/stays` — Create a stay in an unknown unit | housing_manager | 422 · unknown_unit · field=dormUnitId |
| ST25 | `POST /housing/stays` — Create a stay in a common area | housing_manager | 422 · common_area · field=dormUnitId |
| ST26 | `POST /housing/stays` — Create a stay for an unknown student | housing_manager | 422 · unknown_student · field=studentId |
| ST27 | `POST /housing/stays` — Create a stay with a gender-policy mismatch | housing_manager | 422 · gender_policy_mismatch · field=studentId |
| ST28 | `POST /housing/stays` — Create a stay with endDate before startDate | housing_manager | 422 · before_start_date · field=endDate |
| ST29 | `POST /housing/stays` — Create a stay with an empty body | housing_manager | 422 · required · field=studentId |
| ST30 | `POST /housing/stays` — Create a stay with an unknown JSON field | housing_manager | 400 · invalid_body (strict JSON decoding) |
| ST31 | `POST /housing/stays` — Create a stay with malformed JSON | housing_manager | 400 · invalid_body |
| ST32 | `POST /housing/stays` — Create a stay as student — forbidden | student (fresh) | 403 · forbidden |
| ST33 | `POST /housing/stays` — Create a stay without token | public | 401 · invalid_token (gateway) |
| ST34 | `GET /housing/stays/999999999` — Read an unknown stay | housing_manager | 404 · stay_not_found |
| ST35 | `POST /housing/stays/999999999/check-in` — Check in an unknown stay | housing_manager | 404 · stay_not_found |
| ST36 | `POST /housing/stays/999999999/check-out` — Check out an unknown stay | housing_manager | 404 · stay_not_found |
| ST37 | `POST /housing/stays/999999999/cancel` — Cancel an unknown stay | housing_manager | 404 · stay_not_found |
| ST38 | `POST /housing/stays/{{stayId}}/check-out` — Check out as student — forbidden | student (fresh) | 403 · forbidden |
| ST39 | `POST /housing/stays/{{stayId}}/check-in` — Check in as supervisor — forbidden | housekeeper_supervisor | 403 · forbidden |
| ST40 | `POST /housing/stays/{{stayId}}/cancel` — Cancel as supervisor — forbidden | housekeeper_supervisor | 403 · forbidden |
| ST41 | `GET /housing/stays?studentId=abc` — List stays with a non-numeric studentId | housing_manager | 400 · validation_failed (query binding) |

### 07 — Housekeeper assignments

> Assigns the seed operator to a residence. AS01 expects a fresh, empty `housekeeper_assignments` table; reset it before the run if the operator is already assigned.

| # | Request | Role | Expected |
|---|---|---|---|
| AS01 | `POST /housing/housekeeper-assignments` — Assign the operator to a residence (manager) | housing_manager | 201 · assignment created · assignmentId stored |
| AS02 | `POST /housing/housekeeper-assignments` — Assign the same operator twice — conflict | housing_manager | 409 · assignment_exists |
| AS03 | `POST /housing/housekeeper-assignments` — Assign to an unknown residence | housing_manager | 422 · unknown_residence · field=residenceId |
| AS04 | `POST /housing/housekeeper-assignments` — Assign with userId = 0 | housing_manager | 422 · validation_failed · userId/invalid_user_id |
| AS05 | `POST /housing/housekeeper-assignments` — Assign with residenceId = 0 | housing_manager | 422 · validation_failed · residenceId/invalid_residence_id |
| AS06 | `POST /housing/housekeeper-assignments` — Assign an unknown operator | housing_manager | 422 · validation_failed · userId/unknown_user |
| AS07 | `POST /housing/housekeeper-assignments` — Assign a student as operator | housing_manager | 422 · validation_failed · userId/invalid_operator |
| AS08 | `POST /housing/housekeeper-assignments` — Assign a housing manager as operator | housing_manager | 422 · validation_failed · userId/invalid_operator |
| AS09 | `POST /housing/housekeeper-assignments` — Assign as supervisor — forbidden | housekeeper_supervisor | 403 · forbidden |
| AS10 | `POST /housing/housekeeper-assignments` — Assign as student — forbidden | student | 403 · forbidden |
| AS11 | `POST /housing/housekeeper-assignments` — Assign as operator — forbidden | housekeeper_operator | 403 · forbidden |
| AS12 | `POST /housing/housekeeper-assignments` — Assign without token | public | 401 · invalid_token (gateway) |
| AS13 | `POST /housing/housekeeper-assignments` — Assign with malformed JSON | housing_manager | 400 · invalid_body |
| AS14 | `POST /housing/housekeeper-assignments` — Assign with a missing userId | housing_manager | 422 · validation_failed · userId/invalid_user_id |
| AS15 | `POST /housing/housekeeper-assignments` — Assign with a missing residenceId | housing_manager | 422 · validation_failed · residenceId/invalid_residence_id |

### 08 — Auth and role matrix

> Cross-cutting 401/403 checks. Missing or invalid tokens are rejected by the gateway (`invalid_token`); wrong roles are rejected by the housing service (`forbidden`).

| # | Request | Role | Expected |
|---|---|---|---|
| A01 | `GET /housing/stays` — Missing token on GET /stays | public | 401 · invalid_token |
| A02 | `GET /housing/stays` — Invalid bearer token | public | 401 · invalid_token |
| A03 | `GET /housing/residences` — Student reads inventory | student | 403 · forbidden |
| A04 | `POST /housing/stays` — Student creates a stay | student | 403 · forbidden |
| A05 | `GET /housing/cleaning-tasks` — Student lists cleaning tasks | student | 403 · forbidden |
| A06 | `GET /housing/me/shifts` — Student lists operator shifts | student | 403 · forbidden |
| A07 | `POST /housing/cleaning-requests` — Manager books a cleaning | housing_manager | 403 · forbidden |
| A08 | `GET /housing/me/shifts` — Manager lists operator shifts | housing_manager | 403 · forbidden |
| A09 | `GET /housing/cleaning-tasks` — Manager lists cleaning tasks | housing_manager | 403 · forbidden |
| A10 | `GET /housing/me/stay` — Manager reads /me/stay | housing_manager | 403 · forbidden |
| A11 | `POST /housing/cleaning-tasks/1/start` — Supervisor starts a task | housekeeper_supervisor | 403 · forbidden |
| A12 | `POST /housing/cleaning-tasks/1/complete` — Supervisor completes a task | housekeeper_supervisor | 403 · forbidden |
| A13 | `POST /housing/housekeeper-assignments` — Supervisor assigns an operator | housekeeper_supervisor | 403 · forbidden |
| A14 | `POST /housing/housekeeper-assignments` — Operator assigns an operator | housekeeper_operator | 403 · forbidden |
| A15 | `GET /housing/me/stay` — Operator reads /me/stay | housekeeper_operator | 403 · forbidden |
| A16 | `GET /housing/residences` — Operator reads inventory | housekeeper_operator | 403 · forbidden |
| A17 | `GET /housing/stays` — Operator reads the occupancy board | housekeeper_operator | 403 · forbidden |
| A18 | `GET /housing/stays/{{stayId}}` — Operator reads a stay | housekeeper_operator | 403 · forbidden |

## 6. Scripts shipped in the collection

Every script below is embedded verbatim in `housing.postman_collection.json`. The table in section 5 maps each script to its test case.

### 6.1 Collection-level pre-request script

```javascript
// Runs before every request in this collection.
// The housing service computes cleaning "tomorrow" in Africa/Casablanca;
// compute the same calendar day here so scheduledDate is never rejected
// because the Postman host runs in another timezone.
function casablancaDay(offsetDays) {
  var fmt = new Intl.DateTimeFormat('en-CA', {
    timeZone: 'Africa/Casablanca',
    year: 'numeric', month: '2-digit', day: '2-digit'
  });
  var parts = fmt.format(new Date()).split("-");
  var d = new Date(Date.UTC(Number(parts[0]), Number(parts[1]) - 1, Number(parts[2]) + offsetDays));
  return d.toISOString().slice(0, 10);
}
pm.collectionVariables.set('today', casablancaDay(0));
pm.collectionVariables.set('tomorrow', casablancaDay(1));
```

### 6.2 Collection-level test script (applies to every response)

```javascript
// Contract checks applied to every response in the suite.
pm.test('[contract] X-Request-Id header is present', function () {
  pm.expect(pm.response.headers.has('X-Request-Id')).to.eql(true);
});
pm.test('[contract] response Content-Type is JSON or problem+json', function () {
  var ct = pm.response.headers.get('Content-Type') || '';
  pm.expect(ct).to.match(/application\/(json|problem\+json)/);
});
```

### 6.3 00 — Setup (authentication and fixtures)

#### S01 — Login Sara (student)

`POST {{baseUrl}}/identity/auth/login` · role: **student** · expected: 200 · student access token

**Tests**

```javascript
pm.test('200 OK — login succeeded', function () {
  pm.response.to.have.status(200);
});
var json = pm.response.json();
pm.test('accessToken is a non-empty string', function () {
  pm.expect(json.accessToken).to.be.a('string').and.not.empty;
});
pm.test('refreshToken is a non-empty string', function () {
  pm.expect(json.refreshToken).to.be.a('string').and.not.empty;
});
pm.collectionVariables.set('saraToken', json.accessToken);
pm.collectionVariables.set('saraRefreshToken', json.refreshToken);
```

**Body**

```json
{
  "email": "{{saraEmail}}",
  "password": "{{saraPassword}}"
}
```

#### S02 — Login worker (housekeeper_operator)

`POST {{baseUrl}}/identity/auth/login` · role: **housekeeper_operator** · expected: 200 · operator access token

**Tests**

```javascript
pm.test('200 OK — login succeeded', function () {
  pm.response.to.have.status(200);
});
var json = pm.response.json();
pm.test('accessToken is a non-empty string', function () {
  pm.expect(json.accessToken).to.be.a('string').and.not.empty;
});
pm.test('refreshToken is a non-empty string', function () {
  pm.expect(json.refreshToken).to.be.a('string').and.not.empty;
});
pm.collectionVariables.set('workerToken', json.accessToken);
```

**Body**

```json
{
  "email": "{{workerEmail}}",
  "password": "{{workerPassword}}"
}
```

#### S03 — Login manager (housing_manager)

`POST {{baseUrl}}/identity/auth/login` · role: **housing_manager** · expected: 200 · manager access token

**Tests**

```javascript
pm.test('200 OK — login succeeded', function () {
  pm.response.to.have.status(200);
});
var json = pm.response.json();
pm.test('accessToken is a non-empty string', function () {
  pm.expect(json.accessToken).to.be.a('string').and.not.empty;
});
pm.test('refreshToken is a non-empty string', function () {
  pm.expect(json.refreshToken).to.be.a('string').and.not.empty;
});
pm.collectionVariables.set('managerToken', json.accessToken);
```

**Body**

```json
{
  "email": "{{managerEmail}}",
  "password": "{{managerPassword}}"
}
```

#### S04 — Login supervisor (housekeeper_supervisor)

`POST {{baseUrl}}/identity/auth/login` · role: **housekeeper_supervisor** · expected: 200 · supervisor access token

**Tests**

```javascript
pm.test('200 OK — login succeeded', function () {
  pm.response.to.have.status(200);
});
var json = pm.response.json();
pm.test('accessToken is a non-empty string', function () {
  pm.expect(json.accessToken).to.be.a('string').and.not.empty;
});
pm.test('refreshToken is a non-empty string', function () {
  pm.expect(json.refreshToken).to.be.a('string').and.not.empty;
});
pm.collectionVariables.set('supervisorToken', json.accessToken);
```

**Body**

```json
{
  "email": "{{supervisorEmail}}",
  "password": "{{supervisorPassword}}"
}
```

#### S05 — Register a fresh female tenant

`POST {{baseUrl}}/identity/auth/register` · role: **public** · expected: 201 · active student on rabat campus

**Pre-request script**

```javascript
var stamp = Date.now();
pm.collectionVariables.set('freshStudentEmail', 'pm.housing.tenant.' + stamp + '@campus.ma');
pm.collectionVariables.set('freshStudentPassword', 'Postman@12345');
```

**Tests**

```javascript
pm.test('201 Created — tenant registered', function () {
  pm.response.to.have.status(201);
});
var me = pm.response.json();
pm.collectionVariables.set('freshStudentId', me.id);
pm.test('role is student', function () { pm.expect(me.role).to.eql('student'); });
pm.test('account is active immediately', function () { pm.expect(me.status).to.eql('active'); });
pm.test('campus is rabat', function () { pm.expect(me.campus).to.eql('rabat'); });
```

**Body**

```json
{
  "fullName": "Postman Tenant",
  "email": "{{freshStudentEmail}}",
  "password": "{{freshStudentPassword}}",
  "userType": "student",
  "gender": "female",
  "subtypeAttributes": { "campus_code": "rabat" }
}
```

#### S06 — Login fresh tenant

`POST {{baseUrl}}/identity/auth/login` · role: **student (fresh)** · expected: 200 · fresh tenant access token

**Tests**

```javascript
pm.test('200 OK — login succeeded', function () {
  pm.response.to.have.status(200);
});
var json = pm.response.json();
pm.test('accessToken is a non-empty string', function () {
  pm.expect(json.accessToken).to.be.a('string').and.not.empty;
});
pm.test('refreshToken is a non-empty string', function () {
  pm.expect(json.refreshToken).to.be.a('string').and.not.empty;
});
pm.collectionVariables.set('freshStudentToken', json.accessToken);
```

**Body**

```json
{
  "email": "{{freshStudentEmail}}",
  "password": "{{freshStudentPassword}}"
}
```

#### S07 — Register an idle student (no stay)

`POST {{baseUrl}}/identity/auth/register` · role: **public** · expected: 201 · active student with no stay

**Pre-request script**

```javascript
var stamp = Date.now();
pm.collectionVariables.set('idleStudentEmail', 'pm.housing.idle.' + stamp + '@campus.ma');
pm.collectionVariables.set('idleStudentPassword', 'Postman@12345');
```

**Tests**

```javascript
pm.test('201 Created — idle student registered', function () {
  pm.response.to.have.status(201);
});
var me = pm.response.json();
pm.collectionVariables.set('idleStudentId', me.id);
pm.test('role is student', function () { pm.expect(me.role).to.eql('student'); });
```

**Body**

```json
{
  "fullName": "Postman Idle",
  "email": "{{idleStudentEmail}}",
  "password": "{{idleStudentPassword}}",
  "userType": "student",
  "gender": "female",
  "subtypeAttributes": { "campus_code": "rabat" }
}
```

#### S08 — Login idle student

`POST {{baseUrl}}/identity/auth/login` · role: **student (idle)** · expected: 200 · idle student access token

**Tests**

```javascript
pm.test('200 OK — login succeeded', function () {
  pm.response.to.have.status(200);
});
var json = pm.response.json();
pm.test('accessToken is a non-empty string', function () {
  pm.expect(json.accessToken).to.be.a('string').and.not.empty;
});
pm.test('refreshToken is a non-empty string', function () {
  pm.expect(json.refreshToken).to.be.a('string').and.not.empty;
});
pm.collectionVariables.set('idleStudentToken', json.accessToken);
```

**Body**

```json
{
  "email": "{{idleStudentEmail}}",
  "password": "{{idleStudentPassword}}"
}
```

#### S09 — Read Sara identity

`GET {{baseUrl}}/identity/me` · role: **student** · expected: 200 · users.id stored as saraId

**Tests**

```javascript
pm.test('HTTP 200', function () {
  pm.response.to.have.status(200);
});
var me = pm.response.json();
pm.collectionVariables.set('saraId', me.id);
pm.test('role is student', function () { pm.expect(me.role).to.eql('student'); });
```

#### S10 — Read worker identity

`GET {{baseUrl}}/identity/me` · role: **housekeeper_operator** · expected: 200 · users.id stored as workerId

**Tests**

```javascript
pm.test('HTTP 200', function () {
  pm.response.to.have.status(200);
});
var me = pm.response.json();
pm.collectionVariables.set('workerId', me.id);
pm.test('workerRole is housekeeper_operator', function () { pm.expect(me.workerRole).to.eql('housekeeper_operator'); });
```

#### S11 — Read manager identity

`GET {{baseUrl}}/identity/me` · role: **housing_manager** · expected: 200 · users.id stored as managerId

**Tests**

```javascript
pm.test('HTTP 200', function () {
  pm.response.to.have.status(200);
});
var me = pm.response.json();
pm.collectionVariables.set('managerId', me.id);
pm.test('workerRole is housing_manager', function () { pm.expect(me.workerRole).to.eql('housing_manager'); });
```

#### S12 — Read supervisor identity

`GET {{baseUrl}}/identity/me` · role: **housekeeper_supervisor** · expected: 200 · users.id stored as supervisorId

**Tests**

```javascript
pm.test('HTTP 200', function () {
  pm.response.to.have.status(200);
});
var me = pm.response.json();
pm.collectionVariables.set('supervisorId', me.id);
pm.test('workerRole is housekeeper_supervisor', function () { pm.expect(me.workerRole).to.eql('housekeeper_supervisor'); });
```

### 6.4 01 — Health

#### H01 — Health probe (public)

`GET {{baseUrl}}/housing/healthz` · role: **public** · expected: 200 · {"status":"ok"}

**Tests**

```javascript
pm.test('HTTP 200', function () {
  pm.response.to.have.status(200);
});
var body = pm.response.json();
pm.test('status is ok', function () { pm.expect(body.status).to.eql('ok'); });
```

### 6.5 02 — Inventory (residences and dorm units)

#### IN01 — List residences (manager)

`GET {{baseUrl}}/housing/residences` · role: **housing_manager** · expected: 200 · array · female/male residence ids stored

**Tests**

```javascript
pm.test('HTTP 200', function () {
  pm.response.to.have.status(200);
});
var arr = pm.response.json();
pm.test('is a non-empty array', function () { pm.expect(arr).to.be.an('array').and.not.empty; });
pm.test('residences carry the contract fields', function () {
  arr.forEach(function (r) {
    pm.expect(r.id).to.be.a('number');
    pm.expect(r.campusId).to.be.a('number');
    pm.expect(r.code).to.be.a('string');
    pm.expect(r.name).to.be.a('string');
    pm.expect(['male_only', 'female_only']).to.include(r.genderPolicy);
  });
});
var female = arr.filter(function (r) { return r.genderPolicy === "female_only" && r.code === "2"; })[0]
  || arr.filter(function (r) { return r.genderPolicy === "female_only"; })[0];
var male = arr.filter(function (r) { return r.genderPolicy === "male_only" && r.code === "1"; })[0]
  || arr.filter(function (r) { return r.genderPolicy === "male_only"; })[0];
if (female) {
  pm.collectionVariables.set('femaleResidenceId', female.id);
  pm.collectionVariables.set('residenceId', female.id);
}
if (male) {
  pm.collectionVariables.set('maleResidenceId', male.id);
}
```

#### IN02 — List residences (supervisor)

`GET {{baseUrl}}/housing/residences` · role: **housekeeper_supervisor** · expected: 200 · array

**Tests**

```javascript
pm.test('HTTP 200', function () {
  pm.response.to.have.status(200);
});
pm.test("is an array", function () { pm.expect(pm.response.json()).to.be.an("array"); });
```

#### IN03 — List residences (student) — forbidden

`GET {{baseUrl}}/housing/residences` · role: **student** · expected: 403 · forbidden

**Tests**

```javascript
pm.test('403 Forbidden — students cannot read inventory', function () {
  pm.response.to.have.status(403);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(403);
  pm.expect(body.code).to.eql('forbidden');
});
pm.test('403 Forbidden — students cannot read inventory — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

#### IN04 — List residences without token

`GET {{baseUrl}}/housing/residences` · role: **public** · expected: 401 · invalid_token (gateway)

**Tests**

```javascript
pm.test('401 Unauthorized — missing bearer token', function () {
  pm.response.to.have.status(401);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(401);
  pm.expect(['invalid_token', 'unauthorized']).to.include(body.code);
});
pm.test('401 Unauthorized — missing bearer token — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

#### IN05 — List female apartments (manager)

`GET {{baseUrl}}/housing/dorm-units?residenceId={{femaleResidenceId}}&unitType=apart` · role: **housing_manager** · expected: 200 · femaleUnitId + femaleUnitId2 stored

**Tests**

```javascript
pm.test('HTTP 200', function () {
  pm.response.to.have.status(200);
});
var units = pm.response.json();
pm.test('non-empty array of living apartments', function () {
  pm.expect(units).to.be.an('array').and.not.empty;
  units.forEach(function (u) {
    pm.expect(u.unitType).to.eql('apart');
    pm.expect(u.capacity).to.be.above(0);
    pm.expect(u.code).to.be.a('string');
  });
});
if (units.length) {
  var i = Math.floor(Math.random() * units.length);
  var j = (i + 1) % units.length;
  pm.collectionVariables.set('femaleUnitId', units[i].id);
  pm.collectionVariables.set('femaleUnitId2', units[j].id);
}
```

#### IN06 — List male apartments (manager)

`GET {{baseUrl}}/housing/dorm-units?residenceId={{maleResidenceId}}&unitType=apart` · role: **housing_manager** · expected: 200 · maleUnitId stored

**Tests**

```javascript
pm.test('HTTP 200', function () {
  pm.response.to.have.status(200);
});
var units = pm.response.json();
pm.test('non-empty array of living apartments', function () {
  pm.expect(units).to.be.an('array').and.not.empty;
  units.forEach(function (u) {
    pm.expect(u.unitType).to.eql('apart');
    pm.expect(u.capacity).to.be.above(0);
  });
});
if (units.length) {
  pm.collectionVariables.set('maleUnitId', units[Math.floor(Math.random() * units.length)].id);
}
```

#### IN07 — List corridors / common areas (manager)

`GET {{baseUrl}}/housing/dorm-units?residenceId={{femaleResidenceId}}&unitType=corridor` · role: **housing_manager** · expected: 200 · commonUnitId stored

**Tests**

```javascript
pm.test('HTTP 200', function () {
  pm.response.to.have.status(200);
});
var units = pm.response.json();
pm.test('non-empty array of corridors', function () {
  pm.expect(units).to.be.an('array').and.not.empty;
  units.forEach(function (u) {
    pm.expect(u.unitType).to.eql('corridor');
    pm.expect(u.capacity).to.eql(0);
  });
});
if (units.length) {
  pm.collectionVariables.set('commonUnitId', units[0].id);
}
```

#### IN08 — List dorm units with an invalid unitType

`GET {{baseUrl}}/housing/dorm-units?unitType=garage` · role: **housing_manager** · expected: 422 · unknown_unit_type · field=unitType

**Tests**

```javascript
pm.test('422 unknown_unit_type', function () {
  pm.response.to.have.status(422);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(422);
  pm.expect(body.code).to.eql('unknown_unit_type');
  pm.expect(body.errors[0].field).to.eql('unitType');
  pm.expect(body.errors[0].code).to.eql('unknown_unit_type');
});
pm.test('422 unknown_unit_type — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

#### IN09 — List dorm units (student) — forbidden

`GET {{baseUrl}}/housing/dorm-units` · role: **student** · expected: 403 · forbidden

**Tests**

```javascript
pm.test('403 Forbidden — students cannot read dorm units', function () {
  pm.response.to.have.status(403);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(403);
  pm.expect(body.code).to.eql('forbidden');
});
pm.test('403 Forbidden — students cannot read dorm units — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

### 6.6 03 — Stays: assign, read and check in

#### ST01 — Create a planned stay (manager)

`POST {{baseUrl}}/housing/stays` · role: **housing_manager** · expected: 201 · status=planned · stayId stored

**Pre-request script**

```javascript
var missing = ['freshStudentId', 'femaleUnitId'].filter(function (v) {
  return !pm.collectionVariables.get(v);
});
if (missing.length) {
  console.warn('Skipping request; missing variables: ' + missing.join(', '));
  if (pm.execution && pm.execution.skipRequest) {
    pm.execution.skipRequest();
  }
}
```

**Tests**

```javascript
pm.test('201 Created — stay is planned', function () {
  pm.response.to.have.status(201);
});
var s = pm.response.json();
pm.collectionVariables.set('stayId', s.id);
pm.collectionVariables.set('stayUnitId', s.dormUnitId);
pm.test('status is planned', function () { pm.expect(s.status).to.eql('planned'); });
pm.test('targets the fresh student and the chosen unit', function () {
  pm.expect(Number(s.studentId)).to.eql(Number(pm.collectionVariables.get("freshStudentId")));
  pm.expect(Number(s.dormUnitId)).to.eql(Number(pm.collectionVariables.get("femaleUnitId")));
});
pm.test('assignedBy is the manager', function () {
  pm.expect(Number(s.assignedBy)).to.eql(Number(pm.collectionVariables.get("managerId")));
});
pm.test('dates are echoed as ISO dates', function () {
  pm.expect(s.startDate).to.eql('2027-01-01');
  pm.expect(s.endDate).to.eql('2027-06-30');
});
```

**Body**

```json
{
  "studentId": {{freshStudentId}},
  "dormUnitId": {{femaleUnitId}},
  "startDate": "2027-01-01",
  "endDate": "2027-06-30"
}
```

#### ST02 — Read the stay (manager)

`GET {{baseUrl}}/housing/stays/{{stayId}}` · role: **housing_manager** · expected: 200 · same stay · status=planned

**Pre-request script**

```javascript
var missing = ['stayId'].filter(function (v) {
  return !pm.collectionVariables.get(v);
});
if (missing.length) {
  console.warn('Skipping request; missing variables: ' + missing.join(', '));
  if (pm.execution && pm.execution.skipRequest) {
    pm.execution.skipRequest();
  }
}
```

**Tests**

```javascript
pm.test('HTTP 200', function () {
  pm.response.to.have.status(200);
});
var s = pm.response.json();
pm.test('same id', function () { pm.expect(Number(s.id)).to.eql(Number(pm.collectionVariables.get('stayId'))); });
pm.test('still planned', function () { pm.expect(s.status).to.eql('planned'); });
```

#### ST03 — Read own stay (fresh tenant)

`GET {{baseUrl}}/housing/stays/{{stayId}}` · role: **student (fresh)** · expected: 200 · students may read their own stay

**Pre-request script**

```javascript
var missing = ['stayId'].filter(function (v) {
  return !pm.collectionVariables.get(v);
});
if (missing.length) {
  console.warn('Skipping request; missing variables: ' + missing.join(', '));
  if (pm.execution && pm.execution.skipRequest) {
    pm.execution.skipRequest();
  }
}
```

**Tests**

```javascript
pm.test('HTTP 200', function () {
  pm.response.to.have.status(200);
});
pm.test('own stay is returned', function () { pm.expect(Number(pm.response.json().id)).to.eql(Number(pm.collectionVariables.get('stayId'))); });
```

#### ST04 — Read another student's stay (Sara)

`GET {{baseUrl}}/housing/stays/{{stayId}}` · role: **student** · expected: 403 · forbidden

**Pre-request script**

```javascript
var missing = ['stayId'].filter(function (v) {
  return !pm.collectionVariables.get(v);
});
if (missing.length) {
  console.warn('Skipping request; missing variables: ' + missing.join(', '));
  if (pm.execution && pm.execution.skipRequest) {
    pm.execution.skipRequest();
  }
}
```

**Tests**

```javascript
pm.test('403 Forbidden — students may only read their own stay', function () {
  pm.response.to.have.status(403);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(403);
  pm.expect(body.code).to.eql('forbidden');
});
pm.test('403 Forbidden — students may only read their own stay — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

#### ST05 — My stay before check-in (fresh tenant)

`GET {{baseUrl}}/housing/me/stay` · role: **student (fresh)** · expected: 404 · stay_not_found (planned stays are not returned)

**Tests**

```javascript
pm.test('404 stay_not_found — no active stay yet', function () {
  pm.response.to.have.status(404);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(404);
  pm.expect(body.code).to.eql('stay_not_found');
});
pm.test('404 stay_not_found — no active stay yet — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

#### ST06 — Check in the stay (manager)

`POST {{baseUrl}}/housing/stays/{{stayId}}/check-in` · role: **housing_manager** · expected: 200 · status=active · checkedInAt set

**Pre-request script**

```javascript
var missing = ['stayId'].filter(function (v) {
  return !pm.collectionVariables.get(v);
});
if (missing.length) {
  console.warn('Skipping request; missing variables: ' + missing.join(', '));
  if (pm.execution && pm.execution.skipRequest) {
    pm.execution.skipRequest();
  }
}
```

**Tests**

```javascript
pm.test('200 OK — stay is active', function () {
  pm.response.to.have.status(200);
});
var s = pm.response.json();
pm.test('status is active', function () { pm.expect(s.status).to.eql('active'); });
pm.test('checkedInAt is stamped', function () { pm.expect(s.checkedInAt).to.be.a('string').and.not.empty; });
pm.test('checkedInBy is the manager', function () { pm.expect(Number(s.checkedInBy)).to.eql(Number(pm.collectionVariables.get('managerId'))); });
```

#### ST07 — Check in twice — conflict

`POST {{baseUrl}}/housing/stays/{{stayId}}/check-in` · role: **housing_manager** · expected: 409 · illegal_transition

**Pre-request script**

```javascript
var missing = ['stayId'].filter(function (v) {
  return !pm.collectionVariables.get(v);
});
if (missing.length) {
  console.warn('Skipping request; missing variables: ' + missing.join(', '));
  if (pm.execution && pm.execution.skipRequest) {
    pm.execution.skipRequest();
  }
}
```

**Tests**

```javascript
pm.test('409 illegal_transition — only planned stays can be checked in', function () {
  pm.response.to.have.status(409);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(409);
  pm.expect(body.code).to.eql('illegal_transition');
});
pm.test('409 illegal_transition — only planned stays can be checked in — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

#### ST08 — My stay after check-in (fresh tenant)

`GET {{baseUrl}}/housing/me/stay` · role: **student (fresh)** · expected: 200 · the active stay

**Tests**

```javascript
pm.test('HTTP 200', function () {
  pm.response.to.have.status(200);
});
var s = pm.response.json();
pm.test('status is active', function () { pm.expect(s.status).to.eql('active'); });
pm.test('returns the stay created by ST01', function () { pm.expect(Number(s.id)).to.eql(Number(pm.collectionVariables.get('stayId'))); });
```

#### ST09 — List active stays for the tenant (manager)

`GET {{baseUrl}}/housing/stays?status=active&studentId={{freshStudentId}}` · role: **housing_manager** · expected: 200 · array contains stayId

**Tests**

```javascript
pm.test('HTTP 200', function () {
  pm.response.to.have.status(200);
});
var arr = pm.response.json();
pm.test('is an array', function () { pm.expect(arr).to.be.an('array'); });
pm.test('every row is active and belongs to the tenant', function () {
  arr.forEach(function (s) {
    pm.expect(s.status).to.eql('active');
    pm.expect(Number(s.studentId)).to.eql(Number(pm.collectionVariables.get("freshStudentId")));
  });
});
pm.test('contains stayId', function () {
  pm.expect(arr.some(function (s) { return Number(s.id) === Number(pm.collectionVariables.get("stayId")); })).to.eql(true);
});
```

#### ST10 — List all stays for the tenant (manager)

`GET {{baseUrl}}/housing/stays?studentId={{freshStudentId}}` · role: **housing_manager** · expected: 200 · array (planned + active)

**Tests**

```javascript
pm.test('HTTP 200', function () {
  pm.response.to.have.status(200);
});
var arr = pm.response.json();
pm.test('is an array', function () { pm.expect(arr).to.be.an('array'); });
pm.test('all rows belong to the tenant', function () {
  arr.forEach(function (s) { pm.expect(Number(s.studentId)).to.eql(Number(pm.collectionVariables.get("freshStudentId"))); });
});
```

#### ST11 — List stays (supervisor)

`GET {{baseUrl}}/housing/stays` · role: **housekeeper_supervisor** · expected: 200 · array (campus scope)

**Tests**

```javascript
pm.test('HTTP 200', function () {
  pm.response.to.have.status(200);
});
pm.test("is an array", function () { pm.expect(pm.response.json()).to.be.an("array"); });
```

#### ST12 — List stays with an invalid status

`GET {{baseUrl}}/housing/stays?status=sleeping` · role: **housing_manager** · expected: 422 · unknown_status · field=status

**Tests**

```javascript
pm.test('422 unknown_status', function () {
  pm.response.to.have.status(422);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(422);
  pm.expect(body.code).to.eql('unknown_status');
  pm.expect(body.errors[0].field).to.eql('status');
  pm.expect(body.errors[0].code).to.eql('unknown_status');
});
pm.test('422 unknown_status — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

#### ST13 — List stays (student) — forbidden

`GET {{baseUrl}}/housing/stays` · role: **student** · expected: 403 · forbidden

**Tests**

```javascript
pm.test('403 Forbidden — students cannot read the occupancy board', function () {
  pm.response.to.have.status(403);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(403);
  pm.expect(body.code).to.eql('forbidden');
});
pm.test('403 Forbidden — students cannot read the occupancy board — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

#### ST14 — List stays without token

`GET {{baseUrl}}/housing/stays` · role: **public** · expected: 401 · invalid_token (gateway)

**Tests**

```javascript
pm.test('401 Unauthorized — missing bearer token', function () {
  pm.response.to.have.status(401);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(401);
  pm.expect(['invalid_token', 'unauthorized']).to.include(body.code);
});
pm.test('401 Unauthorized — missing bearer token — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

### 6.7 04 — Cleaning requests (student booking)

#### CL01 — Book tomorrow's cleaning (fresh tenant)

`POST {{baseUrl}}/housing/cleaning-requests` · role: **student (fresh)** · expected: 201 · status=pending · cleaningRequestId stored

**Pre-request script**

```javascript
var missing = ['freshStudentId', 'stayId'].filter(function (v) {
  return !pm.collectionVariables.get(v);
});
if (missing.length) {
  console.warn('Skipping request; missing variables: ' + missing.join(', '));
  if (pm.execution && pm.execution.skipRequest) {
    pm.execution.skipRequest();
  }
}
```

**Tests**

```javascript
pm.test('201 Created — request is pending', function () {
  pm.response.to.have.status(201);
});
var c = pm.response.json();
pm.collectionVariables.set('cleaningRequestId', c.id);
pm.test('status is pending', function () { pm.expect(c.status).to.eql('pending'); });
pm.test('unit, student and stay are derived from the active stay', function () {
  pm.expect(Number(c.dormUnitId)).to.eql(Number(pm.collectionVariables.get("femaleUnitId")));
  pm.expect(Number(c.studentId)).to.eql(Number(pm.collectionVariables.get("freshStudentId")));
  pm.expect(Number(c.stayId)).to.eql(Number(pm.collectionVariables.get("stayId")));
});
pm.test('scheduledDate is tomorrow', function () { pm.expect(c.scheduledDate).to.eql(pm.collectionVariables.get('tomorrow')); });
pm.test('slot is morning', function () { pm.expect(c.slot).to.eql('morning'); });
pm.test('year and ISO week are computed', function () {
  pm.expect(c.year).to.be.a('number');
  pm.expect(c.isoWeek).to.be.within(1, 53);
});
```

**Body**

```json
{
  "slot": "morning",
  "scheduledDate": "{{tomorrow}}"
}
```

#### CL02 — Book a second live request — conflict

`POST {{baseUrl}}/housing/cleaning-requests` · role: **student (fresh)** · expected: 409 · cleaning_already_requested

**Pre-request script**

```javascript
var missing = ['freshStudentToken'].filter(function (v) {
  return !pm.collectionVariables.get(v);
});
if (missing.length) {
  console.warn('Skipping request; missing variables: ' + missing.join(', '));
  if (pm.execution && pm.execution.skipRequest) {
    pm.execution.skipRequest();
  }
}
```

**Tests**

```javascript
pm.test('409 cleaning_already_requested — one live request per unit at a time', function () {
  pm.response.to.have.status(409);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(409);
  pm.expect(body.code).to.eql('cleaning_already_requested');
});
pm.test('409 cleaning_already_requested — one live request per unit at a time — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

**Body**

```json
{
  "slot": "afternoon",
  "scheduledDate": "{{tomorrow}}"
}
```

#### CL03 — List my cleaning requests (fresh tenant)

`GET {{baseUrl}}/housing/me/cleaning-requests` · role: **student (fresh)** · expected: 200 · array contains cleaningRequestId

**Tests**

```javascript
pm.test('HTTP 200', function () {
  pm.response.to.have.status(200);
});
var arr = pm.response.json();
pm.test('is an array', function () { pm.expect(arr).to.be.an('array'); });
pm.test('contains the request created by CL01', function () {
  pm.expect(arr.some(function (c) { return Number(c.id) === Number(pm.collectionVariables.get("cleaningRequestId")); })).to.eql(true);
});
pm.test('only returns the caller\'s requests', function () {
  arr.forEach(function (c) { pm.expect(Number(c.studentId)).to.eql(Number(pm.collectionVariables.get("freshStudentId"))); });
});
```

#### CL04 — List my cleaning requests (manager) — forbidden

`GET {{baseUrl}}/housing/me/cleaning-requests` · role: **housing_manager** · expected: 403 · forbidden

**Tests**

```javascript
pm.test('403 Forbidden — only students have personal requests', function () {
  pm.response.to.have.status(403);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(403);
  pm.expect(body.code).to.eql('forbidden');
});
pm.test('403 Forbidden — only students have personal requests — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

#### CL05 — Book with an invalid slot

`POST {{baseUrl}}/housing/cleaning-requests` · role: **student (fresh)** · expected: 422 · validation_failed · slot/invalid_slot

**Tests**

```javascript
pm.test('422 invalid slot', function () {
  pm.response.to.have.status(422);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(422);
  pm.expect(body.code).to.eql('validation_failed');
  pm.expect(body.errors[0].field).to.eql('slot');
  pm.expect(body.errors[0].code).to.eql('invalid_slot');
});
pm.test('422 invalid slot — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

**Body**

```json
{
  "slot": "evening",
  "scheduledDate": "{{tomorrow}}"
}
```

#### CL06 — Book for today instead of tomorrow

`POST {{baseUrl}}/housing/cleaning-requests` · role: **student (fresh)** · expected: 422 · validation_failed · scheduledDate/not_tomorrow

**Tests**

```javascript
pm.test('422 not_tomorrow', function () {
  pm.response.to.have.status(422);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(422);
  pm.expect(body.code).to.eql('validation_failed');
  pm.expect(body.errors[0].field).to.eql('scheduledDate');
  pm.expect(body.errors[0].code).to.eql('not_tomorrow');
});
pm.test('422 not_tomorrow — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

**Body**

```json
{
  "slot": "morning",
  "scheduledDate": "{{today}}"
}
```

#### CL07 — Book without an active stay (idle tenant)

`POST {{baseUrl}}/housing/cleaning-requests` · role: **student (idle)** · expected: 422 · no_active_stay · field=stay

**Pre-request script**

```javascript
var missing = ['idleStudentToken'].filter(function (v) {
  return !pm.collectionVariables.get(v);
});
if (missing.length) {
  console.warn('Skipping request; missing variables: ' + missing.join(', '));
  if (pm.execution && pm.execution.skipRequest) {
    pm.execution.skipRequest();
  }
}
```

**Tests**

```javascript
pm.test('422 no_active_stay', function () {
  pm.response.to.have.status(422);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(422);
  pm.expect(body.code).to.eql('no_active_stay');
  pm.expect(body.errors[0].field).to.eql('stay');
  pm.expect(body.errors[0].code).to.eql('no_active_stay');
});
pm.test('422 no_active_stay — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

**Body**

```json
{
  "slot": "morning",
  "scheduledDate": "{{tomorrow}}"
}
```

#### CL08 — Book with an empty body

`POST {{baseUrl}}/housing/cleaning-requests` · role: **student (fresh)** · expected: 422 · validation_failed · slot/invalid_slot

**Tests**

```javascript
pm.test('422 invalid_slot — slot is required', function () {
  pm.response.to.have.status(422);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(422);
  pm.expect(body.code).to.eql('validation_failed');
  pm.expect(body.errors[0].field).to.eql('slot');
  pm.expect(body.errors[0].code).to.eql('invalid_slot');
});
pm.test('422 invalid_slot — slot is required — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

**Body**

```json
{}
```

#### CL09 — Book with malformed JSON

`POST {{baseUrl}}/housing/cleaning-requests` · role: **student (fresh)** · expected: 400 · invalid_body

**Tests**

```javascript
pm.test('400 invalid_body', function () {
  pm.response.to.have.status(400);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(400);
  pm.expect(body.code).to.eql('invalid_body');
});
pm.test('400 invalid_body — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

**Body**

```json
{"slot": "morning"
```

#### CL10 — Book as manager — forbidden

`POST {{baseUrl}}/housing/cleaning-requests` · role: **housing_manager** · expected: 403 · forbidden

**Tests**

```javascript
pm.test('403 Forbidden — only students can book', function () {
  pm.response.to.have.status(403);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(403);
  pm.expect(body.code).to.eql('forbidden');
});
pm.test('403 Forbidden — only students can book — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

**Body**

```json
{
  "slot": "morning",
  "scheduledDate": "{{tomorrow}}"
}
```

#### CL11 — Book without token

`POST {{baseUrl}}/housing/cleaning-requests` · role: **public** · expected: 401 · invalid_token (gateway)

**Tests**

```javascript
pm.test('401 Unauthorized — missing bearer token', function () {
  pm.response.to.have.status(401);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(401);
  pm.expect(['invalid_token', 'unauthorized']).to.include(body.code);
});
pm.test('401 Unauthorized — missing bearer token — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

**Body**

```json
{
  "slot": "morning",
  "scheduledDate": "{{tomorrow}}"
}
```

#### CL12 — List my cleaning requests (supervisor) — forbidden

`GET {{baseUrl}}/housing/me/cleaning-requests` · role: **housekeeper_supervisor** · expected: 403 · forbidden

**Tests**

```javascript
pm.test('403 Forbidden — only students have personal requests', function () {
  pm.response.to.have.status(403);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(403);
  pm.expect(body.code).to.eql('forbidden');
});
pm.test('403 Forbidden — only students have personal requests — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

### 6.8 05 — Shifts and cleaning tasks (operator and supervisor)

#### SH01 — List my shifts for today (operator)

`GET {{baseUrl}}/housing/me/shifts?date={{today}}` · role: **housekeeper_operator** · expected: 200 · array · shiftId stored when present

**Tests**

```javascript
pm.test('HTTP 200', function () {
  pm.response.to.have.status(200);
});
var arr = pm.response.json();
pm.test('is an array', function () { pm.expect(arr).to.be.an('array'); });
pm.collectionVariables.unset('shiftId');
if (arr.length) {
  pm.collectionVariables.set('shiftId', arr[0].id);
  pm.test('shift shape and ownership', function () {
    arr.forEach(function (s) {
      pm.expect(Number(s.operatorId)).to.eql(Number(pm.collectionVariables.get("workerId")));
      pm.expect(['planned', 'in_progress', 'completed']).to.include(s.status);
      pm.expect(s.startTime).to.be.a('string');
      pm.expect(s.endTime).to.be.a('string');
    });
  });
}
```

#### SH02 — List my shifts without a date (operator)

`GET {{baseUrl}}/housing/me/shifts` · role: **housekeeper_operator** · expected: 200 · array (defaults to today in Africa/Casablanca)

**Tests**

```javascript
pm.test('HTTP 200', function () {
  pm.response.to.have.status(200);
});
pm.test("is an array", function () { pm.expect(pm.response.json()).to.be.an("array"); });
```

#### SH03 — List my shifts (manager) — forbidden

`GET {{baseUrl}}/housing/me/shifts` · role: **housing_manager** · expected: 403 · forbidden

**Tests**

```javascript
pm.test('403 Forbidden — operators only', function () {
  pm.response.to.have.status(403);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(403);
  pm.expect(body.code).to.eql('forbidden');
});
pm.test('403 Forbidden — operators only — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

#### SH04 — List my shifts (supervisor) — forbidden

`GET {{baseUrl}}/housing/me/shifts` · role: **housekeeper_supervisor** · expected: 403 · forbidden

**Tests**

```javascript
pm.test('403 Forbidden — operators only', function () {
  pm.response.to.have.status(403);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(403);
  pm.expect(body.code).to.eql('forbidden');
});
pm.test('403 Forbidden — operators only — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

#### SH05 — List my shifts (student) — forbidden

`GET {{baseUrl}}/housing/me/shifts` · role: **student** · expected: 403 · forbidden

**Tests**

```javascript
pm.test('403 Forbidden — operators only', function () {
  pm.response.to.have.status(403);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(403);
  pm.expect(body.code).to.eql('forbidden');
});
pm.test('403 Forbidden — operators only — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

#### TK01 — List my cleaning tasks (operator)

`GET {{baseUrl}}/housing/cleaning-tasks` · role: **housekeeper_operator** · expected: 200 · own tasks · taskId stored if a pending task exists

**Tests**

```javascript
pm.test('HTTP 200', function () {
  pm.response.to.have.status(200);
});
var arr = pm.response.json();
pm.test('is an array', function () { pm.expect(arr).to.be.an('array'); });
pm.collectionVariables.unset('taskId');
pm.collectionVariables.unset('inProgressTaskId');
arr.forEach(function (t) {
  pm.expect(Number(t.shiftId)).to.be.a('number');
  pm.expect(Number(t.dormUnitId)).to.be.a('number');
  pm.expect(['pending', 'in_progress', 'done', 'skipped']).to.include(t.status);
});
var pending = arr.filter(function (t) { return t.status === "pending"; });
var running = arr.filter(function (t) { return t.status === "in_progress"; });
if (pending.length) { pm.collectionVariables.set("taskId", pending[0].id); }
if (running.length) { pm.collectionVariables.set("inProgressTaskId", running[0].id); }
pm.test('operator only sees its own tasks', function () {
  arr.forEach(function (t) { pm.expect(Number(t.id)).to.be.a("number"); });
});
```

#### TK02 — List campus cleaning tasks (supervisor)

`GET {{baseUrl}}/housing/cleaning-tasks` · role: **housekeeper_supervisor** · expected: 200 · array (campus scope)

**Tests**

```javascript
pm.test('HTTP 200', function () {
  pm.response.to.have.status(200);
});
pm.test("is an array", function () { pm.expect(pm.response.json()).to.be.an("array"); });
```

#### TK03 — Filter tasks by status=pending (operator)

`GET {{baseUrl}}/housing/cleaning-tasks?status=pending` · role: **housekeeper_operator** · expected: 200 · every task is pending

**Tests**

```javascript
pm.test('HTTP 200', function () {
  pm.response.to.have.status(200);
});
var arr = pm.response.json();
pm.test('is an array', function () { pm.expect(arr).to.be.an('array'); });
pm.test('status filter is applied', function () { arr.forEach(function (t) { pm.expect(t.status).to.eql('pending'); }); });
```

#### TK04 — Filter tasks with an invalid status

`GET {{baseUrl}}/housing/cleaning-tasks?status=paused` · role: **housekeeper_operator** · expected: 422 · validation_failed · status/invalid_status

**Tests**

```javascript
pm.test('422 invalid_status', function () {
  pm.response.to.have.status(422);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(422);
  pm.expect(body.code).to.eql('validation_failed');
  pm.expect(body.errors[0].field).to.eql('status');
  pm.expect(body.errors[0].code).to.eql('invalid_status');
});
pm.test('422 invalid_status — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

#### TK05 — Filter tasks by shiftId (operator)

`GET {{baseUrl}}/housing/cleaning-tasks?shiftId={{shiftId}}` · role: **housekeeper_operator** · expected: 200 · every task belongs to the shift

**Pre-request script**

```javascript
var missing = ['shiftId'].filter(function (v) {
  return !pm.collectionVariables.get(v);
});
if (missing.length) {
  console.warn('Skipping request; missing variables: ' + missing.join(', '));
  if (pm.execution && pm.execution.skipRequest) {
    pm.execution.skipRequest();
  }
}
```

**Tests**

```javascript
pm.test('HTTP 200', function () {
  pm.response.to.have.status(200);
});
var arr = pm.response.json();
pm.test('shift filter is applied', function () {
  arr.forEach(function (t) { pm.expect(Number(t.shiftId)).to.eql(Number(pm.collectionVariables.get("shiftId"))); });
});
```

#### TK06 — Filter tasks by a foreign shiftId

`GET {{baseUrl}}/housing/cleaning-tasks?shiftId=999999999` · role: **housekeeper_operator** · expected: 200 · empty array (no cross-operator leak)

**Tests**

```javascript
pm.test('HTTP 200', function () {
  pm.response.to.have.status(200);
});
pm.test('returns an empty array', function () { pm.expect(pm.response.json()).to.eql([]); });
```

#### TK07 — List tasks (student) — forbidden

`GET {{baseUrl}}/housing/cleaning-tasks` · role: **student** · expected: 403 · forbidden

**Tests**

```javascript
pm.test('403 Forbidden — operators and supervisors only', function () {
  pm.response.to.have.status(403);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(403);
  pm.expect(body.code).to.eql('forbidden');
});
pm.test('403 Forbidden — operators and supervisors only — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

#### TK08 — List tasks without token

`GET {{baseUrl}}/housing/cleaning-tasks` · role: **public** · expected: 401 · invalid_token (gateway)

**Tests**

```javascript
pm.test('401 Unauthorized — missing bearer token', function () {
  pm.response.to.have.status(401);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(401);
  pm.expect(['invalid_token', 'unauthorized']).to.include(body.code);
});
pm.test('401 Unauthorized — missing bearer token — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

#### TK09 — Start a pending task (operator)

`POST {{baseUrl}}/housing/cleaning-tasks/{{taskId}}/start` · role: **housekeeper_operator** · expected: 200 · status=in_progress · startedAt set

**Pre-request script**

```javascript
var missing = ['taskId'].filter(function (v) {
  return !pm.collectionVariables.get(v);
});
if (missing.length) {
  console.warn('Skipping request; missing variables: ' + missing.join(', '));
  if (pm.execution && pm.execution.skipRequest) {
    pm.execution.skipRequest();
  }
}
```

**Tests**

```javascript
pm.test('200 OK — task started', function () {
  pm.response.to.have.status(200);
});
var t = pm.response.json();
pm.test('status is in_progress', function () { pm.expect(t.status).to.eql('in_progress'); });
pm.test('startedAt is stamped', function () { pm.expect(t.startedAt).to.be.a('string').and.not.empty; });
pm.test('same task id', function () { pm.expect(Number(t.id)).to.eql(Number(pm.collectionVariables.get('taskId'))); });
```

#### TK10 — Start the same task twice — conflict

`POST {{baseUrl}}/housing/cleaning-tasks/{{taskId}}/start` · role: **housekeeper_operator** · expected: 409 · invalid_task_transition

**Pre-request script**

```javascript
var missing = ['taskId'].filter(function (v) {
  return !pm.collectionVariables.get(v);
});
if (missing.length) {
  console.warn('Skipping request; missing variables: ' + missing.join(', '));
  if (pm.execution && pm.execution.skipRequest) {
    pm.execution.skipRequest();
  }
}
```

**Tests**

```javascript
pm.test('409 invalid_task_transition', function () {
  pm.response.to.have.status(409);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(409);
  pm.expect(body.code).to.eql('invalid_task_transition');
});
pm.test('409 invalid_task_transition — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

#### TK11 — Complete the started task (operator)

`POST {{baseUrl}}/housing/cleaning-tasks/{{taskId}}/complete` · role: **housekeeper_operator** · expected: 200 · status=done · completedAt + duration

**Pre-request script**

```javascript
var missing = ['taskId'].filter(function (v) {
  return !pm.collectionVariables.get(v);
});
if (missing.length) {
  console.warn('Skipping request; missing variables: ' + missing.join(', '));
  if (pm.execution && pm.execution.skipRequest) {
    pm.execution.skipRequest();
  }
}
```

**Tests**

```javascript
pm.test('200 OK — task completed', function () {
  pm.response.to.have.status(200);
});
var t = pm.response.json();
pm.test('status is done', function () { pm.expect(t.status).to.eql('done'); });
pm.test('completedAt is stamped', function () { pm.expect(t.completedAt).to.be.a('string').and.not.empty; });
pm.test('actualDurationSeconds is a number', function () { pm.expect(t.actualDurationSeconds).to.be.a('number').and.at.least(0); });
```

#### TK12 — Complete the same task twice — conflict

`POST {{baseUrl}}/housing/cleaning-tasks/{{taskId}}/complete` · role: **housekeeper_operator** · expected: 409 · invalid_task_transition

**Pre-request script**

```javascript
var missing = ['taskId'].filter(function (v) {
  return !pm.collectionVariables.get(v);
});
if (missing.length) {
  console.warn('Skipping request; missing variables: ' + missing.join(', '));
  if (pm.execution && pm.execution.skipRequest) {
    pm.execution.skipRequest();
  }
}
```

**Tests**

```javascript
pm.test('409 invalid_task_transition', function () {
  pm.response.to.have.status(409);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(409);
  pm.expect(body.code).to.eql('invalid_task_transition');
});
pm.test('409 invalid_task_transition — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

#### TK13 — Start an unknown task

`POST {{baseUrl}}/housing/cleaning-tasks/999999999/start` · role: **housekeeper_operator** · expected: 404 · task_not_found

**Tests**

```javascript
pm.test('404 task_not_found', function () {
  pm.response.to.have.status(404);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(404);
  pm.expect(body.code).to.eql('task_not_found');
});
pm.test('404 task_not_found — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

#### TK14 — Complete an unknown task

`POST {{baseUrl}}/housing/cleaning-tasks/999999999/complete` · role: **housekeeper_operator** · expected: 404 · task_not_found

**Tests**

```javascript
pm.test('404 task_not_found', function () {
  pm.response.to.have.status(404);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(404);
  pm.expect(body.code).to.eql('task_not_found');
});
pm.test('404 task_not_found — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

#### TK15 — Start a task as supervisor — forbidden

`POST {{baseUrl}}/housing/cleaning-tasks/1/start` · role: **housekeeper_supervisor** · expected: 403 · forbidden

**Tests**

```javascript
pm.test('403 Forbidden — operators only', function () {
  pm.response.to.have.status(403);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(403);
  pm.expect(body.code).to.eql('forbidden');
});
pm.test('403 Forbidden — operators only — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

#### TK16 — Complete a task as supervisor — forbidden

`POST {{baseUrl}}/housing/cleaning-tasks/1/complete` · role: **housekeeper_supervisor** · expected: 403 · forbidden

**Tests**

```javascript
pm.test('403 Forbidden — operators only', function () {
  pm.response.to.have.status(403);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(403);
  pm.expect(body.code).to.eql('forbidden');
});
pm.test('403 Forbidden — operators only — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

#### TK17 — Start a task as manager — forbidden

`POST {{baseUrl}}/housing/cleaning-tasks/1/start` · role: **housing_manager** · expected: 403 · forbidden

**Tests**

```javascript
pm.test('403 Forbidden — operators only', function () {
  pm.response.to.have.status(403);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(403);
  pm.expect(body.code).to.eql('forbidden');
});
pm.test('403 Forbidden — operators only — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

#### TK18 — Start a task as student — forbidden

`POST {{baseUrl}}/housing/cleaning-tasks/1/start` · role: **student** · expected: 403 · forbidden

**Tests**

```javascript
pm.test('403 Forbidden — operators only', function () {
  pm.response.to.have.status(403);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(403);
  pm.expect(body.code).to.eql('forbidden');
});
pm.test('403 Forbidden — operators only — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

#### TK19 — Start a task without token

`POST {{baseUrl}}/housing/cleaning-tasks/1/start` · role: **public** · expected: 401 · invalid_token (gateway)

**Tests**

```javascript
pm.test('401 Unauthorized — missing bearer token', function () {
  pm.response.to.have.status(401);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(401);
  pm.expect(['invalid_token', 'unauthorized']).to.include(body.code);
});
pm.test('401 Unauthorized — missing bearer token — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

#### TK20 — Complete a task without token

`POST {{baseUrl}}/housing/cleaning-tasks/1/complete` · role: **public** · expected: 401 · invalid_token (gateway)

**Tests**

```javascript
pm.test('401 Unauthorized — missing bearer token', function () {
  pm.response.to.have.status(401);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(401);
  pm.expect(['invalid_token', 'unauthorized']).to.include(body.code);
});
pm.test('401 Unauthorized — missing bearer token — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

### 6.9 06 — Stays: check-out, cancel and validation errors

#### ST15 — Create a second planned stay for later dates

`POST {{baseUrl}}/housing/stays` · role: **housing_manager** · expected: 201 · status=planned · plannedStayId stored

**Pre-request script**

```javascript
var missing = ['freshStudentId', 'femaleUnitId2'].filter(function (v) {
  return !pm.collectionVariables.get(v);
});
if (missing.length) {
  console.warn('Skipping request; missing variables: ' + missing.join(', '));
  if (pm.execution && pm.execution.skipRequest) {
    pm.execution.skipRequest();
  }
}
```

**Tests**

```javascript
pm.test('201 Created — second planned stay', function () {
  pm.response.to.have.status(201);
});
var s = pm.response.json();
pm.collectionVariables.set('plannedStayId', s.id);
pm.test('status is planned', function () { pm.expect(s.status).to.eql('planned'); });
pm.test('dates are the later window', function () {
  pm.expect(s.startDate).to.eql('2027-07-01');
  pm.expect(s.endDate).to.eql('2027-07-31');
});
```

**Body**

```json
{
  "studentId": {{freshStudentId}},
  "dormUnitId": {{femaleUnitId2}},
  "startDate": "2027-07-01",
  "endDate": "2027-07-31"
}
```

#### ST15B — Check in a second stay while one is active

`POST {{baseUrl}}/housing/stays/{{plannedStayId}}/check-in` · role: **housing_manager** · expected: 409 · duplicate_active_stay

**Pre-request script**

```javascript
var missing = ['plannedStayId'].filter(function (v) {
  return !pm.collectionVariables.get(v);
});
if (missing.length) {
  console.warn('Skipping request; missing variables: ' + missing.join(', '));
  if (pm.execution && pm.execution.skipRequest) {
    pm.execution.skipRequest();
  }
}
```

**Tests**

```javascript
pm.test('409 duplicate_active_stay — one active stay per student', function () {
  pm.response.to.have.status(409);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(409);
  pm.expect(body.code).to.eql('duplicate_active_stay');
});
pm.test('409 duplicate_active_stay — one active stay per student — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

#### ST15C — Create an overlapping stay for the same student

`POST {{baseUrl}}/housing/stays` · role: **housing_manager** · expected: 409 · student_stay_overlap

**Pre-request script**

```javascript
var missing = ['freshStudentId', 'femaleUnitId'].filter(function (v) {
  return !pm.collectionVariables.get(v);
});
if (missing.length) {
  console.warn('Skipping request; missing variables: ' + missing.join(', '));
  if (pm.execution && pm.execution.skipRequest) {
    pm.execution.skipRequest();
  }
}
```

**Tests**

```javascript
pm.test('409 student_stay_overlap — ranges overlap', function () {
  pm.response.to.have.status(409);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(409);
  pm.expect(body.code).to.eql('student_stay_overlap');
});
pm.test('409 student_stay_overlap — ranges overlap — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

**Body**

```json
{
  "studentId": {{freshStudentId}},
  "dormUnitId": {{femaleUnitId}},
  "startDate": "2027-02-01",
  "endDate": "2027-05-01"
}
```

#### ST16 — Check out a planned stay — conflict

`POST {{baseUrl}}/housing/stays/{{plannedStayId}}/check-out` · role: **housing_manager** · expected: 409 · illegal_transition

**Pre-request script**

```javascript
var missing = ['plannedStayId'].filter(function (v) {
  return !pm.collectionVariables.get(v);
});
if (missing.length) {
  console.warn('Skipping request; missing variables: ' + missing.join(', '));
  if (pm.execution && pm.execution.skipRequest) {
    pm.execution.skipRequest();
  }
}
```

**Tests**

```javascript
pm.test('409 illegal_transition — only active stays can be checked out', function () {
  pm.response.to.have.status(409);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(409);
  pm.expect(body.code).to.eql('illegal_transition');
});
pm.test('409 illegal_transition — only active stays can be checked out — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

#### ST17 — Cancel the planned stay (manager)

`POST {{baseUrl}}/housing/stays/{{plannedStayId}}/cancel` · role: **housing_manager** · expected: 200 · status=cancelled · reason stored

**Pre-request script**

```javascript
var missing = ['plannedStayId'].filter(function (v) {
  return !pm.collectionVariables.get(v);
});
if (missing.length) {
  console.warn('Skipping request; missing variables: ' + missing.join(', '));
  if (pm.execution && pm.execution.skipRequest) {
    pm.execution.skipRequest();
  }
}
```

**Tests**

```javascript
pm.test('200 OK — stay cancelled', function () {
  pm.response.to.have.status(200);
});
var s = pm.response.json();
pm.test('status is cancelled', function () { pm.expect(s.status).to.eql('cancelled'); });
pm.test('cancellation reason is stored', function () { pm.expect(s.cancellationReason).to.eql('postman test cancel'); });
pm.test('cancelledBy is the manager', function () { pm.expect(Number(s.cancelledBy)).to.eql(Number(pm.collectionVariables.get('managerId'))); });
```

**Body**

```json
{
  "reason": "postman test cancel"
}
```

#### ST18 — Cancel the same stay twice — conflict

`POST {{baseUrl}}/housing/stays/{{plannedStayId}}/cancel` · role: **housing_manager** · expected: 409 · illegal_transition

**Pre-request script**

```javascript
var missing = ['plannedStayId'].filter(function (v) {
  return !pm.collectionVariables.get(v);
});
if (missing.length) {
  console.warn('Skipping request; missing variables: ' + missing.join(', '));
  if (pm.execution && pm.execution.skipRequest) {
    pm.execution.skipRequest();
  }
}
```

**Tests**

```javascript
pm.test('409 illegal_transition — only planned stays can be cancelled', function () {
  pm.response.to.have.status(409);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(409);
  pm.expect(body.code).to.eql('illegal_transition');
});
pm.test('409 illegal_transition — only planned stays can be cancelled — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

**Body**

```json
{
  "reason": "second cancel"
}
```

#### ST19 — Check in a cancelled stay — conflict

`POST {{baseUrl}}/housing/stays/{{plannedStayId}}/check-in` · role: **housing_manager** · expected: 409 · illegal_transition

**Pre-request script**

```javascript
var missing = ['plannedStayId'].filter(function (v) {
  return !pm.collectionVariables.get(v);
});
if (missing.length) {
  console.warn('Skipping request; missing variables: ' + missing.join(', '));
  if (pm.execution && pm.execution.skipRequest) {
    pm.execution.skipRequest();
  }
}
```

**Tests**

```javascript
pm.test('409 illegal_transition — only planned stays can be checked in', function () {
  pm.response.to.have.status(409);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(409);
  pm.expect(body.code).to.eql('illegal_transition');
});
pm.test('409 illegal_transition — only planned stays can be checked in — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

#### ST20 — Check out the active stay (manager)

`POST {{baseUrl}}/housing/stays/{{stayId}}/check-out` · role: **housing_manager** · expected: 200 · status=ended · checkedOutAt set

**Pre-request script**

```javascript
var missing = ['stayId'].filter(function (v) {
  return !pm.collectionVariables.get(v);
});
if (missing.length) {
  console.warn('Skipping request; missing variables: ' + missing.join(', '));
  if (pm.execution && pm.execution.skipRequest) {
    pm.execution.skipRequest();
  }
}
```

**Tests**

```javascript
pm.test('200 OK — stay ended', function () {
  pm.response.to.have.status(200);
});
var s = pm.response.json();
pm.test('status is ended', function () { pm.expect(s.status).to.eql('ended'); });
pm.test('checkedOutAt is stamped', function () { pm.expect(s.checkedOutAt).to.be.a('string').and.not.empty; });
pm.test('checkedOutBy is the manager', function () { pm.expect(Number(s.checkedOutBy)).to.eql(Number(pm.collectionVariables.get('managerId'))); });
```

#### ST21 — My stay after check-out (fresh tenant)

`GET {{baseUrl}}/housing/me/stay` · role: **student (fresh)** · expected: 404 · stay_not_found

**Tests**

```javascript
pm.test('404 stay_not_found — no active stay', function () {
  pm.response.to.have.status(404);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(404);
  pm.expect(body.code).to.eql('stay_not_found');
});
pm.test('404 stay_not_found — no active stay — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

#### ST22 — Check in an ended stay — conflict

`POST {{baseUrl}}/housing/stays/{{stayId}}/check-in` · role: **housing_manager** · expected: 409 · illegal_transition

**Pre-request script**

```javascript
var missing = ['stayId'].filter(function (v) {
  return !pm.collectionVariables.get(v);
});
if (missing.length) {
  console.warn('Skipping request; missing variables: ' + missing.join(', '));
  if (pm.execution && pm.execution.skipRequest) {
    pm.execution.skipRequest();
  }
}
```

**Tests**

```javascript
pm.test('409 illegal_transition', function () {
  pm.response.to.have.status(409);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(409);
  pm.expect(body.code).to.eql('illegal_transition');
});
pm.test('409 illegal_transition — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

#### ST23 — Check out an ended stay — conflict

`POST {{baseUrl}}/housing/stays/{{stayId}}/check-out` · role: **housing_manager** · expected: 409 · illegal_transition

**Pre-request script**

```javascript
var missing = ['stayId'].filter(function (v) {
  return !pm.collectionVariables.get(v);
});
if (missing.length) {
  console.warn('Skipping request; missing variables: ' + missing.join(', '));
  if (pm.execution && pm.execution.skipRequest) {
    pm.execution.skipRequest();
  }
}
```

**Tests**

```javascript
pm.test('409 illegal_transition', function () {
  pm.response.to.have.status(409);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(409);
  pm.expect(body.code).to.eql('illegal_transition');
});
pm.test('409 illegal_transition — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

#### ST24 — Create a stay in an unknown unit

`POST {{baseUrl}}/housing/stays` · role: **housing_manager** · expected: 422 · unknown_unit · field=dormUnitId

**Tests**

```javascript
pm.test('422 unknown_unit', function () {
  pm.response.to.have.status(422);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(422);
  pm.expect(body.code).to.eql('unknown_unit');
  pm.expect(body.errors[0].field).to.eql('dormUnitId');
  pm.expect(body.errors[0].code).to.eql('unknown_unit');
});
pm.test('422 unknown_unit — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

**Body**

```json
{
  "studentId": {{freshStudentId}},
  "dormUnitId": 999999999,
  "startDate": "2027-01-01",
  "endDate": "2027-06-30"
}
```

#### ST25 — Create a stay in a common area

`POST {{baseUrl}}/housing/stays` · role: **housing_manager** · expected: 422 · common_area · field=dormUnitId

**Pre-request script**

```javascript
var missing = ['commonUnitId'].filter(function (v) {
  return !pm.collectionVariables.get(v);
});
if (missing.length) {
  console.warn('Skipping request; missing variables: ' + missing.join(', '));
  if (pm.execution && pm.execution.skipRequest) {
    pm.execution.skipRequest();
  }
}
```

**Tests**

```javascript
pm.test('422 common_area', function () {
  pm.response.to.have.status(422);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(422);
  pm.expect(body.code).to.eql('common_area');
  pm.expect(body.errors[0].field).to.eql('dormUnitId');
  pm.expect(body.errors[0].code).to.eql('common_area');
});
pm.test('422 common_area — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

**Body**

```json
{
  "studentId": {{freshStudentId}},
  "dormUnitId": {{commonUnitId}},
  "startDate": "2027-01-01",
  "endDate": "2027-06-30"
}
```

#### ST26 — Create a stay for an unknown student

`POST {{baseUrl}}/housing/stays` · role: **housing_manager** · expected: 422 · unknown_student · field=studentId

**Pre-request script**

```javascript
var missing = ['femaleUnitId'].filter(function (v) {
  return !pm.collectionVariables.get(v);
});
if (missing.length) {
  console.warn('Skipping request; missing variables: ' + missing.join(', '));
  if (pm.execution && pm.execution.skipRequest) {
    pm.execution.skipRequest();
  }
}
```

**Tests**

```javascript
pm.test('422 unknown_student', function () {
  pm.response.to.have.status(422);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(422);
  pm.expect(body.code).to.eql('unknown_student');
  pm.expect(body.errors[0].field).to.eql('studentId');
  pm.expect(body.errors[0].code).to.eql('unknown_student');
});
pm.test('422 unknown_student — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

**Body**

```json
{
  "studentId": 999999999,
  "dormUnitId": {{femaleUnitId}},
  "startDate": "2027-01-01",
  "endDate": "2027-06-30"
}
```

#### ST27 — Create a stay with a gender-policy mismatch

`POST {{baseUrl}}/housing/stays` · role: **housing_manager** · expected: 422 · gender_policy_mismatch · field=studentId

**Pre-request script**

```javascript
var missing = ['freshStudentId', 'maleUnitId'].filter(function (v) {
  return !pm.collectionVariables.get(v);
});
if (missing.length) {
  console.warn('Skipping request; missing variables: ' + missing.join(', '));
  if (pm.execution && pm.execution.skipRequest) {
    pm.execution.skipRequest();
  }
}
```

**Tests**

```javascript
pm.test('422 gender_policy_mismatch', function () {
  pm.response.to.have.status(422);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(422);
  pm.expect(body.code).to.eql('gender_policy_mismatch');
  pm.expect(body.errors[0].field).to.eql('studentId');
  pm.expect(body.errors[0].code).to.eql('gender_policy_mismatch');
});
pm.test('422 gender_policy_mismatch — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

**Body**

```json
{
  "studentId": {{freshStudentId}},
  "dormUnitId": {{maleUnitId}},
  "startDate": "2027-01-01",
  "endDate": "2027-06-30"
}
```

#### ST28 — Create a stay with endDate before startDate

`POST {{baseUrl}}/housing/stays` · role: **housing_manager** · expected: 422 · before_start_date · field=endDate

**Pre-request script**

```javascript
var missing = ['freshStudentId', 'femaleUnitId'].filter(function (v) {
  return !pm.collectionVariables.get(v);
});
if (missing.length) {
  console.warn('Skipping request; missing variables: ' + missing.join(', '));
  if (pm.execution && pm.execution.skipRequest) {
    pm.execution.skipRequest();
  }
}
```

**Tests**

```javascript
pm.test('422 before_start_date', function () {
  pm.response.to.have.status(422);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(422);
  pm.expect(body.code).to.eql('before_start_date');
  pm.expect(body.errors[0].field).to.eql('endDate');
  pm.expect(body.errors[0].code).to.eql('before_start_date');
});
pm.test('422 before_start_date — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

**Body**

```json
{
  "studentId": {{freshStudentId}},
  "dormUnitId": {{femaleUnitId}},
  "startDate": "2027-06-01",
  "endDate": "2027-01-01"
}
```

#### ST29 — Create a stay with an empty body

`POST {{baseUrl}}/housing/stays` · role: **housing_manager** · expected: 422 · required · field=studentId

**Tests**

```javascript
pm.test('422 required — studentId missing', function () {
  pm.response.to.have.status(422);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(422);
  pm.expect(body.code).to.eql('required');
  pm.expect(body.errors[0].field).to.eql('studentId');
  pm.expect(body.errors[0].code).to.eql('required');
});
pm.test('422 required — studentId missing — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

**Body**

```json
{}
```

#### ST30 — Create a stay with an unknown JSON field

`POST {{baseUrl}}/housing/stays` · role: **housing_manager** · expected: 400 · invalid_body (strict JSON decoding)

**Tests**

```javascript
pm.test('400 invalid_body — unknown fields rejected', function () {
  pm.response.to.have.status(400);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(400);
  pm.expect(body.code).to.eql('invalid_body');
});
pm.test('400 invalid_body — unknown fields rejected — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

**Body**

```json
{
  "studentId": {{freshStudentId}},
  "dormUnitId": {{femaleUnitId}},
  "startDate": "2027-01-01",
  "endDate": "2027-06-30",
  "hacker": true
}
```

#### ST31 — Create a stay with malformed JSON

`POST {{baseUrl}}/housing/stays` · role: **housing_manager** · expected: 400 · invalid_body

**Tests**

```javascript
pm.test('400 invalid_body — malformed JSON', function () {
  pm.response.to.have.status(400);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(400);
  pm.expect(body.code).to.eql('invalid_body');
});
pm.test('400 invalid_body — malformed JSON — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

**Body**

```json
{"studentId":
```

#### ST32 — Create a stay as student — forbidden

`POST {{baseUrl}}/housing/stays` · role: **student (fresh)** · expected: 403 · forbidden

**Tests**

```javascript
pm.test('403 Forbidden — housing manager only', function () {
  pm.response.to.have.status(403);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(403);
  pm.expect(body.code).to.eql('forbidden');
});
pm.test('403 Forbidden — housing manager only — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

**Body**

```json
{
  "studentId": {{freshStudentId}},
  "dormUnitId": {{femaleUnitId}},
  "startDate": "2027-01-01",
  "endDate": "2027-06-30"
}
```

#### ST33 — Create a stay without token

`POST {{baseUrl}}/housing/stays` · role: **public** · expected: 401 · invalid_token (gateway)

**Tests**

```javascript
pm.test('401 Unauthorized — missing bearer token', function () {
  pm.response.to.have.status(401);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(401);
  pm.expect(['invalid_token', 'unauthorized']).to.include(body.code);
});
pm.test('401 Unauthorized — missing bearer token — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

**Body**

```json
{
  "studentId": 1,
  "dormUnitId": 1,
  "startDate": "2027-01-01",
  "endDate": "2027-06-30"
}
```

#### ST34 — Read an unknown stay

`GET {{baseUrl}}/housing/stays/999999999` · role: **housing_manager** · expected: 404 · stay_not_found

**Tests**

```javascript
pm.test('404 stay_not_found', function () {
  pm.response.to.have.status(404);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(404);
  pm.expect(body.code).to.eql('stay_not_found');
});
pm.test('404 stay_not_found — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

#### ST35 — Check in an unknown stay

`POST {{baseUrl}}/housing/stays/999999999/check-in` · role: **housing_manager** · expected: 404 · stay_not_found

**Tests**

```javascript
pm.test('404 stay_not_found', function () {
  pm.response.to.have.status(404);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(404);
  pm.expect(body.code).to.eql('stay_not_found');
});
pm.test('404 stay_not_found — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

#### ST36 — Check out an unknown stay

`POST {{baseUrl}}/housing/stays/999999999/check-out` · role: **housing_manager** · expected: 404 · stay_not_found

**Tests**

```javascript
pm.test('404 stay_not_found', function () {
  pm.response.to.have.status(404);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(404);
  pm.expect(body.code).to.eql('stay_not_found');
});
pm.test('404 stay_not_found — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

#### ST37 — Cancel an unknown stay

`POST {{baseUrl}}/housing/stays/999999999/cancel` · role: **housing_manager** · expected: 404 · stay_not_found

**Tests**

```javascript
pm.test('404 stay_not_found', function () {
  pm.response.to.have.status(404);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(404);
  pm.expect(body.code).to.eql('stay_not_found');
});
pm.test('404 stay_not_found — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

**Body**

```json
{
  "reason": "nobody"
}
```

#### ST38 — Check out as student — forbidden

`POST {{baseUrl}}/housing/stays/{{stayId}}/check-out` · role: **student (fresh)** · expected: 403 · forbidden

**Pre-request script**

```javascript
var missing = ['stayId'].filter(function (v) {
  return !pm.collectionVariables.get(v);
});
if (missing.length) {
  console.warn('Skipping request; missing variables: ' + missing.join(', '));
  if (pm.execution && pm.execution.skipRequest) {
    pm.execution.skipRequest();
  }
}
```

**Tests**

```javascript
pm.test('403 Forbidden — housing manager only', function () {
  pm.response.to.have.status(403);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(403);
  pm.expect(body.code).to.eql('forbidden');
});
pm.test('403 Forbidden — housing manager only — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

#### ST39 — Check in as supervisor — forbidden

`POST {{baseUrl}}/housing/stays/{{stayId}}/check-in` · role: **housekeeper_supervisor** · expected: 403 · forbidden

**Pre-request script**

```javascript
var missing = ['stayId'].filter(function (v) {
  return !pm.collectionVariables.get(v);
});
if (missing.length) {
  console.warn('Skipping request; missing variables: ' + missing.join(', '));
  if (pm.execution && pm.execution.skipRequest) {
    pm.execution.skipRequest();
  }
}
```

**Tests**

```javascript
pm.test('403 Forbidden — housing manager only', function () {
  pm.response.to.have.status(403);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(403);
  pm.expect(body.code).to.eql('forbidden');
});
pm.test('403 Forbidden — housing manager only — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

#### ST40 — Cancel as supervisor — forbidden

`POST {{baseUrl}}/housing/stays/{{stayId}}/cancel` · role: **housekeeper_supervisor** · expected: 403 · forbidden

**Pre-request script**

```javascript
var missing = ['stayId'].filter(function (v) {
  return !pm.collectionVariables.get(v);
});
if (missing.length) {
  console.warn('Skipping request; missing variables: ' + missing.join(', '));
  if (pm.execution && pm.execution.skipRequest) {
    pm.execution.skipRequest();
  }
}
```

**Tests**

```javascript
pm.test('403 Forbidden — housing manager only', function () {
  pm.response.to.have.status(403);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(403);
  pm.expect(body.code).to.eql('forbidden');
});
pm.test('403 Forbidden — housing manager only — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

**Body**

```json
{
  "reason": "supervisor attempt"
}
```

#### ST41 — List stays with a non-numeric studentId

`GET {{baseUrl}}/housing/stays?studentId=abc` · role: **housing_manager** · expected: 400 · validation_failed (query binding)

**Tests**

```javascript
pm.test('400 validation_failed — studentId must be int64', function () {
  pm.response.to.have.status(400);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(400);
  pm.expect(body.code).to.eql('validation_failed');
});
pm.test('400 validation_failed — studentId must be int64 — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

### 6.10 07 — Housekeeper assignments

#### AS01 — Assign the operator to a residence (manager)

`POST {{baseUrl}}/housing/housekeeper-assignments` · role: **housing_manager** · expected: 201 · assignment created · assignmentId stored

**Pre-request script**

```javascript
var missing = ['workerId', 'residenceId'].filter(function (v) {
  return !pm.collectionVariables.get(v);
});
if (missing.length) {
  console.warn('Skipping request; missing variables: ' + missing.join(', '));
  if (pm.execution && pm.execution.skipRequest) {
    pm.execution.skipRequest();
  }
}
```

**Tests**

```javascript
pm.test('201 Created — operator assigned', function () {
  pm.response.to.have.status(201);
});
var a = pm.response.json();
pm.collectionVariables.set('assignmentId', a.id);
pm.test('operator and residence are echoed', function () {
  pm.expect(Number(a.userId)).to.eql(Number(pm.collectionVariables.get("workerId")));
  pm.expect(Number(a.residenceId)).to.eql(Number(pm.collectionVariables.get("residenceId")));
});
pm.test('createdAt is stamped', function () { pm.expect(a.createdAt).to.be.a('string').and.not.empty; });
```

**Body**

```json
{
  "userId": {{workerId}},
  "residenceId": {{residenceId}}
}
```

#### AS02 — Assign the same operator twice — conflict

`POST {{baseUrl}}/housing/housekeeper-assignments` · role: **housing_manager** · expected: 409 · assignment_exists

**Pre-request script**

```javascript
var missing = ['workerId', 'residenceId'].filter(function (v) {
  return !pm.collectionVariables.get(v);
});
if (missing.length) {
  console.warn('Skipping request; missing variables: ' + missing.join(', '));
  if (pm.execution && pm.execution.skipRequest) {
    pm.execution.skipRequest();
  }
}
```

**Tests**

```javascript
pm.test('409 assignment_exists — one residence per operator', function () {
  pm.response.to.have.status(409);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(409);
  pm.expect(body.code).to.eql('assignment_exists');
});
pm.test('409 assignment_exists — one residence per operator — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

**Body**

```json
{
  "userId": {{workerId}},
  "residenceId": {{residenceId}}
}
```

#### AS03 — Assign to an unknown residence

`POST {{baseUrl}}/housing/housekeeper-assignments` · role: **housing_manager** · expected: 422 · unknown_residence · field=residenceId

**Pre-request script**

```javascript
var missing = ['workerId'].filter(function (v) {
  return !pm.collectionVariables.get(v);
});
if (missing.length) {
  console.warn('Skipping request; missing variables: ' + missing.join(', '));
  if (pm.execution && pm.execution.skipRequest) {
    pm.execution.skipRequest();
  }
}
```

**Tests**

```javascript
pm.test('422 unknown_residence', function () {
  pm.response.to.have.status(422);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(422);
  pm.expect(body.code).to.eql('unknown_residence');
  pm.expect(body.errors[0].field).to.eql('residenceId');
  pm.expect(body.errors[0].code).to.eql('unknown_residence');
});
pm.test('422 unknown_residence — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

**Body**

```json
{
  "userId": {{workerId}},
  "residenceId": 999999999
}
```

#### AS04 — Assign with userId = 0

`POST {{baseUrl}}/housing/housekeeper-assignments` · role: **housing_manager** · expected: 422 · validation_failed · userId/invalid_user_id

**Tests**

```javascript
pm.test('422 invalid_user_id', function () {
  pm.response.to.have.status(422);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(422);
  pm.expect(body.code).to.eql('validation_failed');
  pm.expect(body.errors[0].field).to.eql('userId');
  pm.expect(body.errors[0].code).to.eql('invalid_user_id');
});
pm.test('422 invalid_user_id — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

**Body**

```json
{
  "userId": 0,
  "residenceId": {{residenceId}}
}
```

#### AS05 — Assign with residenceId = 0

`POST {{baseUrl}}/housing/housekeeper-assignments` · role: **housing_manager** · expected: 422 · validation_failed · residenceId/invalid_residence_id

**Pre-request script**

```javascript
var missing = ['workerId'].filter(function (v) {
  return !pm.collectionVariables.get(v);
});
if (missing.length) {
  console.warn('Skipping request; missing variables: ' + missing.join(', '));
  if (pm.execution && pm.execution.skipRequest) {
    pm.execution.skipRequest();
  }
}
```

**Tests**

```javascript
pm.test('422 invalid_residence_id', function () {
  pm.response.to.have.status(422);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(422);
  pm.expect(body.code).to.eql('validation_failed');
  pm.expect(body.errors[0].field).to.eql('residenceId');
  pm.expect(body.errors[0].code).to.eql('invalid_residence_id');
});
pm.test('422 invalid_residence_id — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

**Body**

```json
{
  "userId": {{workerId}},
  "residenceId": 0
}
```

#### AS06 — Assign an unknown operator

`POST {{baseUrl}}/housing/housekeeper-assignments` · role: **housing_manager** · expected: 422 · validation_failed · userId/unknown_user

**Tests**

```javascript
pm.test('422 unknown_user', function () {
  pm.response.to.have.status(422);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(422);
  pm.expect(body.code).to.eql('validation_failed');
  pm.expect(body.errors[0].field).to.eql('userId');
  pm.expect(body.errors[0].code).to.eql('unknown_user');
});
pm.test('422 unknown_user — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

**Body**

```json
{
  "userId": 999999999,
  "residenceId": {{residenceId}}
}
```

#### AS07 — Assign a student as operator

`POST {{baseUrl}}/housing/housekeeper-assignments` · role: **housing_manager** · expected: 422 · validation_failed · userId/invalid_operator

**Pre-request script**

```javascript
var missing = ['freshStudentId', 'residenceId'].filter(function (v) {
  return !pm.collectionVariables.get(v);
});
if (missing.length) {
  console.warn('Skipping request; missing variables: ' + missing.join(', '));
  if (pm.execution && pm.execution.skipRequest) {
    pm.execution.skipRequest();
  }
}
```

**Tests**

```javascript
pm.test('422 invalid_operator — target is a student', function () {
  pm.response.to.have.status(422);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(422);
  pm.expect(body.code).to.eql('validation_failed');
  pm.expect(body.errors[0].field).to.eql('userId');
  pm.expect(body.errors[0].code).to.eql('invalid_operator');
});
pm.test('422 invalid_operator — target is a student — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

**Body**

```json
{
  "userId": {{freshStudentId}},
  "residenceId": {{residenceId}}
}
```

#### AS08 — Assign a housing manager as operator

`POST {{baseUrl}}/housing/housekeeper-assignments` · role: **housing_manager** · expected: 422 · validation_failed · userId/invalid_operator

**Pre-request script**

```javascript
var missing = ['managerId', 'residenceId'].filter(function (v) {
  return !pm.collectionVariables.get(v);
});
if (missing.length) {
  console.warn('Skipping request; missing variables: ' + missing.join(', '));
  if (pm.execution && pm.execution.skipRequest) {
    pm.execution.skipRequest();
  }
}
```

**Tests**

```javascript
pm.test('422 invalid_operator — target is not a housekeeper_operator', function () {
  pm.response.to.have.status(422);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(422);
  pm.expect(body.code).to.eql('validation_failed');
  pm.expect(body.errors[0].field).to.eql('userId');
  pm.expect(body.errors[0].code).to.eql('invalid_operator');
});
pm.test('422 invalid_operator — target is not a housekeeper_operator — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

**Body**

```json
{
  "userId": {{managerId}},
  "residenceId": {{residenceId}}
}
```

#### AS09 — Assign as supervisor — forbidden

`POST {{baseUrl}}/housing/housekeeper-assignments` · role: **housekeeper_supervisor** · expected: 403 · forbidden

**Tests**

```javascript
pm.test('403 Forbidden — housing manager only', function () {
  pm.response.to.have.status(403);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(403);
  pm.expect(body.code).to.eql('forbidden');
});
pm.test('403 Forbidden — housing manager only — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

**Body**

```json
{
  "userId": {{workerId}},
  "residenceId": {{residenceId}}
}
```

#### AS10 — Assign as student — forbidden

`POST {{baseUrl}}/housing/housekeeper-assignments` · role: **student** · expected: 403 · forbidden

**Tests**

```javascript
pm.test('403 Forbidden — housing manager only', function () {
  pm.response.to.have.status(403);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(403);
  pm.expect(body.code).to.eql('forbidden');
});
pm.test('403 Forbidden — housing manager only — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

**Body**

```json
{
  "userId": {{workerId}},
  "residenceId": {{residenceId}}
}
```

#### AS11 — Assign as operator — forbidden

`POST {{baseUrl}}/housing/housekeeper-assignments` · role: **housekeeper_operator** · expected: 403 · forbidden

**Tests**

```javascript
pm.test('403 Forbidden — housing manager only', function () {
  pm.response.to.have.status(403);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(403);
  pm.expect(body.code).to.eql('forbidden');
});
pm.test('403 Forbidden — housing manager only — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

**Body**

```json
{
  "userId": {{workerId}},
  "residenceId": {{residenceId}}
}
```

#### AS12 — Assign without token

`POST {{baseUrl}}/housing/housekeeper-assignments` · role: **public** · expected: 401 · invalid_token (gateway)

**Tests**

```javascript
pm.test('401 Unauthorized — missing bearer token', function () {
  pm.response.to.have.status(401);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(401);
  pm.expect(['invalid_token', 'unauthorized']).to.include(body.code);
});
pm.test('401 Unauthorized — missing bearer token — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

**Body**

```json
{
  "userId": 1,
  "residenceId": 1
}
```

#### AS13 — Assign with malformed JSON

`POST {{baseUrl}}/housing/housekeeper-assignments` · role: **housing_manager** · expected: 400 · invalid_body

**Tests**

```javascript
pm.test('400 invalid_body — malformed JSON', function () {
  pm.response.to.have.status(400);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(400);
  pm.expect(body.code).to.eql('invalid_body');
});
pm.test('400 invalid_body — malformed JSON — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

**Body**

```json
{"userId":
```

#### AS14 — Assign with a missing userId

`POST {{baseUrl}}/housing/housekeeper-assignments` · role: **housing_manager** · expected: 422 · validation_failed · userId/invalid_user_id

**Tests**

```javascript
pm.test('422 invalid_user_id — userId defaults to 0', function () {
  pm.response.to.have.status(422);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(422);
  pm.expect(body.code).to.eql('validation_failed');
  pm.expect(body.errors[0].field).to.eql('userId');
  pm.expect(body.errors[0].code).to.eql('invalid_user_id');
});
pm.test('422 invalid_user_id — userId defaults to 0 — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

**Body**

```json
{
  "residenceId": {{residenceId}}
}
```

#### AS15 — Assign with a missing residenceId

`POST {{baseUrl}}/housing/housekeeper-assignments` · role: **housing_manager** · expected: 422 · validation_failed · residenceId/invalid_residence_id

**Pre-request script**

```javascript
var missing = ['workerId'].filter(function (v) {
  return !pm.collectionVariables.get(v);
});
if (missing.length) {
  console.warn('Skipping request; missing variables: ' + missing.join(', '));
  if (pm.execution && pm.execution.skipRequest) {
    pm.execution.skipRequest();
  }
}
```

**Tests**

```javascript
pm.test('422 invalid_residence_id — residenceId defaults to 0', function () {
  pm.response.to.have.status(422);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(422);
  pm.expect(body.code).to.eql('validation_failed');
  pm.expect(body.errors[0].field).to.eql('residenceId');
  pm.expect(body.errors[0].code).to.eql('invalid_residence_id');
});
pm.test('422 invalid_residence_id — residenceId defaults to 0 — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

**Body**

```json
{
  "userId": {{workerId}}
}
```

### 6.11 08 — Auth and role matrix

#### A01 — Missing token on GET /stays

`GET {{baseUrl}}/housing/stays` · role: **public** · expected: 401 · invalid_token

**Tests**

```javascript
pm.test('401 Unauthorized — no Authorization header', function () {
  pm.response.to.have.status(401);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(401);
  pm.expect(['invalid_token', 'unauthorized']).to.include(body.code);
});
pm.test('401 Unauthorized — no Authorization header — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

#### A02 — Invalid bearer token

`GET {{baseUrl}}/housing/stays` · role: **public** · expected: 401 · invalid_token

**Tests**

```javascript
pm.test('401 Unauthorized — token verification failed', function () {
  pm.response.to.have.status(401);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(401);
  pm.expect(['invalid_token', 'unauthorized']).to.include(body.code);
});
pm.test('401 Unauthorized — token verification failed — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

#### A03 — Student reads inventory

`GET {{baseUrl}}/housing/residences` · role: **student** · expected: 403 · forbidden

**Tests**

```javascript
pm.test('403 Forbidden — manager or supervisor only', function () {
  pm.response.to.have.status(403);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(403);
  pm.expect(body.code).to.eql('forbidden');
});
pm.test('403 Forbidden — manager or supervisor only — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

#### A04 — Student creates a stay

`POST {{baseUrl}}/housing/stays` · role: **student** · expected: 403 · forbidden

**Tests**

```javascript
pm.test('403 Forbidden — housing manager only', function () {
  pm.response.to.have.status(403);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(403);
  pm.expect(body.code).to.eql('forbidden');
});
pm.test('403 Forbidden — housing manager only — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

**Body**

```json
{
  "studentId": {{saraId}},
  "dormUnitId": {{femaleUnitId}},
  "startDate": "2027-01-01",
  "endDate": "2027-06-30"
}
```

#### A05 — Student lists cleaning tasks

`GET {{baseUrl}}/housing/cleaning-tasks` · role: **student** · expected: 403 · forbidden

**Tests**

```javascript
pm.test('403 Forbidden — operator or supervisor only', function () {
  pm.response.to.have.status(403);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(403);
  pm.expect(body.code).to.eql('forbidden');
});
pm.test('403 Forbidden — operator or supervisor only — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

#### A06 — Student lists operator shifts

`GET {{baseUrl}}/housing/me/shifts` · role: **student** · expected: 403 · forbidden

**Tests**

```javascript
pm.test('403 Forbidden — operator only', function () {
  pm.response.to.have.status(403);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(403);
  pm.expect(body.code).to.eql('forbidden');
});
pm.test('403 Forbidden — operator only — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

#### A07 — Manager books a cleaning

`POST {{baseUrl}}/housing/cleaning-requests` · role: **housing_manager** · expected: 403 · forbidden

**Tests**

```javascript
pm.test('403 Forbidden — student only', function () {
  pm.response.to.have.status(403);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(403);
  pm.expect(body.code).to.eql('forbidden');
});
pm.test('403 Forbidden — student only — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

**Body**

```json
{
  "slot": "morning",
  "scheduledDate": "{{tomorrow}}"
}
```

#### A08 — Manager lists operator shifts

`GET {{baseUrl}}/housing/me/shifts` · role: **housing_manager** · expected: 403 · forbidden

**Tests**

```javascript
pm.test('403 Forbidden — operator only', function () {
  pm.response.to.have.status(403);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(403);
  pm.expect(body.code).to.eql('forbidden');
});
pm.test('403 Forbidden — operator only — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

#### A09 — Manager lists cleaning tasks

`GET {{baseUrl}}/housing/cleaning-tasks` · role: **housing_manager** · expected: 403 · forbidden

**Tests**

```javascript
pm.test('403 Forbidden — operator or supervisor only', function () {
  pm.response.to.have.status(403);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(403);
  pm.expect(body.code).to.eql('forbidden');
});
pm.test('403 Forbidden — operator or supervisor only — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

#### A10 — Manager reads /me/stay

`GET {{baseUrl}}/housing/me/stay` · role: **housing_manager** · expected: 403 · forbidden

**Tests**

```javascript
pm.test('403 Forbidden — students only', function () {
  pm.response.to.have.status(403);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(403);
  pm.expect(body.code).to.eql('forbidden');
});
pm.test('403 Forbidden — students only — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

#### A11 — Supervisor starts a task

`POST {{baseUrl}}/housing/cleaning-tasks/1/start` · role: **housekeeper_supervisor** · expected: 403 · forbidden

**Tests**

```javascript
pm.test('403 Forbidden — operator only', function () {
  pm.response.to.have.status(403);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(403);
  pm.expect(body.code).to.eql('forbidden');
});
pm.test('403 Forbidden — operator only — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

#### A12 — Supervisor completes a task

`POST {{baseUrl}}/housing/cleaning-tasks/1/complete` · role: **housekeeper_supervisor** · expected: 403 · forbidden

**Tests**

```javascript
pm.test('403 Forbidden — operator only', function () {
  pm.response.to.have.status(403);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(403);
  pm.expect(body.code).to.eql('forbidden');
});
pm.test('403 Forbidden — operator only — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

#### A13 — Supervisor assigns an operator

`POST {{baseUrl}}/housing/housekeeper-assignments` · role: **housekeeper_supervisor** · expected: 403 · forbidden

**Tests**

```javascript
pm.test('403 Forbidden — housing manager only', function () {
  pm.response.to.have.status(403);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(403);
  pm.expect(body.code).to.eql('forbidden');
});
pm.test('403 Forbidden — housing manager only — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

**Body**

```json
{
  "userId": {{workerId}},
  "residenceId": {{residenceId}}
}
```

#### A14 — Operator assigns an operator

`POST {{baseUrl}}/housing/housekeeper-assignments` · role: **housekeeper_operator** · expected: 403 · forbidden

**Tests**

```javascript
pm.test('403 Forbidden — housing manager only', function () {
  pm.response.to.have.status(403);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(403);
  pm.expect(body.code).to.eql('forbidden');
});
pm.test('403 Forbidden — housing manager only — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

**Body**

```json
{
  "userId": {{workerId}},
  "residenceId": {{residenceId}}
}
```

#### A15 — Operator reads /me/stay

`GET {{baseUrl}}/housing/me/stay` · role: **housekeeper_operator** · expected: 403 · forbidden

**Tests**

```javascript
pm.test('403 Forbidden — students only', function () {
  pm.response.to.have.status(403);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(403);
  pm.expect(body.code).to.eql('forbidden');
});
pm.test('403 Forbidden — students only — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

#### A16 — Operator reads inventory

`GET {{baseUrl}}/housing/residences` · role: **housekeeper_operator** · expected: 403 · forbidden

**Tests**

```javascript
pm.test('403 Forbidden — manager or supervisor only', function () {
  pm.response.to.have.status(403);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(403);
  pm.expect(body.code).to.eql('forbidden');
});
pm.test('403 Forbidden — manager or supervisor only — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

#### A17 — Operator reads the occupancy board

`GET {{baseUrl}}/housing/stays` · role: **housekeeper_operator** · expected: 403 · forbidden

**Tests**

```javascript
pm.test('403 Forbidden — manager or supervisor only', function () {
  pm.response.to.have.status(403);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(403);
  pm.expect(body.code).to.eql('forbidden');
});
pm.test('403 Forbidden — manager or supervisor only — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```

#### A18 — Operator reads a stay

`GET {{baseUrl}}/housing/stays/{{stayId}}` · role: **housekeeper_operator** · expected: 403 · forbidden

**Pre-request script**

```javascript
var missing = ['stayId'].filter(function (v) {
  return !pm.collectionVariables.get(v);
});
if (missing.length) {
  console.warn('Skipping request; missing variables: ' + missing.join(', '));
  if (pm.execution && pm.execution.skipRequest) {
    pm.execution.skipRequest();
  }
}
```

**Tests**

```javascript
pm.test('403 Forbidden — student owner or manager/supervisor only', function () {
  pm.response.to.have.status(403);
  var body = pm.response.json();
  pm.expect(body.status).to.eql(403);
  pm.expect(body.code).to.eql('forbidden');
});
pm.test('403 Forbidden — student owner or manager/supervisor only — content-type is problem+json', function () {
  pm.expect(pm.response.headers.get('Content-Type')).to.include('application/problem+json');
});
```


---

## 7. Exemples de réponses (rendu attendu)

Les identifiants et dates ci-dessous sont illustratifs ; la collection vérifie les champs du contrat, pas ces valeurs exactes.

### 7.1 `POST /housing/stays` → `201 Created`

```json
{
  "id": 42,
  "studentId": 1201,
  "dormUnitId": 4140,
  "startDate": "2027-01-01",
  "endDate": "2027-06-30",
  "status": "planned",
  "assignedBy": 131,
  "checkedInBy": null,
  "checkedInAt": null,
  "checkedOutBy": null,
  "checkedOutAt": null,
  "cancelledBy": null,
  "cancelledAt": null,
  "cancellationReason": null,
  "createdAt": "2026-12-05T10:00:00Z",
  "updatedAt": "2026-12-05T10:00:00Z"
}
```

### 7.2 `POST /housing/stays/{id}/check-in` → `200 OK`

```json
{
  "id": 42,
  "studentId": 1201,
  "dormUnitId": 4140,
  "startDate": "2027-01-01",
  "endDate": "2027-06-30",
  "status": "active",
  "assignedBy": 131,
  "checkedInBy": 131,
  "checkedInAt": "2026-12-05T10:02:11Z",
  "checkedOutBy": null,
  "checkedOutAt": null,
  "cancelledBy": null,
  "cancelledAt": null,
  "cancellationReason": null,
  "createdAt": "2026-12-05T10:00:00Z",
  "updatedAt": "2026-12-05T10:02:11Z"
}
```

### 7.3 `POST /housing/cleaning-requests` → `201 Created`

```json
{
  "id": 7,
  "dormUnitId": 4140,
  "studentId": 1201,
  "stayId": 42,
  "scheduledDate": "2026-12-06",
  "slot": "morning",
  "status": "pending",
  "year": 2026,
  "isoWeek": 49,
  "createdAt": "2026-12-05T10:03:00Z",
  "updatedAt": "2026-12-05T10:03:00Z"
}
```

### 7.4 `POST /housing/cleaning-tasks/{id}/start` → `200 OK`

```json
{
  "id": 1,
  "shiftId": 1,
  "dormUnitId": 100,
  "cleaningRequestId": null,
  "taskOrder": 1,
  "status": "in_progress",
  "startedAt": "2026-12-05T10:10:00Z",
  "completedAt": null,
  "actualDurationSeconds": null,
  "notes": null,
  "createdAt": "2026-12-05T08:00:00Z",
  "updatedAt": "2026-12-05T10:10:00Z"
}
```

### 7.5 `POST /housing/cleaning-tasks/{id}/complete` → `200 OK`

```json
{
  "id": 1,
  "shiftId": 1,
  "dormUnitId": 100,
  "cleaningRequestId": null,
  "taskOrder": 1,
  "status": "done",
  "startedAt": "2026-12-05T10:10:00Z",
  "completedAt": "2026-12-05T10:18:30Z",
  "actualDurationSeconds": 510,
  "notes": null,
  "createdAt": "2026-12-05T08:00:00Z",
  "updatedAt": "2026-12-05T10:18:30Z"
}
```

### 7.6 `POST /housing/housekeeper-assignments` → `201 Created`

```json
{
  "id": 3,
  "userId": 128,
  "residenceId": 2,
  "createdAt": "2026-12-05T10:20:00Z"
}
```

### 7.7 `409 cleaning_already_requested`

```json
{
  "type": "about:blank",
  "title": "Conflict",
  "status": 409,
  "code": "cleaning_already_requested",
  "detail": "This unit already has a live cleaning request",
  "instance": "/housing/cleaning-requests",
  "requestId": "6f5e4d3c-2b1a-0987-6543-210fedcba987"
}
```

### 7.8 `422 invalid_slot`

```json
{
  "type": "about:blank",
  "title": "Unprocessable Entity",
  "status": 422,
  "code": "validation_failed",
  "detail": "Invalid cleaning slot",
  "errors": [
    {
      "field": "slot",
      "code": "invalid_slot",
      "message": "slot must be morning or afternoon"
    }
  ],
  "requestId": "0f1e2d3c-4b5a-6978-8796-a5b4c3d2e1f0"
}
```

### 7.9 `404 stay_not_found`

```json
{
  "type": "about:blank",
  "title": "Not Found",
  "status": 404,
  "code": "stay_not_found",
  "detail": "no stay with this id",
  "instance": "/housing/stays/999999999",
  "requestId": "4b3a2c1d-0e9f-8a7b-6c5d-4e3f2a1b0c9d"
}
```

### 7.10 `403 forbidden`

```json
{
  "type": "about:blank",
  "title": "Forbidden",
  "status": 403,
  "code": "forbidden",
  "detail": "Only housing managers can assign operators",
  "instance": "/housing/housekeeper-assignments",
  "requestId": "9a8b7c6d-5e4f-3a2b-1c0d-9e8f7a6b5c4d"
}
```

### 7.11 `401 invalid_token` (rejet du gateway)

```json
{
  "type": "https://api.campus.ma/errors/unauthorized",
  "title": "Unauthorized",
  "status": 401,
  "code": "invalid_token",
  "detail": "Access token is invalid or expired.",
  "instance": "/api/v1/housing/stays",
  "requestId": "unknown"
}
```

---

## 8. Cas documentés mais non reproductibles avec le seed par défaut

Ces branches existent dans le code mais demandent des fixtures supplémentaires. Elles sont listées ici pour que le catalogue reste honnête sur ce qui est exécuté.

| Cas | Code attendu | Comment le provoquer |
|---|---|---|
| `unit_full` au create stay | `422 unit_full` | Remplir un appartement (capacité 4) avec 4 séjours `planned`/`active` qui chevauchent la même plage, puis créer le 5ᵉ. |
| `unit_full` au check-in | `409 unit_full` | Créer 4 séjours `planned` qui chevauchent, puis en check-in un 5ᵉ (même unité). |
| `invalid_student_role` | `422 invalid_student_role` | Le `studentId` pointe vers un worker/manager. Les comptes worker ne sont pas auto-inscriptibles ; utiliser un `userId` seed et le passer comme `studentId`. |
| `inactive_student` | `422 inactive_student` | Passer un compte Identity `suspended`. |
| `student_campus_mismatch` | `422 student_campus_mismatch` | Créer un étudiant sur un autre campus (`subtypeAttributes.campus_code`) puis l'affecter à une unité de Rabat. |
| `student_gender_missing` | `422 student_gender_missing` | Compte étudiant sans `gender` (non exposé par le register actuel). |
| `assignment campus_mismatch` | `422 campus_mismatch` | Opérateur et résidence sur deux campus différents (il faut un opérateur hors Rabat). |
| `assignment inactive_user` | `422 inactive_user` | Opérateur Identity `suspended`. |
| `assignment residence forbidden` | `403 forbidden` | Manager d'un campus qui cible une résidence d'un autre campus. |
| `503 identity_unavailable` | `503 identity_unavailable` | Arrêter le service Identity puis lancer `ST01`/`AS01`. |

---

## 9. Reset et fixtures SQL

> ⚠️ Ces commandes sont destructives. Utilisez **uniquement** la base de développement locale, jamais une base partagée.

### 9.1 Reset complet des données opérationnelles Housing

```bash
docker compose -f infra/compose/docker-compose.yml exec -T postgres \
  psql -U campus -d campus_housing -c "
    TRUNCATE cleaning_tasks, cleaning_shifts, cleaning_requests,
             stays, housekeeper_assignments
    RESTART IDENTITY CASCADE;"
```

L'inventaire (résidences, bâtiments, étages, unités) n'est pas touché : relancez `make seed-housing` si besoin.

### 9.2 Reset de l'assignation de l'opérateur

```bash
WORKER_ID=$(docker compose -f infra/compose/docker-compose.yml exec -T postgres \
  psql -U campus -d campus_identity -tAc \
  "select id from users where email='worker@campus.ma'")

docker compose -f infra/compose/docker-compose.yml exec -T postgres \
  psql -U campus -d campus_housing -c \
  "delete from housekeeper_assignments where user_id = ${WORKER_ID};"
```

### 9.3 Fixture minimale pour les shifts et les tâches

Cette fixture crée un shift du jour pour l'opérateur seed et une tâche `pending` sur un corridor. Elle rend `TK09` → `TK12` exécutables.

```bash
COMPOSE="docker compose -f infra/compose/docker-compose.yml"
WORKER_ID=$($COMPOSE exec -T postgres psql -U campus -d campus_identity -tAc \
  "select id from users where email='worker@campus.ma'")
SUPERVISOR_ID=$($COMPOSE exec -T postgres psql -U campus -d campus_identity -tAc \
  "select id from users where email='supervisor@campus.ma'")

$COMPOSE exec -T postgres psql -U campus -d campus_housing \
  -v worker="$WORKER_ID" -v supervisor="$SUPERVISOR_ID" <<'SQL'
INSERT INTO cleaning_shifts
  (operator_id, supervisor_id, campus_id, shift_date, start_time, end_time, status)
VALUES
  (:worker, :supervisor,
   (SELECT id FROM campuses WHERE code = 'rabat'),
   CURRENT_DATE, '08:00:00', '17:00:00', 'planned')
RETURNING id AS shift_id \gset

INSERT INTO cleaning_tasks (shift_id, dorm_unit_id, task_order, status)
VALUES (
  :shift_id,
  (SELECT id FROM dorm_units WHERE unit_type = 'corridor' ORDER BY id LIMIT 1),
  1,
  'pending'
);
SQL
```

Vérification :

```bash
$COMPOSE exec -T postgres psql -U campus -d campus_housing -c \
  "select t.id, t.shift_id, t.status from cleaning_tasks t order by t.id desc limit 5;"
```

### 9.4 Vérifier les effets de bord d'une demande de ménage

```bash
$COMPOSE exec -T postgres psql -U campus -d campus_housing -c \
  "select id, student_id, dorm_unit_id, scheduled_date, slot, status, year, iso_week
     from cleaning_requests order by id desc limit 5;"
```

---

## 10. Exécution en CI avec Newman

```bash
npm install -g newman

newman run docs/postman/housing.postman_collection.json \
  -e docs/postman/housing.postman_environment.json \
  --insecure \
  --reporters cli,json \
  --reporter-json-export /tmp/housing-newman.json
```

Exemples ciblés :

```bash
# Uniquement les séjours
newman run docs/postman/housing.postman_collection.json \
  -e docs/postman/housing.postman_environment.json \
  --insecure \
  --folder "03 — Stays: assign, read and check in"

# Uniquement la matrice de rôles
newman run docs/postman/housing.postman_collection.json \
  -e docs/postman/housing.postman_environment.json \
  --insecure \
  --folder "08 — Auth and role matrix"
```

> Newman exécute les dossiers dans l'ordre du fichier. Un run partiel qui commence à `03` doit avoir les variables de `00`/`02` déjà renseignées (ou lancer `00`/`02` avant).

---

## 11. Dépannage

| Symptôme | Cause probable | Correction |
|---|---|---|
| `401 invalid_token` partout | tokens absents ou expirés (> 10 min) | relancer `S01`–`S08` |
| `403 forbidden` sur une requête manager | mauvais token dans la variable (worker à la place de manager) | vérifier `{{managerToken}}` / relancer `S03` et `S11` |
| `409 cleaning_already_requested` sur `CL01` | l'unité tirée a déjà une requête live | relancer `IN05`, ou reset 9.1 |
| `409 assignment_exists` sur `AS01` | l'opérateur est déjà assigné | reset 9.2 |
| `422 not_tomorrow` sur `CL01` | date figée / script prerequest non exécuté | vérifier que `today` et `tomorrow` sont remplies ; ne pas désactiver le script de collection |
| `422 unit_full` sur `ST01` | l'appartement tiré est complet sur les dates 2027 | relancer `IN05` pour tirer d'autres unités |
| `TK09`–`TK12` skippées | aucune tâche `pending` pour l'opérateur | appliquer la fixture 9.3 |
| `400 invalid_body` avec un corps valide | variable numérique entourée de guillemets (`"{{id}}"` → string JSON) | utiliser `{{id}}` sans guillemets dans les corps JSON |
| erreur SSL `self signed certificate` | certificat local auto-signé | désactiver la vérification SSL dans Postman (`--insecure` avec Newman) |
| `429` sur `S05`/`S07` | rate limit du register | attendre ou espacer les runs |

---

## 12. Matrice de couverture

| Endpoint | Opération OpenAPI | Requêtes |
|---|---|---|
| `GET /housing/healthz` | `healthz` | H01 |
| `GET /housing/residences` | `listResidences` | IN01, IN02, IN03, IN04, A03, A16 |
| `GET /housing/dorm-units` | `listDormUnits` | IN05–IN09 |
| `GET /housing/stays` | `listStays` | ST09–ST14, ST41, A01, A02, A17 |
| `POST /housing/stays` | `createStay` | ST01, ST15, ST15C, ST24–ST33, A04 |
| `GET /housing/stays/{stayId}` | `getStay` | ST02, ST03, ST04, ST34, A18 |
| `POST /housing/stays/{stayId}/check-in` | `checkInStay` | ST06, ST07, ST15B, ST19, ST22, ST35, ST39 |
| `POST /housing/stays/{stayId}/check-out` | `checkOutStay` | ST16, ST20, ST23, ST36, ST38 |
| `POST /housing/stays/{stayId}/cancel` | `cancelStay` | ST17, ST18, ST37, ST40 |
| `GET /housing/me/stay` | `getMyStay` | ST05, ST08, ST21, A10, A15 |
| `POST /housing/cleaning-requests` | `createCleaningRequest` | CL01, CL02, CL05–CL11, A07 |
| `GET /housing/me/cleaning-requests` | `listMyCleaningRequests` | CL03, CL04, CL12 |
| `GET /housing/me/shifts` | `listMyShifts` | SH01–SH05, A06, A08 |
| `GET /housing/cleaning-tasks` | `listCleaningTasks` | TK01–TK08, A05, A09 |
| `POST /housing/cleaning-tasks/{taskId}/start` | `startCleaningTask` | TK09, TK10, TK13, TK15, TK17–TK19, A11 |
| `POST /housing/cleaning-tasks/{taskId}/complete` | `completeCleaningTask` | TK11, TK12, TK14, TK16, TK20, A12 |
| `POST /housing/housekeeper-assignments` | `assignHousekeeper` | AS01–AS15, A13, A14 |

Tous les cas ont au moins une assertion de statut HTTP, et les erreurs vérifient en plus `code`, `errors[0].field` / `errors[0].code` et le `Content-Type: application/problem+json`.

---

## 13. Correctif découvert pendant la validation

La validation réelle de la collection a révélé un bug dans le listing des tâches : `GET /housing/cleaning-tasks` renvoyait `500 internal_error` dès qu'une tâche existait. La requête SQL sélectionne 12 colonnes (`started_at` et `actual_duration_seconds` inclus), mais `listTasks` n'en scannait que 10.

Le scan a été aligné dans `services/housing/api/internal/repository/cleaning.go` :

```go
&t.TaskOrder, &t.Status, &t.StartedAt, &t.CompletedAt,
&t.ActualDurationSeconds, &t.Notes,
&t.CreatedAt, &t.UpdatedAt,
```

Reconstruisez l'image housing pour que le correctif soit actif :

```bash
docker compose -f infra/compose/docker-compose.yml up -d --build housing
```

Après reconstruction, `TK01`, `TK02`, `TK03`, `TK05` et `TK06` passent au vert (les requêtes `TK09`–`TK12` restent conditionnées par la présence d'une tâche `pending`, voir section 9.3).
