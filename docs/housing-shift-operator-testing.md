# Housing — Tester l'assignation d'un opérateur à un cleaning shift

Procédure de test manuelle (curl) des endpoints ajoutés par la migration
`0012_cleaning_shift_unassigned` :

| Méthode | Route | Rôle | Corps |
|---|---|---|---|
| `POST` | `/housing/shifts/{shiftId}/assign` | `housekeeper_supervisor` | `{"operatorId": <id>}` |
| `POST` | `/housing/shifts/{shiftId}/unassign` | `housekeeper_supervisor` | aucun |

- `assign` assigne ou **réassigne** l'opérateur du shift.
- `unassign` met `operatorId` à `null` ; le shift et ses tâches restent.
- Le shift doit appartenir au campus du superviseur et être au statut `planned`.
- L'opérateur doit être un `worker` **actif**, `worker_role=housekeeper_operator`,
  sur le **même campus** que le shift (validation via Identity).
- Un opérateur ne peut pas avoir deux shifts sur le même `(date, block)` :
  conflit → `409 operator_already_assigned`.

Code HTTP attendus :

| Cas | Statut | Code |
|---|---|---|
| Succès assign / unassign | `200` | — |
| Pas de token | `401` | `unauthorized` |
| Rôle non superviseur | `403` | `forbidden` |
| Shift absent / autre campus | `404` | `shift_not_found` |
| Shift non `planned` | `409` | `invalid_shift_transition` |
| Opérateur déjà occupé sur `(date, block)` | `409` | `operator_already_assigned` |
| `operatorId <= 0` | `422` | `invalid_operator_id` |
| Opérateur inconnu / mauvais rôle / inactif / autre campus | `422` | `unknown_operator`, `invalid_operator`, `inactive_user`, `campus_mismatch` |
| Identity indisponible | `503` | `identity_unavailable` |

---

## 1. Pré-requis

Depuis la racine du repo :

```zsh
make up
make migrate service=housing action=up     # applique 0012 (operator_id nullable)
make seed service=identity
make seed service=housing
```

Helpers base de données :

```zsh
psql_identity() { docker compose -f infra/compose/docker-compose.yml exec -T postgres psql -U campus -d campus_identity -tAc "$1"; }
psql_housing()  { docker compose -f infra/compose/docker-compose.yml exec -T postgres psql -U campus -d campus_housing  -tAc "$1"; }
```

> Les commandes utilisent `jq`. Si besoin :
> `python3 -c 'import sys,json; print(json.load(sys.stdin)["accessToken"])'`.

---

## 2. Tokens et IDs

Par défaut le gateway est exposé derrière nginx en HTTPS (certificat auto-signé,
d'où `-k`) :

```zsh
API=https://localhost/api/v1

login() {
  curl -sk -X POST "$API/identity/auth/login" \
    -H 'Content-Type: application/json' \
    -d "{\"email\":\"$1\",\"password\":\"$2\"}" | jq -r .accessToken
}

SUP=$(login supervisor@campus.ma 'Supervisor@123456')
OP=$(login  worker@campus.ma     'Worker@123456')
MGR=$(login manager@campus.ma    'Manager@123456')
STU=$(login sara.benali@campus.ma 'Sara@benali1234')

OP_ID=$(psql_identity "select id from users where email='worker@campus.ma'")
SUP_ID=$(psql_identity "select id from users where email='supervisor@campus.ma'")

echo "sup=${#SUP} op=${#OP} mgr=${#MGR} stu=${#STU} op_id=$OP_ID"
```

Alternative sans gateway (ports directs des services) :

```zsh
IDENTITY=http://localhost:4040
HOUSING=http://localhost:4041
# login sur $IDENTITY, endpoints sur $HOUSING
```

---

## 3. Créer un shift `planned` de test

On prend une date lointaine (`+30 jours`) pour éviter les collisions avec les
plans existants et l'index unique `(operator_id, shift_date, block)`.

```zsh
RESIDENCE_ID=$(psql_housing "select id from residences order by id limit 1")
CAMPUS_ID=$(psql_housing "select campus_id from residences where id=$RESIDENCE_ID")
TEST_DATE=$(date -d '+30 day' +%F)

SHIFT_ID=$(psql_housing "insert into cleaning_shifts
  (operator_id, supervisor_id, campus_id, shift_date, start_time, end_time, status, residence_id, block)
  values ($OP_ID, $SUP_ID, $CAMPUS_ID, '$TEST_DATE', '08:00', '12:00', 'planned', $RESIDENCE_ID, 'morning')
  returning id")

echo "shift=$SHIFT_ID date=$TEST_DATE residence=$RESIDENCE_ID campus=$CAMPUS_ID"
```

Vérifier via l'API superviseur :

```zsh
curl -sk "$API/housing/shifts?date=$TEST_DATE" \
  -H "Authorization: Bearer $SUP" \
  | jq ".[] | select(.id == $SHIFT_ID) | {id, operatorId, status, block}"
```

---

## 4. Assigner un opérateur

```zsh
curl -sk -i -X POST "$API/housing/shifts/$SHIFT_ID/assign" \
  -H "Authorization: Bearer $SUP" \
  -H 'Content-Type: application/json' \
  -d "{\"operatorId\": $OP_ID}"
```

Attendu : `200`.

```json
{
  "id": 42,
  "operatorId": 128,
  "supervisorId": 131,
  "campusId": 1,
  "residenceId": 2,
  "shiftDate": "2027-01-09",
  "block": "morning",
  "startTime": "08:00:00",
  "endTime": "12:00:00",
  "status": "planned",
  "createdAt": "...",
  "updatedAt": "..."
}
```

Vérifier sans `-i` et extraire seulement les champs utiles :

```zsh
curl -sk -X POST "$API/housing/shifts/$SHIFT_ID/assign" \
  -H "Authorization: Bearer $SUP" \
  -H 'Content-Type: application/json' \
  -d "{\"operatorId\": $OP_ID}" \
  | jq '{id, operatorId, status}'
```

---

## 5. Désassigner l'opérateur

```zsh
curl -sk -i -X POST "$API/housing/shifts/$SHIFT_ID/unassign" \
  -H "Authorization: Bearer $SUP"
```

Attendu : `200` avec `"operatorId": null`.

```zsh
curl -sk -X POST "$API/housing/shifts/$SHIFT_ID/unassign" \
  -H "Authorization: Bearer $SUP" \
  | jq '{id, operatorId, status}'
# => {"id":42,"operatorId":null,"status":"planned"}
```

L'opération est **idempotente** : relancer `unassign` renvoie encore `200`.

```zsh
curl -sk -o /dev/null -w '%{http_code}\n' -X POST \
  "$API/housing/shifts/$SHIFT_ID/unassign" \
  -H "Authorization: Bearer $SUP"
# => 200
```

Vérifier côté superviseur (le shift apparaît avec `operatorId: null`) :

```zsh
curl -sk "$API/housing/shifts?date=$TEST_DATE" \
  -H "Authorization: Bearer $SUP" \
  | jq ".[] | select(.id == $SHIFT_ID) | {id, operatorId, status}"
```

Et côté opérateur, le shift disparaît de ses shifts :

```zsh
curl -sk "$API/housing/me/shifts?date=$TEST_DATE" \
  -H "Authorization: Bearer $OP" \
  | jq ".[] | select(.id == $SHIFT_ID)"
# => aucune sortie
```

---

## 6. Cas négatifs

### 6.1 Sans token → 401

```zsh
curl -sk -i -X POST "$API/housing/shifts/$SHIFT_ID/assign" \
  -H 'Content-Type: application/json' \
  -d "{\"operatorId\": $OP_ID}"
```

### 6.2 Manager → 403 (seul le superviseur est autorisé)

```zsh
curl -sk -i -X POST "$API/housing/shifts/$SHIFT_ID/assign" \
  -H "Authorization: Bearer $MGR" \
  -H 'Content-Type: application/json' \
  -d "{\"operatorId\": $OP_ID}"
```

### 6.3 Étudiant → 403

```zsh
curl -sk -i -X POST "$API/housing/shifts/$SHIFT_ID/unassign" \
  -H "Authorization: Bearer $STU"
```

### 6.4 `operatorId` invalide → 422 `invalid_operator_id`

```zsh
curl -sk -i -X POST "$API/housing/shifts/$SHIFT_ID/assign" \
  -H "Authorization: Bearer $SUP" \
  -H 'Content-Type: application/json' \
  -d '{"operatorId": 0}'
```

### 6.5 Opérateur inconnu → 422 `unknown_operator`

```zsh
curl -sk -i -X POST "$API/housing/shifts/$SHIFT_ID/assign" \
  -H "Authorization: Bearer $SUP" \
  -H 'Content-Type: application/json' \
  -d '{"operatorId": 999999999}'
```

### 6.6 Shift inexistant → 404 `shift_not_found`

```zsh
curl -sk -i -X POST "$API/housing/shifts/999999999/unassign" \
  -H "Authorization: Bearer $SUP"
```

### 6.7 Shift non `planned` → 409 `invalid_shift_transition`

```zsh
psql_housing "update cleaning_shifts set status='in_progress' where id=$SHIFT_ID"

curl -sk -i -X POST "$API/housing/shifts/$SHIFT_ID/unassign" \
  -H "Authorization: Bearer $SUP"

# remettre le shift en planned pour la suite
psql_housing "update cleaning_shifts set status='planned' where id=$SHIFT_ID"
```

---

## 7. Réassignation et conflit `(date, block)`

Créer un 2e opérateur valide en copiant le seed (même campus, même hash) :

```zsh
OP2_EMAIL="op2.$(date +%s)@campus.ma"
OP2_ID=$(psql_identity "insert into users
  (first_name,last_name,email,phone_number,affiliation,role,worker_role,gender,password_hash,campus_id,status)
  select 'Test','Operator','$OP2_EMAIL','+212600000077',
         affiliation,role,worker_role,gender,password_hash,campus_id,status
  from users where email='worker@campus.ma'
  returning id")

echo "op2_id=$OP2_ID email=$OP2_EMAIL"
```

Réassigner le shift à `OP2_ID` :

```zsh
curl -sk -i -X POST "$API/housing/shifts/$SHIFT_ID/assign" \
  -H "Authorization: Bearer $SUP" \
  -H 'Content-Type: application/json' \
  -d "{\"operatorId\": $OP2_ID}"
```

Attendu : `200` avec `"operatorId": <OP2_ID>`.

Créer un 2e shift le même jour, même block, pour `OP2_ID`, puis tenter
d'assigner le **premier** shift à `OP2_ID` :

```zsh
SHIFT2_ID=$(psql_housing "insert into cleaning_shifts
  (operator_id, supervisor_id, campus_id, shift_date, start_time, end_time, status, residence_id, block)
  values ($OP2_ID, $SUP_ID, $CAMPUS_ID, '$TEST_DATE', '08:00', '12:00', 'planned', $RESIDENCE_ID, 'morning')
  returning id")

curl -sk -i -X POST "$API/housing/shifts/$SHIFT_ID/assign" \
  -H "Authorization: Bearer $SUP" \
  -H 'Content-Type: application/json' \
  -d "{\"operatorId\": $OP2_ID}"
```

Attendu : `409 operator_already_assigned`.

---

## 8. Nettoyage

```zsh
psql_housing  "delete from cleaning_shifts where id in ($SHIFT_ID, $SHIFT2_ID)"
psql_identity "delete from users where email='$OP2_EMAIL'"
```

---

## 9. Rappel des réponses

**Assign réussi**

```json
{
  "id": 42,
  "operatorId": 128,
  "status": "planned"
}
```

**Unassign réussi**

```json
{
  "id": 42,
  "operatorId": null,
  "status": "planned"
}
```

**Exemple d'erreur de validation (422)**

```json
{
  "type": "about:blank",
  "title": "Unprocessable Entity",
  "status": 422,
  "code": "validation_failed",
  "detail": "Unknown operator",
  "errors": [
    {
      "code": "unknown_operator",
      "field": "operatorId",
      "message": "no identity user with this id"
    }
  ]
}
```
