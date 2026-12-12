# Housing — Procédure de test des endpoints cleaning/assignment

> **Mise à jour 2026-12-08.** Le domaine a évolué depuis la rédaction initiale :
>
> - la création d’une demande est ouverte uniquement entre **20:00 et 23:59**
>   locales ; hors fenêtre → `422 outside_booking_window` ;
> - la règle est une **fenêtre glissante de 7 jours** (`last_cleaned_at`), plus
>   une seule requête live par unité ;
> - les demandes restent `pending` jusqu’au **cutoff 07:00**, puis passent à
>   `scheduled` ou `rejected` ;
> - `rejectionReason`, `rejectedAt`, `rejectedBy` sont exposés ;
> - nouvelles vues : `GET /housing/cleaning-requests`, `GET /housing/shifts`,
>   `GET /housing/housekeeper-assignments`,
>   `DELETE /housing/housekeeper-assignments/{id}` ;
> - nouveau `POST /housing/cleaning-tasks/{taskId}/skip` ;
> - pas d’annulation de cleaning request côté étudiant.
>
> Pour tester `POST /cleaning-requests`, exécutez la procédure entre **20:00 et
> 23:59**, ou utilisez une horloge simulée dans les tests unitaires.
>
> Un scénario automatisé existe aussi :
> `tools/e2e/cleaning.sh` ou `make e2e-housing`. Voir
> `tools/e2e/README.md`.

Cette procédure teste les endpoints cleaning/assignment du ticket SCRUM-150 via la stack complète :

```text
curl → nginx (HTTPS) → api-gateway → housing → service → repository → PostgreSQL
```

Toutes les commandes se lancent depuis la racine du repo.

> Le gateway publie un port hôte aléatoire (`- ":8080"`). On passe donc par nginx en HTTPS : `https://localhost/api/v1`. Le certificat est auto-signé, d'où `curl -k`.

---

## 1. Préparer la stack

```zsh
make up
make seed-identity
make seed-housing
bash services/housing/api/scripts/dev_seed.sh
```

`dev_seed.sh` crée les fixtures opérationnelles :

- stay actif pour sara dans R2 (`2A2-1`) ;
- deux shifts pour aujourd'hui ;
- trois tâches ;
- aucune assignation.

Pour repartir de zéro entre deux runs :

```zsh
bash services/housing/api/scripts/dev_seed.sh
```

---

## 2. Variables, tokens et IDs

### Tokens

```zsh
API=https://localhost/api/v1

login() {
  curl -sk -X POST "$API/identity/auth/login" \
    -H 'Content-Type: application/json' \
    -d "{\"email\":\"$1\",\"password\":\"$2\"}" \
    | python3 -c 'import sys,json; print(json.load(sys.stdin)["accessToken"])'
}

STUDENT_TOKEN=$(login sara.benali@campus.ma 'Sara@benali1234')
WORKER_TOKEN=$(login worker@campus.ma 'Worker@123456')
MANAGER_TOKEN=$(login manager@campus.ma 'Manager@123456')
SUPERVISOR_TOKEN=$(login supervisor@campus.ma 'Supervisor@123456')

echo "student=${#STUDENT_TOKEN} worker=${#WORKER_TOKEN} manager=${#MANAGER_TOKEN} supervisor=${#SUPERVISOR_TOKEN}"
```

Attendu : quatre longueurs non nulles (environ 700+).

Si un token est vide, vérifier :

```zsh
docker compose -f infra/compose/docker-compose.yml ps
make seed-identity
```

### IDs dynamiques

```zsh
psql_identity() { docker compose -f infra/compose/docker-compose.yml exec -T postgres psql -U campus -d campus_identity -tAc "$1"; }
psql_housing()  { docker compose -f infra/compose/docker-compose.yml exec -T postgres psql -U campus -d campus_housing  -tAc "$1"; }

WORKER_ID=$(psql_identity "select id from users where email='worker@campus.ma'")
RESIDENCE_ID=$(psql_housing "select id from residences where code='2'")
TASK1_ID=$(psql_housing "select t.id from cleaning_tasks t join cleaning_shifts s on s.id=t.shift_id where s.operator_id=$WORKER_ID and t.task_order=1 and t.status='pending' order by t.id limit 1")
TASK3_ID=$(psql_housing "select t.id from cleaning_tasks t join cleaning_shifts s on s.id=t.shift_id where s.operator_id=99 and t.task_order=1 and t.status='pending' order by t.id limit 1")

TODAY=$(date +%F)
TOMORROW=$(date -d '+1 day' +%F)

echo "worker=$WORKER_ID residence=$RESIDENCE_ID task1=$TASK1_ID task3=$TASK3_ID"
```

Si `TASK1_ID` est vide, relancer `dev_seed.sh`.

---

## 3. Les endpoints

> **Fenêtre obligatoire.** `POST /housing/cleaning-requests` n’est accepté
> qu’entre **20:00 et 23:59** locales. Hors fenêtre : `422
> outside_booking_window`. Pour tester en dehors de cette plage, utilisez les
> tests unitaires à horloge injectée.

### 3.1 `POST /housing/cleaning-requests`

Rôle : `student`.

```zsh
curl -sk -i -X POST "$API/housing/cleaning-requests" \
  -H "Authorization: Bearer $STUDENT_TOKEN" \
  -H 'Content-Type: application/json' \
  -d "{\"slot\":\"morning\",\"scheduledDate\":\"$TOMORROW\"}"
```

Succès : `201`

```json
{
  "id": 1,
  "dormUnitId": 100,
  "studentId": 127,
  "stayId": 1,
  "scheduledDate": "2026-11-30",
  "slot": "morning",
  "status": "pending",
  "rejectionReason": null,
  "rejectedAt": null,
  "rejectedBy": null,
  "year": 2026,
  "isoWeek": 49,
  "createdAt": "2026-11-29T22:58:31Z",
  "updatedAt": "2026-11-29T22:58:31Z"
}
```

Notes :

- `dormUnitId` et `stayId` viennent du stay actif, jamais du body.
- `status=pending` jusqu’au cutoff 07:00.
- `year` + `isoWeek` sont calculés depuis `scheduledDate` (reporting).
- `scheduledDate` doit être exactement demain.
- La création doit avoir lieu entre 20:00 et 23:59 locales.

Erreurs :

```text
# hors fenêtre
422 validation_failed
errors: [{field: "scheduledDate", code: "outside_booking_window"}]

# l’unité a déjà une requête live (pending/scheduled)
409 cleaning_already_requested

# unité nettoyée il y a moins de 7 jours
409 cleaning_too_soon

# slot invalide
422 validation_failed
errors: [{field: "slot", code: "invalid_slot"}]

# date ≠ demain
422 validation_failed
errors: [{field: "scheduledDate", code: "not_tomorrow"}]

# dimanche
422 validation_failed
errors: [{field: "scheduledDate", code: "sunday_no_living"}]

# pas de stay actif
422 no_active_stay
errors: [{field: "stay", code: "no_active_stay"}]

# mauvais rôle
403 forbidden

# pas de token
401 unauthorized
```

---

### 3.2 `GET /housing/me/cleaning-requests`

Rôle : `student`.

```zsh
curl -sk -i "$API/housing/me/cleaning-requests" \
  -H "Authorization: Bearer $STUDENT_TOKEN"
```

Succès : `200`

```json
[
  {
    "id": 1,
    "dormUnitId": 100,
    "studentId": 127,
    "stayId": 1,
    "scheduledDate": "2026-11-30",
    "slot": "morning",
    "status": "pending",
    "year": 2026,
    "isoWeek": 49
  }
]
```

Sans demande : `[]`.

Le `student_id` vient du JWT : impossible de voir les demandes d'un autre étudiant.

Erreurs : `401`, `403`.

---

### 3.3 `GET /housing/me/shifts?date=...`

Rôle : `housekeeper_operator`.

```zsh
curl -sk -i "$API/housing/me/shifts?date=$TODAY" \
  -H "Authorization: Bearer $WORKER_TOKEN"
```

Succès : `200`

```json
[
  {
    "id": 1,
    "operatorId": 128,
    "supervisorId": 131,
    "campusId": 1,
    "shiftDate": "2026-11-29",
    "startTime": "08:00:00",
    "endTime": "17:00:00",
    "status": "planned",
    "createdAt": "...",
    "updatedAt": "..."
  }
]
```

Sans `?date=`, la date par défaut est aujourd'hui dans `Africa/Casablanca`.

Erreurs :

```text
student -> 403 forbidden
sans token -> 401
```

---

### 3.4 `GET /housing/cleaning-tasks`

Rôles : `housekeeper_operator` ou `housekeeper_supervisor`.

#### Opérateur

```zsh
curl -sk -i "$API/housing/cleaning-tasks" \
  -H "Authorization: Bearer $WORKER_TOKEN"
```

`200` : uniquement les tâches de ses shifts.

La réponse embarque la localisation de l'unité (`dormUnitCode`, `dormUnitType`,
`residenceName`, `buildingCode`, `floorNumber`) : un opérateur n'a pas besoin
d'appeler `/housing/dorm-units` (qui lui renvoie `403`) pour savoir où aller.

```json
[
  {
    "id": 1,
    "shiftId": 1,
    "dormUnitId": 100,
    "dormUnitCode": "1A0-1",
    "dormUnitType": "room",
    "residenceName": "R1",
    "buildingCode": "A",
    "floorNumber": 0,
    "cleaningRequestId": null,
    "taskOrder": 1,
    "status": "pending",
    "completedAt": null,
    "notes": null
  },
  {
    "id": 2,
    "shiftId": 1,
    "dormUnitId": 101,
    "dormUnitCode": "1A0-CORR",
    "dormUnitType": "corridor",
    "residenceName": "R1",
    "buildingCode": "A",
    "floorNumber": 0,
    "cleaningRequestId": null,
    "taskOrder": 2,
    "status": "in_progress",
    "completedAt": null,
    "notes": null
  }
]
```

#### Superviseur

```zsh
curl -sk -i "$API/housing/cleaning-tasks" \
  -H "Authorization: Bearer $SUPERVISOR_TOKEN"
```

`200` : toutes les tâches de son campus.

#### Filtres

```zsh
# par statut
curl -sk -i "$API/housing/cleaning-tasks?status=pending" \
  -H "Authorization: Bearer $WORKER_TOKEN"

# par shift
curl -sk -i "$API/housing/cleaning-tasks?shiftId=$TASK1_ID" \
  -H "Authorization: Bearer $WORKER_TOKEN"

# par unité
curl -sk -i "$API/housing/cleaning-tasks?dormUnitId=100" \
  -H "Authorization: Bearer $WORKER_TOKEN"
```

Cross-operator : un opérateur qui passe le `shiftId` d'un autre opérateur reçoit :

```text
200 []
```

Statut invalide :

```text
422 validation_failed
errors: [{field: "status", code: "invalid_status"}]
```

Student : `403`.

---

### 3.5 `POST /housing/cleaning-tasks/{taskId}/start`

Rôle : `housekeeper_operator`.

```zsh
curl -sk -i -X POST "$API/housing/cleaning-tasks/$TASK1_ID/start" \
  -H "Authorization: Bearer $WORKER_TOKEN"
```

Succès : `200`

```json
{
  "id": 1,
  "shiftId": 1,
  "dormUnitId": 100,
  "status": "in_progress",
  "completedAt": null,
  "taskOrder": 1
}
```

Erreurs :

```text
# déjà in_progress
409 invalid_task_transition

# tâche inexistante ou appartenant à un autre opérateur
404 task_not_found

# mauvais rôle
403 forbidden
```

---

### 3.6 `POST /housing/cleaning-tasks/{taskId}/complete`

Rôle : `housekeeper_operator`.

```zsh
curl -sk -i -X POST "$API/housing/cleaning-tasks/$TASK1_ID/complete" \
  -H "Authorization: Bearer $WORKER_TOKEN"
```

Succès : `200`

```json
{
  "id": 1,
  "status": "done",
  "completedAt": "2026-11-29T22:58:31Z",
  "taskOrder": 1
}
```

Erreurs :

```text
# tâche encore pending
409 invalid_task_transition

# déjà done
409 invalid_task_transition

# tâche d'un autre opérateur
404 task_not_found
```

---

### 3.7 `POST /housing/housekeeper-assignments`

Rôle : `housing_manager`.

```zsh
curl -sk -i -X POST "$API/housing/housekeeper-assignments" \
  -H "Authorization: Bearer $MANAGER_TOKEN" \
  -H 'Content-Type: application/json' \
  -d "{\"userId\":$WORKER_ID,\"residenceId\":$RESIDENCE_ID}"
```

Succès : `201`

```json
{
  "id": 1,
  "userId": 128,
  "residenceId": 2,
  "createdAt": "..."
}
```

Erreurs :

```text
# même userId deux fois
409 assignment_exists

# résidence inconnue
422 unknown_residence
errors: [{field: "residenceId", code: "unknown_residence"}]

# userId ou residenceId <= 0
422 validation_failed
errors: [{field: "userId", code: "invalid_user_id"}]

# mauvais rôle
403 forbidden
```

---

## 4. Séquence complète conseillée

```zsh
bash services/housing/api/scripts/dev_seed.sh

# 1. create -> 201
curl -sk -i -X POST "$API/housing/cleaning-requests" \
  -H "Authorization: Bearer $STUDENT_TOKEN" \
  -H 'Content-Type: application/json' \
  -d "{\"slot\":\"morning\",\"scheduledDate\":\"$TOMORROW\"}"

# 2. duplicate create -> 409
curl -sk -i -X POST "$API/housing/cleaning-requests" \
  -H "Authorization: Bearer $STUDENT_TOKEN" \
  -H 'Content-Type: application/json' \
  -d "{\"slot\":\"afternoon\",\"scheduledDate\":\"$TOMORROW\"}"

# 3. list my requests -> 200
curl -sk -i "$API/housing/me/cleaning-requests" \
  -H "Authorization: Bearer $STUDENT_TOKEN"

# 4. list my shifts -> 200
curl -sk -i "$API/housing/me/shifts?date=$TODAY" \
  -H "Authorization: Bearer $WORKER_TOKEN"

# 5. operator tasks -> 200
curl -sk -i "$API/housing/cleaning-tasks" \
  -H "Authorization: Bearer $WORKER_TOKEN"

# 6. supervisor tasks -> 200
curl -sk -i "$API/housing/cleaning-tasks" \
  -H "Authorization: Bearer $SUPERVISOR_TOKEN"

# 7. cross-operator shift filter -> 200 []
curl -sk -i "$API/housing/cleaning-tasks?shiftId=2" \
  -H "Authorization: Bearer $WORKER_TOKEN"

# 8. complete pending -> 409
curl -sk -i -X POST "$API/housing/cleaning-tasks/$TASK1_ID/complete" \
  -H "Authorization: Bearer $WORKER_TOKEN"

# 9. start -> 200
curl -sk -i -X POST "$API/housing/cleaning-tasks/$TASK1_ID/start" \
  -H "Authorization: Bearer $WORKER_TOKEN"

# 10. start again -> 409
curl -sk -i -X POST "$API/housing/cleaning-tasks/$TASK1_ID/start" \
  -H "Authorization: Bearer $WORKER_TOKEN"

# 11. complete -> 200
curl -sk -i -X POST "$API/housing/cleaning-tasks/$TASK1_ID/complete" \
  -H "Authorization: Bearer $WORKER_TOKEN"

# 12. start another operator's task -> 404
curl -sk -i -X POST "$API/housing/cleaning-tasks/$TASK3_ID/start" \
  -H "Authorization: Bearer $WORKER_TOKEN"

# 13. assign -> 201
curl -sk -i -X POST "$API/housing/housekeeper-assignments" \
  -H "Authorization: Bearer $MANAGER_TOKEN" \
  -H 'Content-Type: application/json' \
  -d "{\"userId\":$WORKER_ID,\"residenceId\":$RESIDENCE_ID}"

# 14. assign duplicate -> 409
curl -sk -i -X POST "$API/housing/housekeeper-assignments" \
  -H "Authorization: Bearer $MANAGER_TOKEN" \
  -H 'Content-Type: application/json' \
  -d "{\"userId\":$WORKER_ID,\"residenceId\":$RESIDENCE_ID}"

# 15. unknown residence -> 422
curl -sk -i -X POST "$API/housing/housekeeper-assignments" \
  -H "Authorization: Bearer $MANAGER_TOKEN" \
  -H 'Content-Type: application/json' \
  -d '{"userId":3,"residenceId":999999}'

# 16. student on tasks -> 403
curl -sk -i "$API/housing/cleaning-tasks" \
  -H "Authorization: Bearer $STUDENT_TOKEN"

# 17. operator on assign -> 403
curl -sk -i -X POST "$API/housing/housekeeper-assignments" \
  -H "Authorization: Bearer $WORKER_TOKEN" \
  -H 'Content-Type: application/json' \
  -d "{\"userId\":$WORKER_ID,\"residenceId\":$RESIDENCE_ID}"

# 18. no token -> 401
curl -sk -i "$API/housing/me/cleaning-requests"

# 19. student without stay -> 422 no_active_stay
STUDENT2_TOKEN=$(login student2@campus.ma 'Student@123456')
curl -sk -i -X POST "$API/housing/cleaning-requests" \
  -H "Authorization: Bearer $STUDENT2_TOKEN" \
  -H 'Content-Type: application/json' \
  -d "{\"slot\":\"morning\",\"scheduledDate\":\"$TOMORROW\"}"

# 20. invalid slot -> 422
curl -sk -i -X POST "$API/housing/cleaning-requests" \
  -H "Authorization: Bearer $STUDENT_TOKEN" \
  -H 'Content-Type: application/json' \
  -d "{\"slot\":\"evening\",\"scheduledDate\":\"$TOMORROW\"}"
```

> La séquence 1 puis 2 teste le quota. Si tu relances la séquence sans `dev_seed.sh`, la première création peut déjà être en 409.

---

## 5. Vérifier les effets de bord en SQL

Un `201`/`200` ne suffit pas : vérifie la DB.

```zsh
# demandes
psql_housing "select id,student_id,dorm_unit_id,slot,status,year,iso_week
              from cleaning_requests order by id desc limit 5;"

# tâches
psql_housing "select id,shift_id,dorm_unit_id,task_order,status,completed_at
              from cleaning_tasks order by id;"

# assignments
psql_housing "select id,user_id,residence_id,created_at
              from housekeeper_assignments order by id;"

# stay actif de sara
psql_housing "select id,student_id,dorm_unit_id,status
              from stays where status='active';"
```

Attendus après la séquence :

- au plus une requête `pending`/`scheduled` live par unité ;
- `task 1` passe de `pending` à `in_progress` puis `done` avec `completed_at` non nul ;
- l'assignment n'existe qu'une fois ;
- sur une erreur, aucune ligne supplémentaire n'est créée.

---

## 6. Lire les erreurs (RFC 9457)

Toutes les erreurs sont en `application/problem+json`.

Exemple `409` :

```json
{
  "type": "about:blank",
  "title": "Conflict",
  "status": 409,
  "code": "cleaning_already_requested",
  "detail": "This unit already has a live cleaning request",
  "requestId": "..."
}
```

Exemple `422` avec `errors[]` :

```json
{
  "type": "about:blank",
  "title": "Unprocessable Entity",
  "status": 422,
  "code": "validation_failed",
  "detail": "Scheduled date must be tomorrow",
  "errors": [
    {
      "field": "scheduledDate",
      "code": "not_tomorrow",
      "message": "scheduledDate must be exactly tomorrow"
    }
  ],
  "requestId": "..."
}
```

Headers à vérifier :

```text
Content-Type: application/problem+json
X-Request-Id: <uuid>
```

---

## 7. Tableau récapitulatif

| # | Endpoint | Rôle | Succès | Erreurs principales |
|---|---|---|---|---|
| 1 | `POST /cleaning-requests` | student | 201 | 409 live request / too soon, 422 window/slot/date/Sunday/no stay, 403, 401 |
| 2 | `GET /me/cleaning-requests` | student | 200 | 403, 401 |
| 3 | `GET /cleaning-requests` | supervisor/manager | 200 | 403, 401 |
| 4 | `GET /me/shifts` | operator | 200 | 403, 401 |
| 5 | `GET /shifts` | supervisor/manager | 200 | 403, 401 |
| 6 | `GET /cleaning-tasks` | operator/supervisor/manager | 200 | 403, 401, 422 status |
| 7 | `POST /cleaning-tasks/{id}/start` | operator | 200 | 404, 409, 403 |
| 8 | `POST /cleaning-tasks/{id}/complete` | operator | 200 | 404, 409, 403 |
| 9 | `POST /cleaning-tasks/{id}/skip` | operator | 200 | 404, 409, 403 |
| 10 | `GET /housekeeper-assignments` | supervisor/manager | 200 | 403, 401 |
| 11 | `POST /housekeeper-assignments` | manager | 201 | 409, 422, 403 |
| 12 | `DELETE /housekeeper-assignments/{id}` | manager | 204 | 404, 403 |

---

## 8. Tests automatisés (optionnel)

Pour le test d'intégration Go, il faut une base séparée `campus_housing_test` :

```zsh
docker compose -f infra/compose/docker-compose.yml exec -T postgres \
  psql -U campus -d postgres -c "CREATE DATABASE campus_housing_test;"

cd services/housing/api

export TEST_DATABASE_URL=$(grep '^DATABASE_URL=' ../../identity/api/.env \
  | cut -d= -f2- | sed 's#/campus_identity#/campus_housing_test#')

DATABASE_URL="$TEST_DATABASE_URL" go run ./cmd/migrate up
TEST_DATABASE_URL="$TEST_DATABASE_URL" go test -count=1 ./internal/handler \
  -run TestIntegrationCleaningFlow -v
```

Attendu :

```text
=== RUN   TestIntegrationCleaningFlow
--- PASS: TestIntegrationCleaningFlow
```

Le test d'intégration utilise sa propre base et tronque les tables housing. Ne le pointe jamais vers `campus_housing`.
