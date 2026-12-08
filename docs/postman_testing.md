# Postman Testing --- Identity + Housing

Base: `https://localhost/api/v1` (self-signed, disable SSL verification in
Postman). Env: `Campus Local`.

> **Cleaning requests (2026-12-08).** `POST /housing/cleaning-requests` is only
> accepted between **20:00 and 23:59** local time. Outside that window the API
> returns `422 outside_booking_window`. The 7-day rule is rolling from
> `last_cleaned_at`, not an ISO-week quota. Requests stay `pending` until the
> **07:00 cutoff**. `rejectionReason` is exposed on rejected requests.

## Environment variables

  | Var                                                  | Value / source             |
  | ---------------------------------------------------- | -------------------------- |
  | `baseUrl`                                            | `https://localhost/api/v1` |
  | `SARA_TOKEN`, `SARA_REFRESH`                         | from Sara login/refresh    |
  | `WORKER_TOKEN`, `MANAGER_TOKEN`, `SUPERVISOR_TOKEN`  | from logins                |
  | `SESSION_ID`                                         | from I8                    |
  | `RESIDENCE_ID`, `DORM_UNIT_ID`, `STAY_ID`, `TASK_ID` | from housing calls         |
  | `TOMORROW`                                           | pre-request script         |

`TOMORROW` pre-request script:

```javascript
pm.environment.set("TOMORROW", new Date(Date.now() + 86400000).toISOString().slice(0, 10));
```

## Auth bootstrap --- `POST /identity/auth/login`

### Student (sara.benali@campus.ma)

```json
{
  "email": "sara.benali@campus.ma",
  "password": "Sara@benali1234"
}
```
Post-response:

```javascript
pm.test("200", () => pm.response.to.have.status(200));
const json = pm.response.json();
pm.environment.set("SARA_TOKEN", json.accessToken);
pm.environment.set("SARA_REFRESH", json.refreshToken);
```

### Worker (worker@campus.ma)

```json
{
  "email": "worker@campus.ma",
  "password": "Worker@123456"
}
```
Post-response:

```javascript
pm.test("200", () => pm.response.to.have.status(200));
pm.environment.set("WORKER_TOKEN", pm.response.json().accessToken);
```

### Manager (manager@campus.ma)

```json
{
  "email": "manager@campus.ma",
  "password": "Manager@123456"
}
```
Post-response:

```javascript
pm.test("200", () => pm.response.to.have.status(200));
pm.environment.set("MANAGER_TOKEN", pm.response.json().accessToken);
```

### Supervisor (supervisor@campus.ma)

```json
{
  "email": "supervisor@campus.ma",
  "password": "Supervisor@123456"
}
```
Post-response:

```javascript
pm.test("200", () => pm.response.to.have.status(200));
pm.environment.set("SUPERVISOR_TOKEN", pm.response.json().accessToken);
```

## Identity

### I6 --- GET /identity/me

- Auth: Bearer `{{SARA_TOKEN}}` (or any user token). Expect `200` UserMe.

### I3 --- POST /identity/auth/refresh

- Auth: none. Rotates refresh token; old token becomes `401 invalid_refresh`.
  ```json
  {
    "refreshToken": "{{SARA_REFRESH}}"
  }
  ```
  Post-response:
  ```javascript
  pm.test("200", () => pm.response.to.have.status(200));
  const json = pm.response.json();
  pm.environment.set("SARA_TOKEN", json.accessToken);
  pm.environment.set("SARA_REFRESH", json.refreshToken);
  ```

### I8 --- GET /identity/sessions

- Auth: Bearer `{{SARA_TOKEN}}`. Expect `200` array, one `current:true`.
  Post-response:
  ```javascript
  pm.test("200", () => pm.response.to.have.status(200));
  const sessions = pm.response.json();
  const other = sessions.find(s => !s.current);
  if (other) pm.environment.set("SESSION_ID", other.id);
  ```

### I9 --- DELETE /identity/sessions/{{SESSION_ID}}

- Auth: Bearer `{{SARA_TOKEN}}`. Expect `204`; unknown/not-owned/already revoked
  `404`. Re-run I8 to confirm removed.

### I4 --- POST /identity/auth/logout

- Auth: none. Idempotent; always `204`.
  ```json
  {
    "refreshToken": "{{SARA_REFRESH}}"
  }
  ```

### I5 --- POST /identity/auth/logout-all

- Auth: Bearer `{{SARA_TOKEN}}`. Revokes all sessions, expect `204`; `401` if
  bearer missing/invalid. Login again after.

### I7 --- PUT /identity/me

- Auth: Bearer `{{SARA_TOKEN}}`. Expect `200` updated UserMe; `409` duplicate
  contact, `422` validation.
  ```json
  {
    "fullName": "Sara Benali",
    "gender": "female",
    "email": "sara.benali@campus.ma",
    "phone": "+212600000001"
  }
  ```

### I1 --- POST /identity/auth/register

- Auth: none. Expect `201` UserMe; `409` duplicate, `422 invalid_role` for
  worker/staff/admin.
  ```json
  {
    "fullName": "Test Student",
    "email": "test.student.pm@campus.ma",
    "password": "Test@123456",
    "userType": "student",
    "gender": "other",
    "phone": "+212600000099"
  }
  ```

## Housing

### H1 --- GET /housing/healthz

- Auth: none. Expect `200`.
  ```json
  { "status": "ok" }
  ```

### H2 --- GET /housing/residences

- Auth: Bearer `{{MANAGER_TOKEN}}` or `{{SUPERVISOR_TOKEN}}`. Student/worker
  expect `403`.

- Params: `campusId` (optional). Post-response:
  ```javascript
  pm.test("200", () => pm.response.to.have.status(200));
  const arr = pm.response.json();
  if (arr.length) pm.environment.set("RESIDENCE_ID", arr[0].id);
  ```

### H3 --- GET /housing/dorm-units

- Auth: Bearer `{{MANAGER_TOKEN}}` or `{{SUPERVISOR_TOKEN}}`. Student/worker
  expect `403`.

- Params: `residenceId={{RESIDENCE_ID}}`, `floorId`, `unitType`
  (`room|apart|corridor|kitchen|laundry`). Post-response:
  ```javascript
  pm.test("200", () => pm.response.to.have.status(200));
  const arr = pm.response.json();
  const living = arr.find(u => u.capacity > 0);
  if (living) pm.environment.set("DORM_UNIT_ID", living.id);
  ```

### H4 --- GET /housing/stays

- Auth: Bearer `{{MANAGER_TOKEN}}` or `{{SUPERVISOR_TOKEN}}`. Expect `200`
  array.
- Params: `studentId`, `dormUnitId`, `status`
  (`planned|active|ended|cancelled`), `campusId`.

### H5 — POST /housing/stays

- Auth: Bearer `{{MANAGER_TOKEN}}`. Expect `201` planned stay. Sara (studentId 1, female) needs a female-only residence unit.
- Female-only residences (campus 1): R11(23), R13(25), R15(27), R17(29), R19(31), R2(14), R4(16), R5(17), R7(19). Recommended: `dormUnitId: 4140` (11A0-1, R11, room, cap 1).
```json
{
  "studentId": 1,
  "dormUnitId": 4140,
  "startDate": "2026-12-01",
  "endDate": "2027-06-30"
}
```
Post-response:
```javascript
pm.test("201", () => pm.response.to.have.status(201));
pm.environment.set("STAY_ID", pm.response.json().id);
```

### H6 — GET /housing/stays/{{STAY_ID}}
- Auth: `{{MANAGER_TOKEN}}` or `{{SUPERVISOR_TOKEN}}`. Expect `200` stay. **Tested.**

### H7 — POST /housing/stays/{{STAY_ID}}/check-in
- Auth: `{{MANAGER_TOKEN}}`. No body. Expect `200`, `status:"active"`. **Tested.**

### H8 — POST /housing/stays/{{STAY_ID}}/check-out
- Auth: `{{MANAGER_TOKEN}}`. No body. Expect `200`, `status:"ended"`. **Tested.**

### H9 — POST /housing/stays/{{STAY_ID}}/cancel
- Auth: `{{MANAGER_TOKEN}}`. Needs planned stay. Expect `200`, `status:"cancelled"`. **Tested.**
```json
{ "reason": "test cancel" }
```

### H10 — GET /housing/me/stay
- Auth: `{{SARA_TOKEN}}` → `200` active stay. `{{MANAGER_TOKEN}}` → `403 only students have a stay`. No active stay → `404`. **Tested.**

## Cleaning / Assignment (NOT TESTED YET)

### H11 — POST /housing/cleaning-requests
- Auth: `{{SARA_TOKEN}}` (active stay required). Expect `201`.
```json
{ "slot": "morning", "scheduledDate": "{{TOMORROW}}" }
```

### H12 — GET /housing/me/cleaning-requests
- Auth: `{{SARA_TOKEN}}`. Expect `200` array.

### H13 — GET /housing/me/shifts?date=YYYY-MM-DD
- Auth: `{{WORKER_TOKEN}}`. Expect `200` array.

### H14 — GET /housing/cleaning-tasks
- Auth: `{{WORKER_TOKEN}}` (own shifts) or `{{SUPERVISOR_TOKEN}}` (campus). Params: `status`, `shiftId`, `dormUnitId`.

### H15 — POST /housing/cleaning-tasks/{{TASK_ID}}/start
- Auth: `{{WORKER_TOKEN}}`. Expect `200`, `status:"in_progress"`.

### H16 — POST /housing/cleaning-tasks/{{TASK_ID}}/complete
- Auth: `{{WORKER_TOKEN}}`. Expect `200`, `status:"done"`.

### H17 — POST /housing/housekeeper-assignments
- Auth: `{{MANAGER_TOKEN}}`. Expect `201`.
```json
{ "userId": <workerId>, "residenceId": {{RESIDENCE_ID}} }
```
