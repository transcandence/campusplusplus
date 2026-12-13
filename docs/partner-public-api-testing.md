# Testing the partner (public) API

The partner API is the public, API-key-authenticated surface used by cleaning
companies. Requests go **through the API gateway**, which is the only component
that validates the key; it then injects the tenant headers and forwards to
Identity (operators) or Housing (shifts).

This guide covers the Identity operator endpoints from a terminal (`curl`) and
Postman, plus the Gateway behavior shared with Housing's partner-shifts route.

> **What exists today.** All four operator endpoints are implemented:
> `POST`, `GET`, `PUT` and `DELETE` on `/api/v1/partner/operators` (and
> `/api/v1/partner/operators/{operatorId}`). Housing's
> `GET /api/v1/partner/shifts` is implemented and routed through the Gateway.

---

## 1. Start the stack

From the repo root:

```bash
make up-identity
```

This builds and starts PostgreSQL, runs migrations, then starts Identity and the
API gateway. Wait until it is healthy:

```bash
docker compose -f infra/compose/docker-compose.yml --profile identity ps
```

Expected: `postgres`, `identity` and `api-gateway` are `Up` / `healthy`.

For end-to-end testing of Housing shifts, start the full stack so Housing is
running too:

```bash
make up svc=all
```

| Service | Where to reach it |
| --- | --- |
| API gateway (use this) | `http://localhost:8080` |
| Identity (direct, debug only) | `http://localhost:4040` |
| Through nginx (self-signed TLS) | `https://localhost` |

The gateway URL is the one partners use. Use Identity's `:4040` only to debug
internals; it trusts `X-Partner-*` headers and must not be exposed publicly in a
shared environment.

Routes are loaded from `api-gateway/config/routes.yaml` by default. The Identity
and Housing user routes strip `/api/v1` before forwarding; partner routes keep
the full contract path. Override the config file with `ROUTES_CONFIG_PATH`.

---

## 2. Seed partner data or create it manually

The standard seed commands now create predictable partner data for local testing:

```bash
make seed-identity
make seed-housing
```

They create:

- In Identity: the active `Demo Cleaning Co` company, raw key
  `demo-partner-key`, a second `other-partner-key`, and the `worker@campus.ma`
  operator roster entry.
- In Housing: an assignment from operator ID `2` (`worker@campus.ma`) to the
  demo company and a planned shift for the current Casablanca date.

The Housing seed reads the matching company/operator/supervisor IDs from the
Identity database through `IDENTITY_DATABASE_URL`; explicit
`SEED_PARTNER_COMPANY_ID`, `SEED_PARTNER_OPERATOR_ID`, and
`SEED_PARTNER_SUPERVISOR_ID` environment variables may override them. The seed
is idempotent and may be rerun safely.

Docker seed usage also mounts the required Identity seed secret and uses the
same cross-database lookup:

```bash
docker compose -f infra/compose/docker-compose.yml --profile infra --profile seed \
  run --rm identity-seed
docker compose -f infra/compose/docker-compose.yml --profile infra --profile seed \
  run --rm housing-seed
```

To create or replace the demo data manually, the gateway sends the SHA-256 hash
of the raw key to Identity, and Identity
compares it against `partner_api_keys.key_hash` (a `bytea`). So the DB stores
`sha256('<raw key>')`, and the raw key is what the caller sends in `X-API-Key`.

Pick any raw key. This guide uses `demo-partner-key`.

```bash
docker compose -f infra/compose/docker-compose.yml --profile identity \
  exec -T postgres psql -U campus -d campus_identity -v ON_ERROR_STOP=1 <<'SQL'
-- campus ids come from the migrations: 1 = rabat, 2 = benguerir, 3 = laayoune
INSERT INTO partner_companies (name, campus_id, status)
VALUES ('Demo Cleaning Co', 1, 'active');

INSERT INTO partner_api_keys (company_id, key_hash, label)
SELECT id, sha256('demo-partner-key'), 'demo-key'
FROM partner_companies WHERE name = 'Demo Cleaning Co';

SELECT c.id AS company_id, c.campus_id, k.id AS key_id, k.label
FROM partner_companies c
JOIN partner_api_keys k ON k.company_id = c.id
WHERE k.label = 'demo-key';
SQL
```

Note the `company_id` and `campus_id` from the output; the operator created later
must land on the company's campus (`1` for rabat).

> `sha256()` is provided by `pgcrypto`. If it is missing, run
> `CREATE EXTENSION IF NOT EXISTS pgcrypto;` once, or compute the hash with
> `printf 'demo-partner-key' | sha256sum` and insert the bytes yourself.

### 2.1 Managing existing companies and keys

The `partner-company` CLI can issue additional keys and disable access without
deleting the company. Run it from `services/identity/api` (for example,
`go run ./cmd/partner-company ...`), or inside the Identity container as
`./partnercli ...`.

```bash
# Issue a replacement key. The raw key is printed once; save it now.
partner-company create-key --name "Demo Cleaning Co" --label "rotation 2026-12"

# Show every key, including revoked ones.
partner-company list-keys --name "Demo Cleaning Co"

# Revoke one key by its ID.
partner-company revoke-key --name "Demo Cleaning Co" --key-id 7

# Block or restore all of the company's keys.
partner-company suspend --name "Demo Cleaning Co"
partner-company reactivate --name "Demo Cleaning Co"
```

- `create-key` allows multiple active keys per company.
- `list-keys` shows `ID`, `LABEL`, `CREATED`, `LAST USED`, and `REVOKED`. It
  never shows the key hash.
- `revoke-key` is idempotent and only accepts a key ID that belongs to the
  named company.
- `suspend` and `reactivate` are idempotent.

To rotate without downtime, create the replacement key first, switch the
integration to it, then revoke the old key.

**Revocation latency:** Identity applies `revoked_at` and `status` immediately,
but the gateway caches successful key resolutions. A revoked key or a suspended
company may keep authenticating for up to `PARTNER_CACHE_TTL` (default **10
seconds**) on each gateway process. Company suspension blocks the partner API
keys; it does not suspend partner-operator user accounts or their sessions.

---

## 3. Terminal testing with `curl`

Set these once per shell:

```bash
BASE=http://localhost:8080              # through the gateway
KEY=demo-partner-key
```

### 3.1 Happy path — create an operator

```bash
curl -i -X POST "$BASE/api/v1/partner/operators" \
  -H "X-API-Key: $KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "firstName": "Amine",
    "lastName": "Tazi",
    "email": "amine@cleanco.ma",
    "password": "supersecret",
    "phone": "+212600000009"
  }'
```

Expected: `201 Created`, `application/json`, body shaped like:

```json
{
  "id": 26,
  "firstName": "Amine",
  "lastName": "Tazi",
  "email": "amine@cleanco.ma",
  "phone": "+212600000009",
  "status": "active",
  "createdAt": "2026-12-03T04:53:47.590507Z"
}
```

The password is never returned. Save the `id` for the follow-up checks.

### 3.2 Duplicate email — `409`

Run the same request again (same email). Expected `409 Conflict` as
`application/problem+json`:

```json
{
  "type": "about:blank",
  "title": "Conflict",
  "status": 409,
  "code": "user_already_exists",
  "detail": "An account with this email already exists.",
  "instance": "/api/v1/partner/operators",
  "requestId": "…"
}
```

### 3.3 Validation — `422`

Each of these is rejected before anything is written:

```bash
# password too short
curl -s -w '\n[%{http_code}]\n' -X POST "$BASE/api/v1/partner/operators" \
  -H "X-API-Key: $KEY" -H 'Content-Type: application/json' \
  -d '{"firstName":"A","lastName":"B","email":"a@b.co","password":"short"}'

# bad email
curl -s -w '\n[%{http_code}]\n' -X POST "$BASE/api/v1/partner/operators" \
  -H "X-API-Key: $KEY" -H 'Content-Type: application/json' \
  -d '{"firstName":"A","lastName":"B","email":"not-an-email","password":"supersecret"}'

# unknown property (residenceId is Housing staff data, not partner input)
curl -s -w '\n[%{http_code}]\n' -X POST "$BASE/api/v1/partner/operators" \
  -H "X-API-Key: $KEY" -H 'Content-Type: application/json' \
  -d '{"firstName":"A","lastName":"B","email":"a@b.co","password":"supersecret","residenceId":7}'
```

All three return `422` with `code: "validation_failed"`.

### 3.4 Auth — `401`

```bash
# no key
curl -s -o /dev/null -w '[%{http_code}]\n' \
  -X POST "$BASE/api/v1/partner/operators" \
  -H 'Content-Type: application/json' -d '{}'

# unknown key
curl -s -o /dev/null -w '[%{http_code}]\n' \
  -X POST "$BASE/api/v1/partner/operators" \
  -H 'X-API-Key: nope' \
  -H 'Content-Type: application/json' -d '{}'
```

Both return `401` with `application/problem+json`. The gateway never forwards
the request upstream on an auth failure.

### 3.5 Rate limit — `429`

The limit is **60 requests/minute per API key** (keyed by `KeyID`). The 61st
request in the window returns `429` with a `Retry-After` header:

```bash
for i in $(seq 1 61); do
  curl -s -o /dev/null -w '%{http_code} ' \
    -H "X-API-Key: $KEY" "$BASE/api/v1/partner/operators"
done; echo
```

You should see sixty `200`s (the list endpoint) followed by `429`.
The limiter is in memory per gateway process; restart the gateway to reset it.
Partner paths use this per-key limiter and are deliberately skipped by the
separate campus limiter for ordinary JWT-authenticated traffic. The campus
limiter is configured as a 100-token burst with a 10-token/second refill, but
does not apply to partner requests or public authentication routes.

### Quick check — Housing partner shifts

After starting the full stack and running both seeds, try:

```bash
# Default date: the seeded current Casablanca date
curl -i "$BASE/api/v1/partner/shifts" \
  -H "X-API-Key: demo-partner-key"

# Filter by the seeded operator
curl -i "$BASE/api/v1/partner/shifts?operatorId=2" \
  -H "X-API-Key: demo-partner-key"

# Empty date check
curl -i "$BASE/api/v1/partner/shifts?date=2026-12-09" \
  -H "X-API-Key: demo-partner-key"

# Other company has no assignment/shift in this seed
OTHER_KEY=other-partner-key
curl -i "$BASE/api/v1/partner/shifts" \
  -H "X-API-Key: $OTHER_KEY"
```

Expected:

- The demo key returns `200` and one planned shift for operator `2` on the
  current date in `Africa/Casablanca`, when the seed has been run.
- `operatorId=2` returns the same scoped shift.
- An unused date returns `200 []`.
- `other-partner-key` returns `200 []`, proving that another company's
  operator/shift rows are not visible.

Housing filters by the company ID injected by the Gateway. The
`X-Partner-*` headers and query parameters cannot select another tenant.

### 3.6 Tenant spoofing is ignored

Only the gateway may set the tenant. Try to override it:

```bash
curl -s -w '\n[%{http_code}]\n' -X POST "$BASE/api/v1/partner/operators" \
  -H "X-API-Key: $KEY" \
  -H 'X-Partner-Company-Id: 999' \
  -H 'X-Partner-Campus-Id: 999' \
  -H 'Content-Type: application/json' \
  -d '{"firstName":"Younes","lastName":"Z","email":"younes@cleanco.ma","password":"supersecret"}'
```

Expected `201`, but the operator is created for the key's real company and
campus — the spoofed headers are stripped and replaced by the gateway. Verify in
the DB (next section).

### 3.7 Internal routes are not reachable from outside

The introspection endpoint is gateway↔Identity only:

```bash
curl -s -o /dev/null -w '[%{http_code}]\n' \
  -X POST "$BASE/api/v1/identity/internal/partner-keys/introspect" \
  -H 'X-Internal-Api-Token: whatever' \
  -H 'Content-Type: application/json' -d '{"keyHash":"'"$(printf 'ab%.0s' {1..32})"'"}'
```

Expected `404` at the edge — the gateway hides `/internal/` paths entirely.

### 3.8 Verify what was written

```bash
docker compose -f infra/compose/docker-compose.yml --profile identity \
  exec -T postgres psql -U campus -d campus_identity <<'SQL'
SELECT u.id, u.role, u.worker_role, u.status, u.campus_id, u.email
FROM users u
WHERE u.email IN ('amine@cleanco.ma', 'younes@cleanco.ma')
ORDER BY u.id;

SELECT po.user_id, po.company_id, po.offboarded_at
FROM partner_operators po
ORDER BY po.user_id;

SELECT aggregate_id, event_type, status
FROM outbox_events
WHERE event_type = 'operator.created'
ORDER BY id;
SQL
```

Expected: both users are `role=worker`, `worker_role=housekeeper_operator`,
`status=active`, `campus_id=1` (the key's campus, **not** `999`); each has a
`partner_operators` row for the demo company; each produced an
`operator.created` outbox event.

### 3.9 The operator can log in

The partner-supplied password must work on Identity:

```bash
curl -s -w '\n[%{http_code}]\n' -X POST "$BASE/api/v1/identity/auth/login" \
  -H 'Content-Type: application/json' \
  -d '{"email":"amine@cleanco.ma","password":"supersecret"}'
# -> 200 with accessToken / refreshToken

curl -s -o /dev/null -w 'wrong password: [%{http_code}]\n' \
  -X POST "$BASE/api/v1/identity/auth/login" \
  -H 'Content-Type: application/json' \
  -d '{"email":"amine@cleanco.ma","password":"nope"}'
# -> 401
```

### 3.10 List the roster — `GET`

```bash
OP_ID=$(docker compose -f infra/compose/docker-compose.yml --profile identity \
  exec -T postgres psql -U campus -d campus_identity -tAc \
  "SELECT id FROM users WHERE email = 'amine@cleanco.ma'")

curl -s -w '\n[%{http_code}]\n' "$BASE/api/v1/partner/operators" \
  -H "X-API-Key: $KEY"
```

Expected `200` with an array; passwords are never included. Only operators on
the key's company roster are returned, newest first. Offboarded operators are
excluded. An empty roster returns `[]`, not `null`.

### 3.11 Update an operator — `PUT`

```bash
curl -s -w '\n[%{http_code}]\n' -X PUT "$BASE/api/v1/partner/operators/$OP_ID" \
  -H "X-API-Key: $KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "firstName": "Amine",
    "lastName": "Tazi-Updated",
    "email": "amine@cleanco.ma",
    "phone": "+212600000011"
  }'
```

Expected `200` with the updated operator. `PUT` is a full replace:

- names must be 1-70 characters and the email must be valid and globally unique
  (`409` if it belongs to another account);
- send `"phone": null` (or omit it) to clear the phone number;
- omit `password` (or send `null`) to keep the current password;
- an unknown property such as `residenceId` returns `422`;
- an id that is not on this company's roster returns `404`.

Out-of-roster check, using a second company (also used in 3.13):

```sql
INSERT INTO partner_companies (name, campus_id, status)
VALUES ('Other Cleaning Co', 1, 'active');
INSERT INTO partner_api_keys (company_id, key_hash, label)
SELECT id, sha256('other-partner-key'), 'other-key'
FROM partner_companies WHERE name = 'Other Cleaning Co';
```

```bash
OTHER_KEY=other-partner-key
curl -s -o /dev/null -w 'cross-tenant PUT: [%{http_code}]\n' \
  -X PUT "$BASE/api/v1/partner/operators/$OP_ID" \
  -H "X-API-Key: $OTHER_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"firstName":"Hijack","lastName":"Attempt","email":"hijack@evil.ma"}'
# -> 404, and the demo operator is unchanged
```

### 3.12 Rotate the password

```bash
# Log in first so there is a session to revoke.
curl -s -o /dev/null -w 'login before: [%{http_code}]\n' \
  -X POST "$BASE/api/v1/identity/auth/login" \
  -H 'Content-Type: application/json' \
  -d '{"email":"amine@cleanco.ma","password":"supersecret"}'

curl -s -o /dev/null -w 'rotate: [%{http_code}]\n' \
  -X PUT "$BASE/api/v1/partner/operators/$OP_ID" \
  -H "X-API-Key: $KEY" \
  -H 'Content-Type: application/json' \
  -d '{"firstName":"Amine","lastName":"Tazi","email":"amine@cleanco.ma","password":"newsecret123"}'
# -> 200

curl -s -o /dev/null -w 'old password: [%{http_code}]\n' \
  -X POST "$BASE/api/v1/identity/auth/login" \
  -H 'Content-Type: application/json' \
  -d '{"email":"amine@cleanco.ma","password":"supersecret"}'
# -> 401

curl -s -o /dev/null -w 'new password: [%{http_code}]\n' \
  -X POST "$BASE/api/v1/identity/auth/login" \
  -H 'Content-Type: application/json' \
  -d '{"email":"amine@cleanco.ma","password":"newsecret123"}'
# -> 200
```

A password rotation also revokes the operator's active sessions. Confirm in the
DB:

```sql
SELECT count(*) FILTER (WHERE revoked_at IS NULL) AS active_sessions
FROM sessions
WHERE user_id = (SELECT id FROM users WHERE email = 'amine@cleanco.ma');
```

### 3.13 Offboard an operator — `DELETE`

```bash
# Cross-tenant DELETE is a no-op: 204, but the demo operator is untouched.
curl -s -o /dev/null -w 'cross-tenant DELETE: [%{http_code}]\n' \
  -X DELETE "$BASE/api/v1/partner/operators/$OP_ID" -H "X-API-Key: $OTHER_KEY"
# -> 204

# Still on the demo roster and still active.
curl -s "$BASE/api/v1/partner/operators" -H "X-API-Key: $KEY" | grep -q 'amine@cleanco.ma' \
  && echo 'demo operator still present (correct)'

# Now offboard it for real.
curl -s -o /dev/null -w 'offboard: [%{http_code}]\n' \
  -X DELETE "$BASE/api/v1/partner/operators/$OP_ID" -H "X-API-Key: $KEY"
# -> 204

curl -s "$BASE/api/v1/partner/operators" -H "X-API-Key: $KEY"
# -> [] (the operator is gone from the roster)

curl -s -o /dev/null -w 'login after offboard: [%{http_code}]\n' \
  -X POST "$BASE/api/v1/identity/auth/login" \
  -H 'Content-Type: application/json' \
  -d '{"email":"amine@cleanco.ma","password":"newsecret123"}'
# -> 403 account_suspended

# Idempotent: a second DELETE still returns 204.
curl -s -o /dev/null -w 'repeat DELETE: [%{http_code}]\n' \
  -X DELETE "$BASE/api/v1/partner/operators/$OP_ID" -H "X-API-Key: $KEY"
# -> 204
```

Verify the DB state:

```sql
SELECT u.id, u.email, u.status, po.offboarded_at
FROM users u
JOIN partner_operators po ON po.user_id = u.id
WHERE u.email = 'amine@cleanco.ma';
-- status = suspended, offboarded_at is set
```

`DELETE` does not delete the account (it is kept for audit) and does not touch
Housing's residence assignment; Housing staff release that separately.

### 3.14 Verify lifecycle outbox events

After creating, updating, and offboarding one operator, inspect the outbox:

```sql
SELECT event_type, payload, status
FROM outbox_events
WHERE aggregate_id = <operatorId>
ORDER BY id;
```

A normal lifecycle produces exactly these three events:

| Event | Status | Payload fields |
| --- | --- | --- |
| `operator.created` | pending | operator profile, company id, campus id |
| `operator.updated` | pending | operator id, company id, profile, `phone`, `passwordChanged` |
| `operator.offboarded` | pending | operator id, company id, `status: suspended` |

The events are written in the same database transaction as their state change:

- profile update + optional session revocation + `operator.updated`;
- first offboard + suspended status + session revocation + `operator.offboarded`;
- repeat/cross-tenant DELETE creates no extra lifecycle event.

For privacy, outbox payloads must contain **neither** `password` nor
`password_hash`. Password rotation is represented only by
`passwordChanged: true`.

```sql
SELECT count(*) AS unsafe_payloads
FROM outbox_events
WHERE aggregate_id = <operatorId>
  AND payload::text ~ '(password_hash|"password")';
-- -> 0
```

### 3.15 Clean up

```bash
docker compose -f infra/compose/docker-compose.yml --profile identity \
  exec -T postgres psql -U campus -d campus_identity <<'SQL'
DELETE FROM outbox_events
WHERE event_type IN ('operator.created', 'operator.updated', 'operator.offboarded')
  AND aggregate_id IN (
    SELECT user_id FROM partner_operators
    WHERE company_id IN (
      SELECT id FROM partner_companies
      WHERE name IN ('Demo Cleaning Co', 'Other Cleaning Co', 'Lifecycle Event Co')
    )
  );
DELETE FROM partner_operators
WHERE company_id IN (
  SELECT id FROM partner_companies
  WHERE name IN ('Demo Cleaning Co', 'Other Cleaning Co', 'Lifecycle Event Co')
);
DELETE FROM users
WHERE email IN ('amine@cleanco.ma', 'younes@cleanco.ma')
   OR email LIKE 'lifecycle%@cleanco.ma'
   OR email LIKE 'lifecycle2%@cleanco.ma';
DELETE FROM partner_api_keys
WHERE label IN ('demo-key', 'other-key', 'lifecycle-event-key');
DELETE FROM partner_companies
WHERE name IN ('Demo Cleaning Co', 'Other Cleaning Co', 'Lifecycle Event Co');
SQL
```

---

## 4. Postman testing

Use the gateway directly (`http://localhost:8080`) or nginx
(`https://localhost`, with **SSL certificate verification off** because the dev
cert is self-signed).

### 4.1 Environment

Create a Postman environment (e.g. **Campus Partner Local**) with:

| Variable | Value | Notes |
| --- | --- | --- |
| `baseUrl` | `http://localhost:8080` | or `https://localhost` via nginx |
| `apiKey` | `demo-partner-key` | **secret**; the raw key, not the hash |
| `operatorEmail` | `amine@cleanco.ma` | used by the create request |
| `operatorId` | *(empty)* | filled by the create request's test script |

Do **not** add `X-Partner-*` headers yourself. The gateway owns them.

### 4.2 Collection auth

Set the collection (or folder) **Authorization → API Key**:

- **Key**: `X-API-Key`
- **Value**: `{{apiKey}}`
- **Add to**: Header

Then every request inherits the key. For the negative tests, override
Authorization to **No Auth** on that specific request.

### 4.3 Requests

Create these requests under `{{baseUrl}}`:

**A. Create operator** — `POST /api/v1/partner/operators`

Headers: `Content-Type: application/json`

Body (raw JSON):

```json
{
  "firstName": "Amine",
  "lastName": "Tazi",
  "email": "{{operatorEmail}}",
  "password": "supersecret",
  "phone": "+212600000009"
}
```

Tests:

```javascript
pm.test("201 Created", () => pm.response.to.have.status(201));
const op = pm.response.json();
pm.test("worker-ish shape, no password leaked", () => {
  pm.expect(op.id).to.be.a("number");
  pm.expect(op.status).to.eql("active");
  pm.expect(op).to.not.have.property("password");
});
pm.collectionVariables.set("operatorId", op.id);
```

**B. Duplicate operator** — same `POST`, same body. Tests:

```javascript
pm.test("409 Conflict", () => pm.response.to.have.status(409));
pm.test("problem+json", () => {
  pm.expect(pm.response.headers.get("Content-Type")).to.include("application/problem+json");
  pm.expect(pm.response.json().code).to.eql("user_already_exists");
});
```

**C. Validation** — same `POST`, body with a short password:

```json
{ "firstName": "A", "lastName": "B", "email": "a@b.co", "password": "short" }
```

Tests:

```javascript
pm.test("422 Validation", () => pm.response.to.have.status(422));
pm.test("code is validation_failed", () => {
  pm.expect(pm.response.json().code).to.eql("validation_failed");
});
```

**D. Missing key** — same `POST`, set Authorization to **No Auth**.

Tests:

```javascript
pm.test("401 Unauthorized", () => pm.response.to.have.status(401));
pm.test("problem+json", () => {
  pm.expect(pm.response.headers.get("Content-Type")).to.include("application/problem+json");
});
```

**E. List operators** — `GET /api/v1/partner/operators`. Expect `200` and an
array (empty `[]` is valid). Assert that no password is present:

```javascript
pm.test("200 OK", () => pm.response.to.have.status(200));
const ops = pm.response.json();
pm.test("is an array and leaks no password", () => {
  pm.expect(ops).to.be.an("array");
  ops.forEach(op => pm.expect(op).to.not.have.property("password"));
});
if (ops.length) pm.collectionVariables.set("operatorId", ops[0].id);
```

**F. Update operator** — `PUT /api/v1/partner/operators/{{operatorId}}` with:

```json
{
  "firstName": "Amine",
  "lastName": "Tazi-Updated",
  "email": "{{operatorEmail}}",
  "phone": "+212600000011"
}
```

Tests:

```javascript
pm.test("200 Updated", () => pm.response.to.have.status(200));
pm.test("lastName changed", () => {
  pm.expect(pm.response.json().lastName).to.eql("Tazi-Updated");
});
```

**G. Offboard operator** — `DELETE /api/v1/partner/operators/{{operatorId}}`.
Expect `204`. Running it twice still returns `204` (idempotent):

```javascript
pm.test("204 No Content", () => pm.response.to.have.status(204));
```

**H. Internal route is hidden** — `POST
/api/v1/identity/internal/partner-keys/introspect` with a dummy body. Expect
`404`.

Run the folder in order: *Create* must run before *Duplicate*, *List*,
*Update*, and *Offboard* (it fills `operatorId`).

### 4.4 Importable collection

An importable collection lives at
[`partner-postman-collection.json`](./partner-postman-collection.json). In
Postman use **File → Import** and select that file, then set `baseUrl` and
`apiKey` in your environment. It runs the full Phase C flow in order and
generates a fresh `operatorEmail` on each run, so it is safe to repeat against
the same stack.

The collection includes: create (`201`), duplicate (`409`), validation (`422`),
missing key (`401`), list (`200`), update (`200`), offboard (`204`), and the
internal-path guard (`404`).

---

## 5. Troubleshooting

| Symptom | Cause / fix |
| --- | --- |
| `401` with a key you just inserted | The gateway hashes the raw key; make sure `key_hash` is `sha256('<raw key>')` and the company status is `active`. |
| `401` after revoking/replacing a key | Introspection results are cached up to **10s** per gateway node (`PARTNER_CACHE_TTL`). Wait, or restart the gateway. |
| `429` sooner than expected | The limit is 60/min per key and shared by all callers using that key. Wait for the window or use another key. |
| `404` on `/api/v1/partner/...` | You are probably hitting Identity directly (`:4040`) instead of the gateway (`:8080`). Identity reserves `/api/v1/partner/...` for the gateway. |
| `404` on `/api/v1/identity/internal/...` through the gateway | Expected — the gateway hides `/internal/` paths. |
| `404` on `/api/v1/partner/operators/{id}` (`PUT`) | The operator is not on the key's company roster (or does not exist). Cross-tenant ids are deliberately indistinguishable from missing ones. |
| `503` from the partner route | Identity introspection is unreachable or timed out (2s). The gateway fails closed; check `identity` health and `INTERNAL_API_TOKEN`. |
| TLS error via nginx | Dev cert is self-signed: use `curl -k`, or disable SSL verification in Postman. |

---

## 6. What the gateway does with the key

For context when debugging:

```
caller --- X-API-Key ---> gateway
  gateway: strip X-API-Key, X-Partner-*, X-Internal-*
  gateway: SHA-256(key) -> Identity introspect (2s timeout, fail-closed 503)
  gateway: inject X-Partner-Company-Id / X-Partner-Campus-Id / X-Partner-Key-Id
  gateway: rate-limit per KeyID (60/min)
  ---> Identity /api/v1/partner/operators (and /{operatorId})
         trusts only X-Partner-*; never reads X-API-Key
```

The services never see the raw key, so sending `X-Partner-*` yourself has no
effect.
