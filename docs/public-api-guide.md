# Campus++ Public Partner API — Guide

Companion guide to [public-api.md](public-api.md): architecture visuals, key lifecycle CLI commands, ready-to-run examples, and testing instructions.

## Visuals

### Architecture

```mermaid
flowchart TB
    PC["Partner client / script<br/>HTTPS + X-API-Key"]
    CLI["partnercli<br/>trusted admin via docker exec"]

    subgraph EDGE["Published edge"]
        NG["Nginx :80 / :443<br/>TLS termination · HTTP→HTTPS 308<br/>per-IP 20 r/s on /api/v1/partner/"]
    end

    subgraph APP["app_net — internal network, no host ports"]
        GW["API Gateway :8080"]

        subgraph GWFLOW["Gateway partner pipeline"]
            PA["PartnerAuth<br/>strip client X-Partner-* and internal headers<br/>SHA-256 key lookup in snapshot<br/>per-key token bucket<br/>inject X-Partner-Company-Id / Campus-Id / Key-Id"]
            ROUTES["routes.yaml<br/>/api/v1/partner/shifts → Housing<br/>other /api/v1/partner/* → Identity"]
            POLL["Keyset poller<br/>periodic refresh · If-None-Match"]
        end

        ID["Identity service :8080<br/>partner operator handlers"]
        HO["Housing service :8080<br/>partner shifts handler"]

        IDB[("Identity PostgreSQL<br/>partner_companies · partner_api_keys<br/>partner_operators · users · sessions · outbox_events")]
        HDB[("Housing PostgreSQL<br/>housekeeper_assignments · cleaning_shifts")]
    end

    PC -->|"HTTPS"| NG
    NG -->|"HTTP inside app_net"| GW
    GW --> PA --> ROUTES
    ROUTES -->|"operators endpoints"| ID
    ROUTES -->|"shifts endpoint"| HO
    POLL -->|"GET /identity/internal/partner-keys/keyset<br/>X-Internal-Api-Token"| ID
    PA -.->|"snapshot lookup"| POLL
    ID -->|"scoped SQL / transactions"| IDB
    HO -->|"scoped SQL"| HDB
    CLI -->|"company / key administration"| IDB
```

### Endpoint map

```mermaid
flowchart TD
    C["Partner client<br/>X-API-Key header"] --> G["API gateway<br/>key validation · per-key rate limit · tenant header injection"]
    G --> I["Identity<br/>/api/v1/partner/operators"]
    G --> H["Housing<br/>/api/v1/partner/shifts"]
    I --> E1["GET /api/v1/partner/operators<br/>List the company's active operator roster, newest first"]
    I --> E2["POST /api/v1/partner/operators<br/>Create a housekeeper operator account and add it to the roster"]
    I --> E3["PUT /api/v1/partner/operators/{operatorId}<br/>Replace operator names, email and phone; optional password rotation"]
    I --> E4["DELETE /api/v1/partner/operators/{operatorId}<br/>Soft-offboard from the roster and revoke active sessions; idempotent"]
    H --> E5["GET /api/v1/partner/shifts<br/>List one day of company-scoped cleaner shifts<br/>optional date and operatorId filters"]
```

## Issuing, rotating and revoking keys (trusted CLI, not HTTP)

Keys are issued by an operator with database access; there is no self-serve flow. The CLI is `services/identity/api/cmd/partner-company`, built as `./partnercli` in the Identity image (`services/identity/api/Dockerfile`). From a host checkout run `go run ./cmd/partner-company ...` in `services/identity/api`; it reads `DATABASE_URL` directly or from dotenv.

```bash
# Create a company + first key (raw key printed once)
docker compose -f infra/compose/docker-compose.yml --profile all exec identity \
  ./partnercli create --name "Acme Cleaning" --campus rabat --label "primary"

# Rotate: issue a replacement, switch clients, then revoke the old key
docker compose -f infra/compose/docker-compose.yml --profile all exec identity \
  ./partnercli create-key --name "Acme Cleaning" --label "rotation 2026-12"
docker compose -f infra/compose/docker-compose.yml --profile all exec identity \
  ./partnercli revoke-key --name "Acme Cleaning" --key-id 7

# Suspend / reactivate every key of a company
docker compose -f infra/compose/docker-compose.yml --profile all exec identity \
  ./partnercli suspend --name "Acme Cleaning"
docker compose -f infra/compose/docker-compose.yml --profile all exec identity \
  ./partnercli reactivate --name "Acme Cleaning"
```

Key format and storage:

- A key is `campus_partner_` + base64-raw-URL of 32 random bytes (`services/identity/api/internal/partneradmin/key.go`). The raw key is printed once by `create`/`create-key`.
- Only `SHA-256(raw key)` is stored as `BYTEA` in `partner_api_keys.key_hash` (`services/identity/api/migrations/0009_partner_companies.up.sql`). The gateway hashes the presented key (lowercase hex) and looks it up in its snapshot (`api-gateway/internal/partnerkeys/keyset.go`, `api-gateway/internal/middleware/partner.go`).
- One key belongs to one company; a company may have several active keys. There are no per-key scopes and no expiry column.
- Revocation sets `revoked_at`; suspension sets `partner_companies.status='suspended'`. The snapshot only includes keys with `revoked_at IS NULL` whose company is `active` (`services/identity/api/internal/repository/partner_key.go`).
- `partner_api_keys.last_used_at` exists and is displayed by `list-keys`, but no code updates it — treat `LAST USED` as not maintained.
- Dev seeds insert predictable demo keys and roster/shift fixtures (`services/identity/api/cmd/seed`, `services/housing/api/cmd/seed`). Never reuse them outside local fixtures; the examples below use `<partner-api-key>`.

## Usage examples

Placeholders only. Through Nginx the dev certificate is self-signed, hence `curl -k`; inside `app_net` the same paths work against `http://api-gateway:8080` without `-k`.

```bash
BASE='https://localhost'
KEY='<partner-api-key>'
```

One command per endpoint:

```bash
# POST create operator
curl -k -i -X POST "$BASE/api/v1/partner/operators" \
  -H "X-API-Key: $KEY" -H 'Content-Type: application/json' \
  -d '{"firstName":"Amine","lastName":"Tazi","email":"amine@example.com","password":"<password-8-to-72-chars>","phone":"+212600000009"}'

# GET list operators
curl -k -i "$BASE/api/v1/partner/operators" -H "X-API-Key: $KEY"

# PUT replace operator (phone omitted/null clears it; password omitted/null keeps it)
curl -k -i -X PUT "$BASE/api/v1/partner/operators/<operatorId>" \
  -H "X-API-Key: $KEY" -H 'Content-Type: application/json' \
  -d '{"firstName":"Amine","lastName":"Tazi-Updated","email":"amine@example.com","phone":"+212600000011"}'

# DELETE offboard operator (idempotent)
curl -k -i -X DELETE "$BASE/api/v1/partner/operators/<operatorId>" -H "X-API-Key: $KEY"

# GET shifts for a day / one operator
curl -k -i "$BASE/api/v1/partner/shifts?date=2026-12-15&operatorId=<operatorId>" -H "X-API-Key: $KEY"
```

Create → read → update → delete walkthrough:

```bash
# 1) Create
curl -k -s -X POST "$BASE/api/v1/partner/operators" \
  -H "X-API-Key: $KEY" -H 'Content-Type: application/json' \
  -d '{"firstName":"Amine","lastName":"Tazi","email":"amine@example.com","password":"<password-8-to-72-chars>","phone":"+212600000009"}'
OP_ID='<operator-id-from-create-response>'

# 2) Read
curl -k -s "$BASE/api/v1/partner/operators" -H "X-API-Key: $KEY"

# 3) Update
curl -k -s -X PUT "$BASE/api/v1/partner/operators/$OP_ID" \
  -H "X-API-Key: $KEY" -H 'Content-Type: application/json' \
  -d '{"firstName":"Amine","lastName":"Tazi-Updated","email":"amine.updated@example.com","phone":null}'

# 4) Shifts for this operator ([] until Housing has an assignment row)
curl -k -s "$BASE/api/v1/partner/shifts?operatorId=$OP_ID" -H "X-API-Key: $KEY"

# 5) Offboard, confirm removal from roster; repeat DELETE is still 204
curl -k -i -X DELETE "$BASE/api/v1/partner/operators/$OP_ID" -H "X-API-Key: $KEY"
curl -k -s "$BASE/api/v1/partner/operators" -H "X-API-Key: $KEY"
curl -k -i -X DELETE "$BASE/api/v1/partner/operators/$OP_ID" -H "X-API-Key: $KEY"
```

Negative checks: no key → `401 missing_api_key`; bogus key → `401 invalid_api_key`; spoofed `X-Partner-Company-Id: 999` with a valid key → still the caller's own data (gateway strips and reinjects); duplicate email → `409`; unknown JSON field such as `residenceId` → `422`.

## Testing

```bash
# Unit/package tests per module
make test target=identity
make test target=housing
make test target=gateway

# Equivalent direct runs
cd services/identity/api && go test ./...
cd services/housing/api && go test ./...
cd api-gateway && go test ./...
```

Coverage today: Identity partner tests cover only CLI flag validation (`services/identity/api/cmd/partner-company/main_test.go`) and key generation/hash format (`services/identity/api/internal/partneradmin/key_test.go`). Gateway packages report `[no test files]`. No `*_test.go` references the five partner handlers — the endpoints have no automated endpoint tests at HEAD. Housing repository/scheduler tests do not cover the partner-shifts query.

Local smoke test:

```bash
# 1) Start the stack (profile=all default) — add build=1 on first run if images are missing
make up

# 2) Seed dev partner fixtures (predictable dev-only keys; values in seed code)
make seed service=identity
make seed service=housing

# 3) Smoke through Nginx (self-signed cert => -k). Gateway has no host port.
curl -k -s -i https://localhost/api/v1/partner/operators -H "X-API-Key: <seeded-demo-key>"
curl -k -s -i https://localhost/api/v1/partner/shifts -H "X-API-Key: <seeded-demo-key>"

# 4) Issue a fresh key instead of the seed fixture (raw key shown once)
docker compose -f infra/compose/docker-compose.yml --profile all exec identity \
  ./partnercli create-key --name "Demo Cleaning Co" --label smoke
```

Documentation HTML can be rebuilt with `make docs mode=build`, which renders each discovered OpenAPI spec (`tools/docs/build-docs.sh`); it does not test endpoints.
