# Campus++ Public Partner API

Module-focused documentation for the Campus++ public partner API, covering the README requirements for this module (description, instructions, resources/AI, team, project management, stack, schema, features, module accounting, contributions) plus a concise technical reference.

The code exposes **exactly five public partner operations** — `GET`, `POST`, `PUT`, `DELETE` on operators, plus `GET` on shifts — all behind the gateway `X-API-Key` check. This satisfies the endpoint and method requirements of the ft_transcendence "Major: public API to interact with the database" module.

Known gaps:

- No automated endpoint tests for the five operations.
- A newly created operator has no shifts until Housing has a `housekeeper_assignments.partner_company_id` row; only seed code writes it today.

Internal/gateway-only routes (e.g. the Identity keyset poll) and admin JWT routes are excluded.

## Description

**Project name:** Campus++ (`campusplusplus`) — a campus and housing management platform built as Go microservices.

**Module goal:** expose a narrow, secure, database-backed HTTP API for outsourced cleaning companies to manage their operator roster and read their operators' daily cleaning shifts.

**Overview:** A partner authenticates with one tenant API key (`X-API-Key`). The gateway validates the key against a polled snapshot, applies a per-key rate limit, strips spoofed tenant headers and injects trusted `X-Partner-*` headers. Identity serves the operator roster; Housing serves daily shifts. The surface is residence-blind: it never exposes residences, buildings, dorm units, cleaning tasks or supervisor ids, and company/key administration is CLI-only.

Architecture and endpoint diagrams: [public-api-guide.md § Visuals](public-api-guide.md#visuals).

### Key features

- Tenant API-key authentication at the gateway (SHA-256 key hashes, fail-closed snapshot validation, spoofing protection).
- Per-key token-bucket rate limiting (default 60/min) plus a per-IP Nginx limit.
- Operator roster CRUD: create, list, replace, soft offboard (idempotent).
- Daily cleaning shifts read, filtered by date and optional operator id.
- `partnercli` for company/key creation, rotation, revocation and suspension.
- OpenAPI 3.0.3 contracts generating the Go partner server wrappers; RFC 9457 problem responses.
- Security defaults: bcrypt password hashes, no password/hash fields in responses, `Cache-Control: no-store` on successful create/list/update/shifts responses, tenant-scoped SQL with bound parameters.

## Instructions

### Prerequisites

- Docker Engine + Docker Compose plugin, GNU Make, Bash, `curl`.
- Optional for host-side tests/CLI: Go 1.26.12 (`.go-version`).
- No external credentials needed; dev secrets are generated locally.

### Configuration

```bash
make env       # create missing .env files from tracked .env.example templates
make secrets   # generate dev JWT keys, internal tokens and self-signed Nginx certificate
```

Env files: `infra/compose/.env`, `api-gateway/.env`, `services/identity/api/.env`, `services/housing/api/.env`. Secrets are referenced by `*_PATH` variables and never committed.

Partner-relevant variable names:

- Gateway: `IDENTITY_URL`, `INTERNAL_API_TOKEN_PATH`, `ROUTES_CONFIG_PATH`, `PARTNER_RATE_LIMIT_PER_MIN` (`60`), `PARTNER_KEY_MAX_LEN` (`128`), `PARTNER_KEYSET_REFRESH` (`10s`), `PARTNER_KEYSET_TIMEOUT` (`2s`), `PARTNER_KEYSET_MAX_STALENESS` (`5m`).
- Identity/Housing: `DATABASE_URL`, `INTERNAL_API_TOKEN_PATH` / `INTERNAL_TOKEN_PATH`, `JWT_PUBLIC_KEY_PATH`, `JWT_PRIVATE_KEY_PATH` (Identity), `IDENTITY_GRPC_ADDR` / `IDENTITY_DATABASE_URL` (Housing).

### Run

```bash
make up              # single command; add build=1 on first run if images are missing
make seed service=identity
make seed service=housing
```

- The full stack starts with Docker Compose (`make up`, profile `all`).
- Only Nginx publishes host ports (`80`/`443`); the API is served over HTTPS at `https://localhost` (self-signed dev certificate, use `curl -k`).
- Dev seeds create predictable local partner fixtures; never reuse their keys/passwords outside local dev.
- Key lifecycle commands: [public-api-guide.md § Issuing, rotating and revoking keys](public-api-guide.md#issuing-rotating-and-revoking-keys-trusted-cli-not-http).
- Endpoint examples: [public-api-guide.md § Usage examples](public-api-guide.md#usage-examples).
- Tests and smoke procedure: [public-api-guide.md § Testing](public-api-guide.md#testing).

## Resources

### Classic references

- OpenAPI Specification 3.0.3 — <https://spec.openapis.org/oas/v3.0.3>
- RFC 9457: Problem Details for HTTP APIs — <https://www.rfc-editor.org/rfc/rfc9457>
- PostgreSQL Documentation — <https://www.postgresql.org/docs/>
- pgx PostgreSQL driver — <https://pkg.go.dev/github.com/jackc/pgx/v5>
- Gin Web Framework — <https://gin-gonic.com/docs/>
- oapi-codegen — <https://github.com/oapi-codegen/oapi-codegen>
- OWASP API Security Top 10 — <https://owasp.org/API-Security/editions/2023/en/0x11-t10/>
- Nginx documentation — <https://nginx.org/en/docs/>
- Docker Compose documentation — <https://docs.docker.com/compose/>
- Service contracts: `services/identity/contracts/openapi.public.yaml`, `services/housing/contracts/openapi.public.yaml`.

### AI usage

AI assisted with:

1. **Documentation** — drafting and refining this module document and README-facing sections.
2. **OpenAPI contracts** — drafting and reviewing the public partner contracts.
3. **Test ideas and code review support** — suggesting authentication, rate-limit and endpoint test scenarios and reviewing implementation details.

Outputs were reviewed and tested by team members before acceptance; runtime behaviour was checked manually against the running stack.

## Team Information

| Member | 42 login | Responsibilities in this module |
|---|---|---|
| slaissam | `@slaissam` | Identity partner endpoints, key helpers, migrations, partner-company CLI/tests, gateway partner auth/limiter/poller, Nginx partner limit, seed fixtures, OpenAPI contracts, error/security conventions. |
| Hamza | `@ehamza` | Housing partner shifts endpoint, gRPC `partner_company_id` support, intentional removal of the assignment/spec surface, OpenAPI spec coordination. |
| a-bousfiha | `@abousfih` | Public OpenAPI contract contributions (git history). |
| abafahmi | `@abafahmi` | Not involved in this module. |
| Kawtar Bouarfa | `@kbouarfa` | Not involved in this module. |

## Project Management

- **Organization:** Jira tickets (`SCRUM-XX` in branches/PRs), branches `type/SCRUM-XX-slug`, GitHub pull requests with a checklist for layer boundaries, contract-first updates (`make gen`), migrations, ADRs and local lint/tests. `.github/CODEOWNERS` assigns reviewers by area.
- **Task distribution:** work split across Identity (roster/auth data), Housing (shifts), API gateway (key auth/rate limiting) and the public OpenAPI contracts; contract changes require contract-owner sign-off.
- **Tools:** Jira, GitHub Issues/PRs, PR template, CODEOWNERS, Makefile targets.
- **Communication:** Discord for resources and environment coordination.

## Technical Stack

| Layer | Technologies | Purpose |
|---|---|---|
| Backend | Go 1.26.12; Gin v1.12.0; oapi-codegen wrappers; pgx v5.11.0; golang-migrate; Go HTTP gateway middleware | Identity (companies, keys, users, roster) and Housing (assignments, shifts) REST services behind a central API gateway enforcing partner auth and rate limits. |
| Database | PostgreSQL (`campus_identity`, `campus_housing`) | Chosen for ACID transactions, constraints/enums and relational modeling. Operator lifecycle writes `users`, `partner_operators`, sessions and outbox events atomically; enums/checks model states; FKs model rosters. Housing holds external ids (`partner_company_id`, `user_id`, `operator_id`) with no cross-DB FKs. |
| Auth/crypto | SHA-256 key hashes (`BYTEA`), bcrypt passwords (`golang.org/x/crypto`), internal API token | Keys/passwords are never stored in plaintext or returned by the API. |
| Contracts/errors | OpenAPI 3.0.3, generated Go servers, RFC 9457 `application/problem+json` | Contract-first endpoints and consistent errors across gateway and services. |
| Infrastructure | Docker Compose, Nginx TLS reverse proxy, Makefile | Single-command deployment; Nginx is the only port-publishing service; HTTPS at the edge, plain HTTP inside `app_net`. |

**Major choice justifications:** microservices keep Identity (accounts/keys/roster) and Housing (shifts) separate; gateway auth/rate limiting runs once at the edge and fails closed; snapshot polling removes per-request calls to Identity; PostgreSQL provides transactional/relational integrity for roster and offboarding flows.

## Database Schema

`partner_companies`, `partner_api_keys`, `partner_operators`, `users` and `sessions` live in Identity; `housekeeper_assignments` and `cleaning_shifts` live in Housing. Housing's `user_id`/`operator_id` and `partner_company_id` are external ids (no cross-DB FK).

```mermaid
erDiagram
    partner_companies ||--o{ partner_api_keys : "company_id"
    partner_companies ||--o{ partner_operators : "company_id"
    users ||--o{ partner_operators : "user_id"
    users ||--o{ sessions : "user_id"
    partner_companies ||..o{ housekeeper_assignments : "soft link partner_company_id"
    housekeeper_assignments ||--o{ cleaning_shifts : "user_id = operator_id"

    partner_companies {
        bigint id PK
        text name UK
        integer campus_id FK
        text status "active | suspended"
        timestamptz created_at
    }
    partner_api_keys {
        bigint id PK
        bigint company_id FK
        bytea key_hash UK
        text label
        timestamptz last_used_at
        timestamptz revoked_at
    }
    partner_operators {
        integer user_id PK
        bigint company_id FK
        timestamptz created_at
        timestamptz offboarded_at
    }
    users {
        integer id PK
        citext email UK
        text phone_number UK
        text role
        text worker_role
        text status "active | suspended"
        text password_hash
        integer campus_id FK
    }
    sessions {
        integer id PK
        integer user_id FK
        bytea token_hash
        timestamptz expires_at
    }
    housekeeper_assignments {
        serial id PK
        integer user_id "Identity user id"
        integer residence_id FK
        bigint partner_company_id "Identity company id"
        timestamptz created_at
    }
    cleaning_shifts {
        serial id PK
        integer operator_id "Identity user id"
        integer supervisor_id
        integer campus_id FK
        date shift_date
        time start_time
        time end_time
        cleaning_shift_status status
    }
```

| Database | Table | Key fields / notes |
|---|---|---|
| Identity | `partner_companies` | `id BIGSERIAL`, `name TEXT UNIQUE`, `campus_id`, `status` (`active`/`suspended`), `created_at`. Owns keys and roster rows. |
| Identity | `partner_api_keys` | `id BIGSERIAL`, `company_id FK`, `key_hash BYTEA UNIQUE` (SHA-256), `label`, `last_used_at` (not maintained), `revoked_at`. |
| Identity | `partner_operators` | `user_id PK`, `company_id FK`, `created_at`, `offboarded_at` (soft offboarding). |
| Identity | `users` | `id`, `email CITEXT UNIQUE`, `phone_number UNIQUE`, `role`, `worker_role`, `status`, `password_hash`, `campus_id`. Operators are `worker` / `housekeeper_operator`; offboarding stores `suspended`. |
| Identity | `sessions` | `id`, `user_id FK`, `token_hash`, `expires_at`; revoked on password rotation/offboarding. |
| Identity | `outbox_events` | `aggregate_id`, `event_type`, `payload`, `status`; `operator.created`/`updated`/`offboarded` written in the roster transaction. |
| Housing | `housekeeper_assignments` | `id`, `user_id UNIQUE`, `residence_id FK`, `partner_company_id` (nullable external company id). |
| Housing | `cleaning_shifts` | `id`, `operator_id`, `supervisor_id`, `campus_id`, `shift_date`, `start_time`, `end_time`, `status` (`planned`/`in_progress`/`completed`/`cancelled`). |

## Features List

| Feature | Description | Team member(s) |
|---|---|---|
| Operator roster CRUD API | `POST`/`GET /api/v1/partner/operators`, `PUT`/`DELETE /api/v1/partner/operators/{operatorId}` with validation, tenant scoping, soft offboarding and outbox events. | slaissam |
| Partner shifts read API | `GET /api/v1/partner/shifts`: one day of company-scoped shifts, filtered by `date`/`operatorId`. | slaissam; Hamza (`@ehamza`) |
| Partner API key authentication | Gateway `X-API-Key` validation from SHA-256 snapshot, header stripping, trusted `X-Partner-*` injection, fail-closed `503`. | slaissam |
| Keyset snapshot poller | Periodic internal-token fetch of Identity's partner keyset with ETag and stale/empty-set safeguards. | slaissam |
| Per-key and per-IP rate limiting | Gateway token bucket per `KeyID` (default 60/min) + Nginx `20r/s` per-IP limit; `429` + `Retry-After`. | slaissam |
| Partner company/key CLI | `partnercli` create/list/keys/revoke/suspend/reactivate/delete commands. | slaissam |
| Public OpenAPI contracts | Service-local `openapi.public.yaml` specs generating server wrappers and documenting the five operations. | slaissam; Hamza (`@ehamza`, coordination); a-bousfiha (contract history) |
| Dev seed partner fixtures | Predictable local demo company, key, roster entry, assignment and shift. | slaissam |
| Error and security conventions | RFC 9457 responses, `WWW-Authenticate: ApiKey realm="campus-partner"`, `no-store`, bcrypt, SHA-256, 1 MiB Identity body limit. | slaissam |

## Modules

| Module | Type | Points | Status |
|---|---|---|---|
| Public API to interact with the database | Major | 2 | Implemented (5 endpoints, API key, rate limit, docs); gaps listed below. Other project modules are in the root README. |

**Points for this module:** 2 (Major). Project total claims at least 14 points.

### Justification

The module exposes database-backed operator and shift management across two services through a documented, secured HTTP API: tenant API-key auth, rate limiting, GET/POST/PUT/DELETE coverage, validation, transactional writes/reads, CLI key lifecycle and OpenAPI contracts. It gives cleaning companies programmatic access without manual DB operations.

### How it was implemented

- **Identity** (`services/identity/api`): partner handler/service/repository (`internal/handler/partner_operator.go`, `internal/service/partner.go`, `internal/repository/partner_operator.go`) for roster CRUD, validation, bcrypt, session revocation and outbox events; migrations `0009_partner_companies.up.sql`, `0011_partner_company_name_unique.up.sql`.
- **Housing** (`services/housing/api`): `internal/handler/partner_shifts.go`, `internal/service/cleaning.go`, `internal/repository/cleaning.go` for the company-scoped shifts query.
- **Gateway** (`api-gateway`): `internal/middleware/partner.go`, `internal/partnerkeys`, `internal/ratelimit/partner_ratelimit.go` for snapshot validation, spoofing protection, header injection, rate limiting; `config/routes.yaml` splits shifts to Housing and other partner paths to Identity.
- **Nginx** (`infra/compose/nginx/nginx.conf`): TLS termination, HTTP→HTTPS redirect and `/api/v1/partner/` proxy with per-IP limit.
- **Contracts/CLI:** `services/*/contracts/openapi.public.yaml` generated via `make gen target=go`; `services/identity/api/cmd/partner-company` built as `./partnercli`.

### Subject requirement checklist

| # | Requirement | Status | Evidence |
|---|---|---|---|
| 1 | Interacts with the database through a public API | **Met** | Operator create/update/offboard write `users`, `partner_operators`, sessions and `outbox_events` in Identity transactions (`repository/partner_operator.go`); list/shift endpoints are scoped SQL reads (`repository/cleaning.go`). |
| 2 | Secured with an API key | **Met at gateway; hardening partial** | Gateway enforces `X-API-Key`, hashes it, resolves from snapshot, strips spoofed headers and injects trusted `X-Partner-*` (`middleware/partner.go`). Caveat: services register partner routes with `Middlewares: nil` and trust those headers. |
| 3 | Rate limiting | **Met** | Per-key token bucket default 60/min burst 60 (`ratelimit/partner_ratelimit.go`, `cmd/server/main.go`) + Nginx per-IP `20r/s` burst 40. |
| 4 | Documentation | **Met for implemented endpoints** | Two OpenAPI 3.0.3 contracts + this doc + guide. |
| 5 | At least 5 endpoints covering GET/POST/PUT/DELETE | **Met — exactly 5** | Identity: GET/POST `/operators`, PUT/DELETE `/operators/{operatorId}`. Housing: GET `/shifts`. GET ×2, POST ×1, PUT ×1, DELETE ×1. |

Gaps an evaluator may probe: no read-one/pagination/PATCH on operators; shifts are read-only; no HTTP endpoints for companies, keys or assignments (CLI/seed/DB only).

### Team members

slaissam (`@slaissam`) implemented the Identity endpoints, migrations, CLI, gateway auth/limiter/poller, Nginx limit, seeds, contracts and error/security conventions. Hamza (`@ehamza`) did the Housing partner shifts endpoint, gRPC `partner_company_id` support, the intentional removal of the assignment/spec surface and OpenAPI coordination. a-bousfiha (`@abousfih`) contributed to the OpenAPI contracts. abafahmi and Kawtar Bouarfa were not involved in this module.

## Individual Contributions

Summary; full contribution and challenge record for slaissam is in [ADR 0002 — Partner API contributions and challenges](adr/0002-partner-api-contributions.md).

- **slaissam (`@slaissam`):** Identity partner endpoints, key helpers, partner migrations, partner-company CLI and tests, gateway partner auth/limiter/snapshot poller, Nginx partner limit, seed fixtures, OpenAPI contracts, error/security conventions. Challenges (trust boundary, wrong-key floods, routing/merge conflicts, tenant isolation, invisible shifts) and outcomes: see [ADR 0002](adr/0002-partner-api-contributions.md) and [ADR 0001](adr/0001-partner-api-split.md).
- **Hamza (`@ehamza`):** coordinated the OpenAPI spec with slaissam; added gRPC `partner_company_id` support for the Housing endpoint; intentionally removed the assignment/spec surface; touched the Housing partner shifts handler (git history).
- **a-bousfiha (`@abousfih`):** public OpenAPI contract contributions (git history).
- **abafahmi**, **Kawtar Bouarfa:** not involved in this module.

## Authentication

Key issuance, rotation and revocation are CLI-only: see [public-api-guide.md § Issuing, rotating and revoking keys](public-api-guide.md#issuing-rotating-and-revoking-keys-trusted-cli-not-http).

Send the raw key without a scheme prefix:

```http
X-API-Key: <partner-api-key>
```

Gateway request pipeline (`api-gateway/internal/middleware/partner.go`):

1. Only `/api/v1/partner` and `/api/v1/partner/*` enter partner auth (`middleware/auth.go`).
2. Gateway reads `X-API-Key`, then deletes it plus `X-Internal-Api-Token`, `X-Internal-Token` and all client `X-Partner-*` headers; the raw key is never forwarded.
3. Missing key → `401 missing_api_key`; key longer than `PARTNER_KEY_MAX_LEN` (128) → `401 invalid_api_key`.
4. Validation uses an in-memory snapshot polled from `GET {IDENTITY_URL}/identity/internal/partner-keys/keyset` with `X-Internal-Api-Token` (`api-gateway/internal/partnerkeys`). The internal keyset endpoint is not public.
5. Cold snapshot → `503 upstream_unavailable`; snapshot older than `PARTNER_KEYSET_MAX_STALENESS` (5m) → `503 upstream_unavailable` + `Retry-After: 5`. Failed polls keep the last snapshot; an empty keyset needs two consecutive empty polls to replace a non-empty one.
6. Unknown/revoked/suspended-company key → `401 invalid_api_key`. Valid key → per-key rate limit → gateway injects `X-Partner-Company-Id`, `X-Partner-Campus-Id`, `X-Partner-Key-Id` and routes `/api/v1/partner/shifts` to Housing, other partner paths to Identity.

Handlers never read `X-API-Key`; `partnerFrom` / `partnerTenantFrom` reject missing/invalid tenant headers with `401 unauthorized`.

## Rate limiting

| Aspect | Behaviour |
|---|---|
| Algorithm | In-memory token bucket per gateway process (`api-gateway/internal/ratelimit/partner_ratelimit.go`). |
| Scope | Resolved `partner_api_keys.id` (shared across operators/shifts); Nginx adds per-IP `20r/s` burst 40 for `/api/v1/partner/`. |
| Default | `PARTNER_RATE_LIMIT_PER_MIN=60`, used as both rate and burst → burst 60, refill 1 token/s. |
| Counting | Only after key resolution; invalid keys/cold/stale `503`s bypass it; `perMinute <= 0` allows all. |
| Headers | No success `RateLimit-*` headers; `429` returns `Retry-After` and a `rate_limited` problem body (`"Too many requests for this partner API key."`). |

`instance` is the request path at the gateway (`api-gateway/internal/problem`) and the request URI in services (`platform/go/problem`). Not covered by automated tests (`make test target=gateway` reports no test files).

## Endpoint reference

All endpoints require `X-API-Key` and share `401`, `429`, snapshot `503` and `500` failures. "Direct" `401` means a handler missing-tenant guard if the gateway is bypassed.

### `POST /api/v1/partner/operators`

- **Purpose/source:** create a worker account (`role=worker`, `worker_role=housekeeper_operator`, `status=active`, company campus) and add it to the roster; residence-blind. `OnboardPartnerOperator` → `CreateOperator` → `CreateOperatorWithOutbox`.
- **Body:** `firstName`, `lastName` (trimmed 1–70); `email` (normalized/lowercased, ≤254, `citext` unique); `password` (len 8–72, bcrypt); optional `phone` (≤20, digits/`+`/spaces/`-`/`()` , 7–15 digits). Unknown/trailing JSON → `422` naming the field; Identity body limit 1 MiB.
- **Success:** `201`, `Cache-Control: no-store`, `Operator` object (`id`, `firstName`, `lastName`, `email`, `phone|null`, `status`, `createdAt`).
- **Errors:** `409 user_already_exists` (duplicate email/phone, detail says "email"); `422 validation_failed`; `401`, `429`, `500`.
- **DB:** one transaction inserts `users` (`affiliation=um6p`), `partner_operators` and `operator.created` outbox event.

### `GET /api/v1/partner/operators`

- **Purpose/source:** list the company's active roster newest first (`ListPartnerOperators` → `ListOperators` → `ListByCompany`); no parameters/pagination/read-one.
- **Success:** `200`, `Cache-Control: no-store`, array (`[]` if empty); filter `offboarded_at IS NULL`; non-active user status maps to wire `inactive`.
- **Errors:** `401`, `429`, snapshot `503`, `500`.
- **DB:** `users JOIN partner_operators` scoped by `company_id`, ordered `created_at DESC, id DESC`.

### `PUT /api/v1/partner/operators/{operatorId}`

- **Purpose/source:** full replace on the caller's roster (`UpdatePartnerOperator` → `UpdateOperator` → `UpdateOperator` repository); unknown/other-tenant → `404`.
- **Parameters:** `operatorId` path int64 (bad format → `400`; `<=0` → `404`); body `firstName`, `lastName`, `email` as create; optional/nullable `password` (8–72, rotates + revokes sessions); optional/nullable `phone` (omitted **or** `null` clears it).
- **Success:** `200`, `Cache-Control: no-store`, updated `Operator`.
- **Errors:** `400 bad_request`, `401`, `404 operator_not_found`, `409`, `422`, `429`, `500`.
- **DB:** updates `users` gated by active roster `EXISTS`; `COALESCE` password; revokes sessions on password change; writes `operator.updated` outbox (payload has `passwordChanged` only).

### `DELETE /api/v1/partner/operators/{operatorId}`

- **Purpose/source:** idempotent soft offboarding (`OffboardPartnerOperator` → `OffboardOperator` → repository); unknown/already-offboarded/other-tenant → `204` no cross-tenant effect.
- **Parameters:** path `operatorId` int64 (bad format → `400`; `<=0` → `204`).
- **Success:** `204` no body (no `Cache-Control`).
- **Errors:** `400`, `401`, `429`, `500`; never `404`.
- **DB:** first offboard only: sets `partner_operators.offboarded_at`, `users.status='suspended'`, revokes sessions, writes `operator.offboarded` outbox. `users` row is kept; Housing data untouched.

### `GET /api/v1/partner/shifts`

- **Purpose/source:** list one day of cleaning shifts for the caller's operators (`ListPartnerShifts` chain); read-only, residence-blind.
- **Query:** `date` (`YYYY-MM-DD`, optional; default today in `Africa/Casablanca`); `operatorId` (optional int64; no positivity/roster check). Invalid format → `400`.
- **Success:** `200`, `Cache-Control: no-store`, array ordered by `start_time, id` (`id`, `operatorId`, `shiftDate`, `startTime`, `endTime`, `status`, `campusId`); no status filter.
- **Errors:** `400 validation_failed` (Housing binding), `401`, `429`, snapshot `503`, `500`; no matches → `200 []`.
- **DB:** `cleaning_shifts JOIN housekeeper_assignments ON user_id = operator_id WHERE partner_company_id = <company> AND shift_date = <date> [AND operator_id = <filter>]`. Campus header is parsed then discarded.

## CRUD matrix

| Resource | Create | Read | Update | Delete |
|---|---|---|---|---|
| Operator (`users` + `partner_operators`) | `POST /api/v1/partner/operators` → `201` | `GET /api/v1/partner/operators` (list only) | `PUT /api/v1/partner/operators/{operatorId}` → `200` | `DELETE /api/v1/partner/operators/{operatorId}` → `204` (soft, idempotent) |
| Cleaning shift (`cleaning_shifts`) | not exposed | `GET /api/v1/partner/shifts` (one day, optional operator filter) | not exposed | not exposed |
| Partner company | CLI `create` | CLI `list` | CLI `suspend`/`reactivate` | CLI `delete` |
| API key | CLI `create-key` | CLI `list-keys` | — | CLI `revoke-key` |

## Error format and status codes

Errors are RFC 9457 problem bodies (`application/problem+json`): `{type,title,status,code,detail,instance,requestId}`. Gateway errors always set `X-Request-Id`; service errors use the full request URI as `instance`. Both gateway and service partner `401`s set `WWW-Authenticate: ApiKey realm="campus-partner"`.

```json
{
  "type": "about:blank",
  "title": "Conflict",
  "status": 409,
  "code": "user_already_exists",
  "detail": "An account with this email already exists.",
  "instance": "/api/v1/partner/operators",
  "requestId": "<uuid>"
}
```

| Status | When | `code` values |
|---|---|---|
| `400` | Non-integer `operatorId` path (Identity) / malformed `date`/`operatorId` query (Housing) | Identity `bad_request`; Housing `validation_failed` |
| `401` | Missing/unknown/revoked/suspended/oversized key (gateway); direct missing tenant headers | `missing_api_key`, `invalid_api_key`, `unauthorized` |
| `403` | Not used on partner routes | — |
| `404` | `PUT` unknown/other-tenant operator; unknown partner path after valid key | `operator_not_found`, `not_found` |
| `405` | Wrong method on a registered service path | `method_not_allowed` |
| `409` | Duplicate email or mapped unique violation (incl. phone) | `user_already_exists` |
| `422` | Bad/unknown/trailing JSON and validation failures (flat `Problem`) | `validation_failed` |
| `429` | Per-key bucket exhausted | `rate_limited` + `Retry-After` |
| `500` | Unhandled service/repository error (generic detail) | `internal_error` |
| `502` | Gateway cannot reach upstream | `bad_gateway` |
| `503` | Snapshot cold/stale; gateway circuit breaker open | `upstream_unavailable`, `circuit_breaker_open` |

## Companion documentation

- [public-api-guide.md](public-api-guide.md) — architecture and endpoint visuals, CLI key lifecycle (issuing, rotating, revoking), usage examples, and testing instructions.
- [ADR 0001 — Split the cleaning-partner API between Housing and Identity](adr/0001-partner-api-split.md) — architecture decisions.
- [ADR 0002 — Partner API contributions and challenges](adr/0002-partner-api-contributions.md) — contributions and challenges.
