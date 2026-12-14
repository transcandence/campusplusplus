# Plan: Partner API at the API Gateway + first Identity operator endpoint

Status: Phases A–D implemented. This is a historical planning document; use
`partner-api-implementation-walkthrough.md` for the current code path and
settings.

> **Implementation update (2026-12-14):** the Gateway now authenticates partner
> keys against a snapshot of the active key set (`GET
> /identity/internal/partner-keys/keyset`, polled every `PARTNER_KEYSET_REFRESH`).
> The per-request introspection endpoint referenced below has been removed.

> **Implementation update (2026-12-07):** The plan's staged notes below record
> earlier design and progress, not the current state. Housing partner shifts
> are implemented. The Gateway now loads routes from `config/routes.yaml`,
> keeps partner prefixes, and has separate per-key (partner) and per-campus
> (ordinary authenticated traffic) rate limiters. The per-campus limiter skips
> partner and public routes. Identity's partner-company migration is `0008`
> after the admin-user migration `0007`; Housing's partner migration is `0010`.

Decisions locked for this plan:
- Rate-limit storage: **in-memory, per gateway node** (no Redis).
- Key cache: **plain TTL map** (no external cache, no `singleflight` dependency).
- Gateway uses the **same `internal_api_token`** it already mounts (`/run/secrets/internal_api_token`). `internal_token` is gRPC-only and is never used here.
- The identity **public** contract (`services/identity/contracts/openapi.public.yaml`) is a sketch, not the source of truth. The gateway↔identity contract that matters is the internal introspection endpoint `POST /identity/internal/partner-keys/introspect` (already implemented).

---

## 0. Scope and constraints

From the partner routing rules:

- The gateway is the **only** place partner keys are validated. Services never read `X-API-Key`; they trust injected `X-Partner-*` headers.
- Auth = `X-API-Key` -> SHA-256 -> introspect with the shared `internal_api_token`. No `internal_token` anywhere on this path.
- One public endpoint is built now (`POST /operators`) as the reference vertical slice. Shifts (Housing) follow the same template later. Remaining identity operator endpoints are mechanical copies.
- Services must be unreachable directly (bind `4040`/`4041` to `127.0.0.1` in dev, drop in prod), otherwise the trust model is spoofable.

## Current state (verified in code)

| Component | Reality |
|---|---|
| Gateway router | `config/routes.yaml` -> strict `LoadRoutes` validation -> `proxy.NewProxy(cfg.Routes)` -> longest-prefix `httputil.ReverseProxy` routing. Partner prefixes are preserved; ordinary service prefixes are stripped as configured. |
| Gateway middleware | `Metrics -> PartnerAuth -> JwtAuth -> campus limiter -> proxy`; partner auth has its own per-key limiter and skips the campus limiter. Public routes bypass JWT and campus limiting; internal paths are blocked at the edge. |
| Gateway config | `ROUTES_CONFIG_PATH` selects the routes file (default `config/routes.yaml`). The Identity introspection base URL is derived from the `/api/v1/identity` route; `IDENTITY_URL`/`HOUSING_URL` are no longer proxy-routing inputs. |
| Gateway tests | `api-gateway/cmd/server/main_test.go`, `internal/config/routes_test.go`, `internal/middleware/ratelimit_test.go`, and `internal/proxy/director_test.go` cover routing, auth, and limit behavior. |
| Identity internal | `POST /identity/internal/partner-keys/introspect` is done, guarded by `X-Internal-Api-Token`, returns `{companyId,campusId,keyId}`, 404 for unknown/revoked/inactive. |
| Identity partner routes | Registered for operator list/create/update/offboard. Partner handlers trust only Gateway-injected tenant headers; they do not parse `X-API-Key`. |
| Operator lifecycle | Partner-specific handler/service/repository support list, create, update, and offboard; transactions keep user, roster, session, and outbox changes consistent. |
| Housing partner shifts | `GET /api/v1/partner/shifts` is registered in Housing and scopes results through `housekeeper_assignments.partner_company_id`. |
| Reusable platform | `auth.HashPassword`, `auth.WorkerRole*`, `httpmw.*`, `problem.Respond`/`RespondValidation`. |
| Errors | Identity has `Problem`/`ValidationProblem`, `ErrUserAlreadyExists`, `ErrInvalidInput`. Housing has an `AppError` pattern to copy the shape of (not the code). |

## 1. End-to-end target flow

```
                         ┌──────────────────────── API gateway ────────────────────────┐
 Partner ──X-API-Key──▶  │ JwtAuth? no ─▶ PartnerAuth ─▶ key cache ─▶ inject X-Partner-* ─▶│─┐
 (curl/SDK)              │   │           (sha256, TTL 30–60s)  │ miss        │            │ │
                         │   │                                ▼             │            │ │
                         │   │              POST identity /identity/internal/partner-keys/introspect
                         │   │              X-Internal-Api-Token, {keyHash}
                         │   │              200 -> cache | 404 -> 401 | 5xx/timeout -> 503
                         │   └──────────── 429 rate-limit after resolve ────┘            │ │
                         └───────────────────────────────────────────────────────────────┘ │
                                                                                              ▼
                         ┌─ identity ─────────────────────────┐   ┌─ housing (later) ────────┐
                         │ /partner/operators                  │   │ /partner/shifts          │
                         │ trusts X-Partner-* headers          │   │ same trust model         │
                         │ handler -> service -> repo -> outbox│   │                          │
                         └─────────────────────────────────────┘   └──────────────────────────┘
```

---

## 2. Reusable code map (use before writing anything new)

### platform/go
- `httpmw.RequestIDMiddleware`, `httpmw.CORSMiddleware` - already used by gateway/services.
- `problem.Respond`, `problem.RespondValidation`, `problem.WriteBody` - all problem JSON.
- `auth.HashPassword` (bcrypt), `auth.WorkerRoleHousekeeperOperator` + `Valid/IsOperator`.
- `db.ToPgx5URL` (migrations only).
- Not used on this path: `grpcx` (Housing->Identity gRPC stays as is).

### identity (reuse in the new partner handler/service)
- `model.User`, `ErrUserAlreadyExists`, `ErrInvalidInput`, `StatusActive`, `RoleWorker`.
- `repository.UserRepository.CreateUserWithOutbox` - transactional insert + `user.created` outbox event + unique-violation mapping. This is the create primitive for an operator.
- `repository.CheckEmailOrPhoneExists`, `FindMeByID`.
- `service.splitFullName` (not used - partner sends `firstName`/`lastName` directly), `bcrypt` pattern from `Register`.
- `internal/partner/generated.go` types + `ApiKeyAuthScopes` const; regenerate with `make gen-go-public`.
- Extend `internal/model/errors.go` with `ErrEmailConflict -> 409` rather than a new taxonomy.

### housing (copy the pattern, not the code)
- `model/error.go` `AppError` + `handler/error.go` `writeServiceError` shape.
- `handler/problem.go` `RespondValidationProblem` with field-level errors.
- `handler/middleware.go` `accountFrom(c)` -> mirror as `partnerFrom(c)` in identity.

### gateway tests
- Reuse `setupGatewayTestEnv`, `capturedUpstreamReq`, `signTestJWT`, `assertProblemJSON`.

---

## 3. Phased plan with diagrams

### Phase A - Gateway partner auth (resolver + cache + strip + inject + 429 + guards)

Steps:
1. **Config**: read `InternalApiToken` from `INTERNAL_API_TOKEN_PATH` (already mounted secret; do not add a key to `.env.docker`). Fail fast if empty. Ensure compose sets `INTERNAL_API_TOKEN_PATH=/run/secrets/internal_api_token` for the gateway.
2. **Resolver** (`internal/middleware/partner.go`):
   - In the current wiring, `PartnerAuth` wraps `JwtAuth` and intercepts `/api/v1/partner/*`; ordinary paths pass through to JWT verification.
   - Strip `X-API-Key` and all `X-Partner-*` from the incoming request first (keep `JwtAuth`'s `X-User-*` strip).
   - Missing key -> `401 missing_api_key` (problem JSON).
   - `h = sha256(key)` -> cache lookup.
   - Miss -> `POST {IDENTITY_URL}/identity/internal/partner-keys/introspect`, header `X-Internal-Api-Token`, body `{"keyHash": hex(h)}`, timeout 2s.
   - 200 -> cache + inject `X-Partner-Company-Id`, `X-Partner-Campus-Id`, `X-Partner-Key-Id`.
   - 404 -> `401 invalid_api_key`. 5xx / timeout / unreachable -> `503 upstream_unavailable` (fail-closed, upstream not called).
3. **Cache** (`internal/partnercache`): plain TTL map, mutex-guarded, bounded size (e.g. 10k entries, evict oldest), value `{companyId,campusId,keyId}`, TTL configurable 30-60s. Injectable clock for tests.
4. **Inject**: set `X-Partner-*` on the upstream request (in `PartnerAuth` after resolve, or in `proxy/director.go`).
5. **Rate limit** (`internal/ratelimit`): in-memory token bucket per gateway node, keyed by `keyId` (post-resolve) or hex hash; `429` + `Retry-After`; both partner surfaces share the budget.
6. **Guards**: `/api/v1/(identity|housing)/internal/*` -> `404` at the edge for all auth modes.

Request lifecycle:

```
incoming
  |
  +- /healthz or /identity/auth/* --> JwtAuth (public pass-through or bearer)
  |
  +- /api/v1/partner/... --> strip X-API-Key & X-Partner-*
  |                          |
  |                          +- no key ------------> 401 (problem)
  |                          v
  |                       sha256 -> TTL cache --hit--> inject X-Partner-*
  |                          | miss                     |
  |                          v                          v
  |                       introspect --200--> cache+inject --> director --> svc
  |                          | 404 --> 401
  |                          | 5xx/timeout --> 503 (fail-closed)
  |                          v
  |                       rate limiter --over--> 429 + Retry-After
  |
  +- /api/v1/(identity|housing)/internal/* --> 404
```

Tests (reuse the existing harness):
- valid key: 200, `X-Partner-*` injected, `X-API-Key` absent upstream, `X-Internal-Api-Token` never forwarded.
- missing / invalid / revoked key: 401, upstream not hit.
- introspect 5xx or timeout: 503, upstream not hit, problem JSON + `X-Request-Id`.
- cache hit: introspect called once for N requests; expiry after TTL (fake clock).
- spoofed `X-Partner-Company-Id` stripped.
- rate limit: 429 + `Retry-After`.
- internal paths: 404.
- no regression: bearer routes, login/register/health stay as before.

Files: `api-gateway/internal/config/config.go`, `internal/middleware/partner.go`, `internal/partnercache/*`, `internal/ratelimit/*`, `internal/proxy/{proxy,director}.go`, `cmd/server/main.go`, `cmd/server/*_test.go`.

---

### Phase B - Identity: `POST /operators` (first partner endpoint)

Steps:
1. **Contract prep** (before generating from `openapi.public.yaml`):
   - `OperatorCreateRequest`: `additionalProperties: false`; `firstName/lastName` 1..70; `password` 8..72; `email` <=254 unique.
   - Keep `422` field errors (`ValidationProblem`).
   - Run `make gen-go-public` to refresh `internal/partner/generated.go`.
2. **Handler** (`internal/handler/partner_operator.go`): `PartnerHandler` implementing `partner.ServerInterface`.
   - `tenant := partnerFrom(c)` from `X-Partner-Company-Id` / `Campus-Id` / `Key-Id`; missing -> 401 (defense, should not happen behind the gateway).
   - `ShouldBindJSON`; map errors: duplicate -> `409 email_conflict`, invalid -> `422` `ValidationProblem`; else 500.
   - Never read `X-API-Key`.
3. **Service** (`internal/service/partner.go`): `CreateOperator(ctx, tenant, input)`:
   - `CheckEmailOrPhoneExists` -> `ErrUserAlreadyExists` if present.
   - `auth.HashPassword`.
   - `model.User{Role: worker, WorkerRole: housekeeper_operator, Status: active, CampusID: tenant.CampusID, Affiliation: um6p (default), FirstName, LastName, Email, Phone}`.
   - `CreateUserWithOutbox(user, event payload)` (reuse) with an `operator.created` event.
   - `FindMeByID` -> map to `partner.Operator`.
4. **Wiring** (`cmd/server/main.go`): register both generated servers:
   - Internal: `handler.RegisterHandlersWithOptions(router, authHandler, {BearerAuth, InternalApiToken})`.
   - Partner: `partner.RegisterHandlersWithOptions(router, partnerHandler, { no auth })`.
   - Confirm base paths (gateway strips `/api/v1`; identity `partner` registrar expects the path in the YAML). Verify with a test.
5. **Context helper**: `partnerFrom(c)` returning a `PartnerContext{CompanyID,CampusID,KeyID}`.
6. **Error mapping**: `ErrUserAlreadyExists -> 409`, `ErrInvalidInput -> 422` (field), unknown -> 500 `internal_error`.

Create-operator sequence:

```
Partner -> GW(PartnerAuth injects headers) -> POST /partner/operators
                                   |
                       PartnerHandler.Create
                                   | tenant from X-Partner-Campus-Id
                                   v
                 PartnerService.CreateOperator
                 +- CheckEmailOrPhoneExists --exists--> 409
                 +- HashPassword (bcrypt)
                 +- User{Role:worker, WorkerRole:housekeeper_operator,
                 |       Status:active, CampusID:tenant.CampusID}
                 +- CreateUserWithOutbox --tx--> users + outbox_events
                                   |
                       FindMeByID -> partner.Operator (201)
```

Tests (`httptest`, fake repo):
- 201 with header-injected tenant; operator is `worker`/`housekeeper_operator`/`active`/company campus.
- 409 duplicate email.
- 422 bad email, short password, empty names.
- 401 when partner headers are missing.
- outbox event written; response never contains password.
- one live curl through compose (optional manual).

---

### Phase C - Remaining identity operator endpoints (copy the pattern)

`GET /operators`, `PUT /operators/{id}`, `DELETE /operators/{id}`.

Roster tenancy:

```
partner_operators(user_id PK, company_id, offboarded_at)
users(id) <-- roster row

Operator(id) is visible only if a roster row exists
  WHERE company_id = tenant.CompanyID AND offboarded_at IS NULL.
PUT/DELETE must 404 when the operator is not on this company's roster.
```

Steps:
- `repository.PartnerOperatorRepository`: `ListByCompany`, `Add`, `Offboard`.
- Service methods + the already-generated handler methods.
- `DELETE`: `Offboard` + `RevokeAllByUserID` (reuse session repo), idempotent 204.
- Tests: tenant isolation (company A cannot see B), 404 out-of-roster, idempotent delete.

---

### Phase D - Housing partner shifts (implemented)

- Housing registers `GET /api/v1/partner/shifts` with its generated partner
  handler and reads the tenant headers injected by the Gateway.
- The repository scopes shifts through
  `housekeeper_assignments.partner_company_id = companyID`; optional date and
  operator filters do not replace the company filter.
- The route is declared before the broader partner route by longest-prefix
  sorting in the Gateway. Its empty `strip_prefix` preserves the full public
  contract path. No second API-key validator was added in Housing.
- See `partner-api-implementation-walkthrough.md` for the request path and
  `partner-public-api-testing.md` for an end-to-end request example.

---

## 4. Sequencing, risks, definition of done

Order: **A** (unblocks everything) -> **B** (reference slice) -> **C** (mechanical) -> **D** (parallel). Ship A + B together so one realistic end-to-end flow is proven.

Risks:
- Identity currently reachable on `0.0.0.0:4040` - bind loopback now, or a client can spoof `X-Partner-*` by calling identity directly.
- Route configuration drift (wrong upstream, strip prefix, or prefix overlap) - validate the YAML and keep proxy/integration tests for partner paths.
- Introspection outage must be **fail-closed (503)**, never fail-open.
- Public contract drift - fix `additionalProperties`/bounds before generating.

Definition of done:
- A: gateway tests green (resolver, cache hit/expiry, fail-closed, 429, strip/inject, internal-path block); no `X-API-Key` or `X-Internal-Api-Token` reaches upstream.
- B: `POST /api/v1/partner/operators` via gateway returns 201 with a tenant-scoped worker; 409/422 correct; identity partner tests green; one live curl passes.
- C: reads/updates are tenant-scoped; offboarding is tenant-scoped and
  idempotently returns `204` for unknown or out-of-roster IDs.
- D: Housing shifts are scoped by `partner_company_id` and preserve the public path through the Gateway.

---
.

## DONE FROM THE PLAN - Phase A (gateway partner auth)

Date: 2026-12-03. Scope: Phase A only. Identity (Phase B) is **not** started; the gateway now authenticates the partner surface and forwards to upstreams as designed.

### What was built

1. **Config** (`api-gateway/internal/config/config.go`)
   - Reads `InternalApiToken` via `platformconfig.GetenvSecret("INTERNAL_API_TOKEN")`, i.e. from `INTERNAL_API_TOKEN_PATH` (the secret compose already mounts) or the env var. Fails fast if missing or shorter than 32 bytes.
   - Partner tunables are documented in `api-gateway/.env.example`: `PARTNER_RATE_LIMIT_PER_MIN`, `PARTNER_KEY_MAX_LEN`, `PARTNER_KEYSET_REFRESH`, `PARTNER_KEYSET_TIMEOUT`, `PARTNER_KEYSET_MAX_STALENESS`. (This section originally listed a per-key cache and a per-IP pre-auth budget; both were replaced by the key snapshot described below.) No `.env.docker` key is added for the token; it stays a mounted secret.

2. **Introspection client** (`internal/partnerintrospect`)
   - `POST {IDENTITY_URL}/identity/internal/partner-keys/introspect` with `X-Internal-Api-Token`, body `{"keyHash": hex(sha256(key))}`.
   - `200` -> `Key{CompanyID,CampusID,KeyID}`; `404` -> `ErrKeyNotFound`; anything else / transport error / timeout / bad body -> `ErrUnavailable` (fail-closed).
   - `HashKey(raw)` helper for lowercase-hex SHA-256.

3. **TTL cache** (`internal/partnercache`)
   - Plain mutex-guarded TTL map, bounded size, evict-soonest-to-expire on overflow (so random-key floods stay bounded). Injectable clock for tests.

4. **Rate limiter** (`internal/ratelimit`)
   - In-memory token bucket per key (keyed by `KeyID`), `Retry-After` computed from refill rate. Per gateway node, as decided.

5. **PartnerAuth middleware** (`internal/middleware/partner.go`)
   - Runs at the top level, wrapping `JwtAuth`.
   - Non-partner paths pass through untouched.
   - For `/api/v1/partner/*`: read `X-API-Key` **first**, then strip the key, every `X-Partner-*`, and `X-Internal-Api-Token`/`X-Internal-Token`; 404 internal paths; 401 missing key; cache lookup then introspection; 401 invalid key; **503 fail-closed** when introspection is down; 429 + `Retry-After` over budget; finally inject `X-Partner-Company-Id` / `Campus-Id` / `Key-Id`.
   - All errors are RFC 9457 `application/problem+json` with `X-Request-Id`.

6. **Routing & guards**
   - `proxy.go`: added `/api/v1/partner/shifts` -> housing and `/api/v1/partner` -> identity (shifts first so it wins over the broader prefix).
   - `JwtAuth`: partner paths bypass bearer auth; `/api/v1/{identity,housing}/internal/*` returns 404 at the edge.
   - `cmd/server/main.go`: wires `PartnerAuth(PartnerDeps{client,cache,limiter}, JwtAuth(...))`.

### Runtime flow as implemented

```
request
  -> PartnerAuth
       non-partner            -> JwtAuth (public / bearer / internal 404) -> proxy
       partner + no key       -> 401
       partner + key          -> sha256 -> cache? -> introspect
                                   200 -> inject X-Partner-* -> JwtAuth(bypass) -> director -> svc
                                   404 -> 401
                                   5xx/timeout -> 503 (fail-closed)
                               -> rate limiter -> 429 + Retry-After
```

### Tests added (all passing)

- `internal/partnercache`: TTL expiry, bounded eviction, delete.
- `internal/ratelimit`: burst then refill, per-key isolation.
- `internal/partnerintrospect`: request shape + token, 200 parse, 404, 500, hash correctness.
- `internal/middleware/partner_test.go`: happy path injection + spoof stripped + key/internal-token not forwarded; missing key; invalid key; fail-closed 503 (typed and wrapped errors); cache hit; 429; non-partner passthrough.
- `internal/middleware/auth_test.go`: internal paths blocked (404); partner routes bypass bearer.
- `internal/config`: missing token, short token, token-from-file, partner overrides.
- `cmd/server/main_test.go` (integration through the real stack): valid key injects tenant headers and strips key; missing/invalid key 401; introspection down 503 with upstream not hit; cache hit (1 call for 3 requests); internal paths 404; `/partner/shifts` routes to housing.

Command: `cd api-gateway && go test ./...` -> all packages `ok`. `go vet ./...` clean. `gofmt` clean (except the pre-existing, untouched `cmd/server/main_test.go`).

### Live E2E check (against the running compose identity)

Built the new binary, pointed it at the live identity with the mounted token, seeded one throwaway partner key:

- no key -> `401 application/problem+json`
- bad key -> `401`
- **valid key -> resolved through the real introspection endpoint**, gateway passed it upstream (identity returned its default `404 page not found` because Phase B endpoints do not exist yet)
- `POST /api/v1/identity/internal/partner-keys/introspect` -> `404` at the edge ("internal path blocked")

Test rows were deleted afterwards; the DB is back to 0 partner companies / 0 keys. No changes to `platform/go`, identity, or housing.

### Notes / follow-ups carried into the next phases
- Phase A does not create working partner endpoints by itself; until Phase B lands, a valid key reaches identity/housing and gets their normal 404.
- Rate limiting is per gateway node (accepted). If more replicas are added later, revisit for shared state.
- Identity is still published on `0.0.0.0:4040`; binding it to loopback remains required before trusting `X-Partner-*` in practice (Phase B step).
- Not done here (by design): Phase B (`POST /operators`), Phase C (remaining operator endpoints), Phase D (housing shifts), and the `openapi.public.yaml` cleanup.

---

## DONE FROM THE PLAN - Phase B (identity `POST /operators`, first partner endpoint)

Date: 2026-12-03. Scope: Phase B, the reference vertical slice. Phases C (list/update/offboard) and D (housing shifts) are stubbed/not started.

### What was built

1. **Domain model** (`internal/model/operator.go`)
   - `PartnerContext{CompanyID,CampusID,KeyID}` (the tenant the gateway injects).
   - `OperatorCreateInput`, `Operator` (partner-facing shape), and errors `ErrOperatorEmailConflict`, `ErrOperatorNotFound`, `ErrOperatorInvalid`.

2. **Repository** (`internal/repository/partner_operator.go`)
   - `CreateOperatorWithOutbox`: one transaction that inserts the `users` row (role `worker`, `worker_role housekeeper_operator`, status `active`, the tenant's campus), the `partner_operators` roster row, and an `operator.created` outbox event. Reuses the existing `mapUserWriteError` so a duplicate email maps to `ErrUserAlreadyExists`.
   - `FindOperator`: returns an operator only if it is on the given company's active roster (for Phase C).

3. **Service** (`internal/service/partner.go`)
   - `NewPartnerService` + `CreateOperator` (reuses `auth.HashPassword`, defaults affiliation to `um6p`, encodes the outbox payload with the tenant). Maps `ErrUserAlreadyExists` -> `ErrOperatorEmailConflict`. Never trusts client identity; the campus comes from the tenant.

4. **Handler** (`internal/handler/partner_operator.go`)
   - `PartnerHandler` implements the generated `partner.ServerInterface` (still generated from `openapi.public.yaml`).
   - `partnerFrom(c)` reads `X-Partner-Company-Id` / `Campus-Id` / `Key-Id`; missing tenant -> `401`. **Never reads `X-API-Key`.**
   - `OnboardPartnerOperator`: bind -> validate (names 1..70, valid email normalized, password 8..72, phone 1..20) -> service -> `201` with the `partner.Operator` shape. `409` on email conflict, `422` on validation, `500` hides internals.
   - `ListPartnerOperators` / `UpdatePartnerOperator` / `OffboardPartnerOperator` return `501 not_implemented` for Phase C.

5. **Wiring** (`cmd/server/main.go`)
   - `partner.RegisterHandlersWithOptions(router, partnerHandler, {BaseURL:"", no auth middleware, CustomErrorHandler})` alongside the existing internal/public registrations. The gateway authenticates; identity trusts `X-Partner-*`.

6. **Gateway path fix (found during live E2E)**
   - Identity registers partner routes at the contract path `POST /api/v1/partner/operators`, but the gateway director stripped `/api/v1` for every route, so the upstream saw `/partner/operators` and 404'd.
   - Added `stripV1 bool` to `proxy.route`: existing routes stay `true`; the two partner routes are `false`, so `/api/v1/partner/...` is forwarded verbatim (matches the public contract). Director test updated.

7. **Compose fix (found during live E2E)**
   - `identity-migrate` could not start: it loads full config and needs the token. Restored `INTERNAL_API_TOKEN_PATH` and the `internal_api_token` secret to the `identity-migrate` service.

### Flow as implemented

```
Partner --X-API-Key--> GW PartnerAuth (resolve, inject X-Partner-{Company,Campus,Key}-Id)
                          --> identity POST /api/v1/partner/operators
                                partnerFrom(c) -> tenant
                                ShouldBindJSON + validate -> 422
                                PartnerService.CreateOperator
                                  HashPassword (bcrypt)
                                  tx: users(worker/housekeeper_operator/active/campus)
                                      + partner_operators(user, company)
                                      + outbox operator.created
                                -> 201 operator
                                duplicate email -> 409 | bad body -> 422 | db error -> 500
```

### Tests added (all passing)

- `internal/handler/partner_operator_test.go`: 201 with worker role/active/tenant campus and outbox tenant; no password leak; 409 conflict; 422 for invalid JSON, missing name, bad email, short password, overlong name (and repo not called); 401 for missing company/campus; 500 hides internals; email normalization.
- Gateway `director_test.go` / `main_test.go`: partner paths forwarded with `/api/v1` preserved; existing routes still stripped.

Commands:
- `cd services/identity/api && go test ./...` -> handler package `ok`.
- `cd api-gateway && go test ./...` -> all packages `ok`.
- `go vet` clean in both.

### Live E2E (through the gateway, against the rebuilt identity container)

Recreated the identity image + container, ran the gateway binary against it with a seeded partner key (company on campus 2):

- valid key `POST /api/v1/partner/operators` -> **201** `{"id":26,"...","status":"active"}`.
- duplicate email -> **409** (problem JSON, code `user_already_exists`).
- spoofed `X-Partner-Campus-Id: 999` -> ignored; operator created on the real campus **2**.
- bad key -> **401**.
- DB checks: both operators `role=worker`, `worker_role=housekeeper_operator`, `status=active`, `campus_id=2`; roster rows for the company; two `operator.created` outbox events (pending).
- **Credential check**: the new operator can log in via `/identity/auth/login` (200) and is rejected with a wrong password (401).

All test rows (users, roster, outbox, key, company) were deleted afterwards; partner tables are back to 0.

### Files
- Added: `internal/model/operator.go`, `internal/repository/partner_operator.go`, `internal/service/partner.go`, `internal/handler/partner_operator.go`, `internal/handler/partner_operator_test.go`.
- Changed: `cmd/server/main.go`, gateway `internal/proxy/{proxy,director}.go`, `internal/proxy/director_test.go`, `cmd/server/main_test.go`, `infra/compose/docker-compose.yml` (migrate secret).

### How to test it
See [`partner-public-api-testing.md`](./partner-public-api-testing.md) for
step-by-step terminal (`curl`) and Postman instructions, including seeding a
demo partner key, the `201`/`409`/`422`/`401`/`429` cases, tenant-spoof checks,
DB verification, and cleanup.

### Follow-ups for the next phases
- Historical at the time of Phase B: Phase C's three `501` stubs were later filled; they now use `FindOperator`, `PartnerOperatorRepository.ListByCompany`, and transactional `Offboard`/session revocation.
- The rest of the public contract already carries `additionalProperties: false` and the same bounds, so no spec change was needed for this endpoint.
- Identity is still published on `0.0.0.0:4040`; bind to loopback before relying on the trust model in shared environments.

---

## DONE FROM THE PLAN - Phase C (list / update / offboard operators)

Date: 2026-12-04. Scope: Phase C only. All four operator endpoints now work
through the gateway; no gateway changes were needed because the partner routes
and auth were already generic.

### What was built

1. **Model** (`internal/model/operator.go`)
   - `OperatorUpdateInput{FirstName,LastName,Email,Phone,Password}`.
   - `Password` is `*string` (nil = keep the current hash); `Phone` is `*string`
     (nil = clear it), matching the public contract's full-replace `PUT`.

2. **Repository** (`internal/repository/partner_operator.go`)
   - `ListByCompany`: joins `partner_operators`, filters
     `company_id = tenant AND offboarded_at IS NULL`, newest first. Returns an
     empty slice (not nil) so the handler serializes `[]`.
   - `UpdateOperator`: one transaction that updates only a row on the company's
     active roster (`UPDATE ... WHERE id = $1 AND EXISTS (roster row)`);
     `RowsAffected() == 0` -> `ErrOperatorNotFound`. `password_hash` uses
     `COALESCE($7::text, u.password_hash)` so an omitted password is preserved.
     When a new password is supplied, the operator's sessions are revoked in the
     same transaction.
   - `OffboardOperator`: idempotent, tenant-scoped transaction. It only touches a
     roster row for this company; `offboarded_at = COALESCE(offboarded_at, now())`
     so a retry keeps the original timestamp. It then sets
     `users.status = 'suspended'` (the enum has no `inactive`) and revokes all
     active sessions. A user that is not on this company's roster is a no-op, so
     a cross-tenant `DELETE` cannot suspend or revoke another tenant's operator.
   - Session revocation lives in the same transaction rather than a separate
     `SessionRepository.RevokeAllByUserID` call, so profile/status/roster can
     never commit without the revocation (or vice versa).

3. **Service** (`internal/service/partner.go`)
   - `ListOperators`, `UpdateOperator` (bcrypt-hashes a supplied password and
     requests revocation only then), `OffboardOperator` (unknown/out-of-roster
     ids are a successful no-op). Duplicate email -> `ErrOperatorEmailConflict`.

4. **Handler** (`internal/handler/partner_operator.go`)
   - `GET` -> `200` array of `partner.Operator`.
   - `PUT /{operatorId}` -> `200`, `404` for out-of-roster/unknown ids, `409` on
     email conflict, `422` on invalid bodies.
   - `DELETE /{operatorId}` -> `204` always, including unknown, already
     offboarded, and other tenants' ids (the contract is idempotent; this is
     where it intentionally differs from the earlier plan line saying DELETE
     should 404).
   - Bodies are decoded with `json.Decoder.DisallowUnknownFields()` and a
     trailing-data check, so the contract's `additionalProperties: false` is
     enforced (`422`). All three methods return `Cache-Control: no-store`.
   - `partnerFrom(c)` still returns `401` when the gateway headers are missing;
     `X-API-Key` is never read.

### Tests

`internal/handler/partner_operator_test.go` extended (all green):

- list: tenant id passed through, active/suspended -> `active`/`inactive`, no
  password in the body, empty roster is `[]`, missing tenant is `401`.
- update: tenant id + path id passed through, names trimmed and email
  normalized, omitted password keeps the hash and does not revoke, supplied
  password is hashed and revokes sessions, `404` out-of-roster, `409` conflict,
  `422` for invalid JSON/missing name/bad email/short password/overlong
  name/unknown field, `401` missing tenant, `500` hides internals.
- offboard: `204`, tenant id + path id passed through, `500` hides internals,
  `401` missing tenant.

Commands:
- `cd services/identity/api && go build ./... && go vet ./...` -> clean.
- `cd services/identity/api && go test ./...` -> `internal/handler` `ok`.

### Live E2E (gateway -> identity, Postgres in compose)

Ran Identity and the gateway as local binaries against the compose Postgres
(the image rebuild was slow), with two seeded companies/keys (demo company 9,
other company 10, both campus 1).

- `POST` -> **201**, id 29.
- `GET` -> **200**, one operator, no `password` field.
- `PUT` -> **200**, `lastName` and `phone` updated.
- `PUT` with a verified login session -> **200**, and `sessions` active count
  dropped `1 -> 0`; old password **401**, new password **200**.
- cross-tenant `PUT` -> **404**; cross-tenant `GET` -> `[]`; spoofed
  `X-Partner-Company-Id: 9` with the other key -> `[]` (gateway re-injects).
- `PUT` after delete -> **404** (off-roster).
- `PUT` with `"phone": null` -> `200` and `phone_number` is `NULL` in the DB.
- unknown field -> **422**; trailing JSON -> **422**.
- cross-tenant `DELETE` -> **204** and the demo roster row is untouched.
- own `DELETE` -> **204**; `GET` -> `[]`; login -> **403 account_suspended**;
  repeat `DELETE` -> **204**.
- DB after offboard: `users.status = suspended`, `offboarded_at` set, 0 active
  sessions; `partner_operators` keeps the row for audit.
- `GET` with no key -> **401**.

### Files
- Changed: `internal/model/operator.go`, `internal/repository/partner_operator.go`,
  `internal/service/partner.go`, `internal/handler/partner_operator.go`,
  `internal/handler/partner_operator_test.go`.
- No gateway or compose changes.

### How to test it
[`partner-public-api-testing.md`](./partner-public-api-testing.md) now documents
`GET` (3.10), `PUT` (3.11), password rotation/session revocation (3.12), and
`DELETE`/idempotency/cross-tenant behavior (3.13), plus the updated Postman
requests and an importable collection (`partner-postman-collection.json`).

### Lifecycle outbox events (remaining follow-up, completed 2026-12-04)
- `PUT` writes `operator.updated` in the same transaction as the profile update
  and optional password/session rotation. Payload contains operator id, company
  id, first/last name, email, phone, and `passwordChanged`; it never contains a
  password or password hash.
- `DELETE` writes `operator.offboarded` in the same transaction as the first
  offboard's roster, suspended status, and session changes. Payload contains
  operator id, company id, and `status: suspended`.
- Repeat DELETE is not a lifecycle transition and emits no second event.
- Cross-tenant DELETE is a no-op and emits no event.
- Live verification on 2026-12-04: fresh operator id 32 returned `POST 201`,
  `PUT 200`, first `DELETE 204`, and repeat `DELETE 204`; outbox contained exactly
  one `operator.created`, one `operator.updated`, and one `operator.offboarded`.
  All payloads passed the password/password-hash privacy check.

### Follow-ups
- Phase D: wire Housing's `ListPartnerShifts` with the same `partnerFrom(c)`
  trust model; the gateway already routes `/api/v1/partner/shifts` to Housing.
