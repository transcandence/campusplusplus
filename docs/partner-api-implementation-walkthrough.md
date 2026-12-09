# Partner API: what I built and how the pieces fit together

I used the partner API plan to add one public partner surface across the API
Gateway, Identity, and Housing. This document is my walkthrough of the decisions,
the request flow, and the problems I had to work through. It is meant to sit
beside the more detailed plan and the terminal/Postman testing guide:

- [Original implementation plan](./partner-api-gateway-plan.md)
- [Terminal and Postman testing guide](./partner-public-api-testing.md)
- [Identity introspection endpoint testing](./identity-internal-partner-key-introspect-testing.md)

The plan was implemented in stages. The old plan contains dated notes written
while earlier phases were still pending; this walkthrough describes the current
implementation instead.

## The basic design

The most important decision was to make the Gateway the **only place that
accepts and validates a partner API key**. Identity and Housing do not read
`X-API-Key`. Once the Gateway validates a key, it removes client-provided tenant
headers and supplies its own `X-Partner-*` headers to the service.

That keeps the services independent of the public credential format and gives
the Gateway one place to handle key revocation, rate limits, and error
responses. It also means the services must only be reachable through a trusted
network path: if a client can call a service directly, it could try to forge
those injected headers. The local Compose file still publishes Identity and
Housing ports on the host, so those ports should be loopback-bound for shared
development environments and not published in production.

The path is:

```text
Partner client
  │ X-API-Key
  ▼
Gateway ServeMux
  ├─ GET /metrics ───────────────────────────► Prometheus handler
  └─ application routes
       ▼
      Metrics
        ▼
      PartnerAuth
        ├─ ordinary request ──────────────────► JwtAuth ─► campus limiter ─┐
        └─ /api/v1/partner/*
             ├─ strip client-supplied identity headers
             ├─ hash key and resolve/cache tenant
             ├─ enforce per-key rate limit
             └─ inject X-Partner-* ───────────► JwtAuth bypass ─► campus limiter
                                                                    (partner skip)
                                                                         │
                                                                   reverse proxy
                                                                    ├─ Identity
                                                                    └─ Housing
```

The Go `ServeMux` keeps `/metrics` separate from application middleware. The
catch-all goes through `Metrics(PartnerAuth(JwtAuth(CampusRateLimit(ReverseProxy))))`.
The partner limiter runs inside `PartnerAuth`; partner requests then pass through
JWT's partner bypass and the campus limiter's partner-path skip. Ordinary
authenticated requests pass through JWT validation and the campus limiter.

## Phase A — partner authentication at the Gateway

![Partner API key authentication flow through the Gateway](./svg/partner-key-flow.svg)

*The main Phase A flow, including cache hits, Identity introspection, tenant
header injection, and the authentication/rate-limit failure responses.*

### What happens to a key

When a request is under `/api/v1/partner/`, the Gateway reads `X-API-Key` and
then removes it from the request. It also removes all incoming `X-Partner-*`,
`X-Internal-Api-Token`, and `X-Internal-Token` headers. That order matters: a
caller cannot supply a fake company or campus header and have it survive
validation.

The Gateway hashes the raw key with SHA-256 and calls Identity's internal
endpoint:

```text
POST /identity/internal/partner-keys/introspect
X-Internal-Api-Token: <mounted internal_api_token>
{"keyHash":"<hex SHA-256>"}
```

The raw partner key is not sent to Identity and is not included in logs. The
Gateway uses the shared `internal_api_token` secret because that secret
authenticates this internal HTTP call. `internal_token` is reserved for
service-to-service gRPC and is not used in this flow.

The public endpoint shapes live in
`services/identity/contracts/openapi.public.yaml` and
`services/housing/contracts/openapi.public.yaml`. Their generated Gin interfaces
are under each service's `api/internal/partner/` package. The handlers implement
those generated interfaces, which keeps route registration and response types
connected to the contract. The Gateway-to-Identity key lookup is a separate
internal contract; the important runtime behavior is the protected introspection
endpoint, not a partner-facing API-key handler inside either service.

Identity looks up the hash against active, non-revoked keys belonging to an
active company. In the same query it updates `last_used_at` and returns the
company, campus, and key ids. The Gateway maps that result as follows:

| Identity result | Gateway result |
| --- | --- |
| Key resolved | Cache the tenant and continue |
| Unknown, revoked, or inactive key (`404`) | `401` |
| Timeout, network error, bad response, or Identity `5xx` | `503`; do not pass the request upstream |

Failing closed on introspection errors is deliberate. If the Gateway cannot
confirm a key is valid, it must not treat it as valid.

### Cache and rate limit

I used a small in-memory TTL cache rather than introducing Redis for the
single-node setup. Successful resolutions are cached for **45 seconds**, with
a maximum of **10,000 entries**. When it is full, the entry closest to expiry
is evicted. The cache reduces repeated Identity lookups, but it also means a
key revocation can take up to 45 seconds to reach a running Gateway node (or
until that node restarts).

![Partner key revocation and the 45-second cache window](./svg/revocation-timeline.svg)

*A revoked key may still be accepted from cache until that cache entry expires.*

After resolving the key, the Gateway applies an in-memory token bucket keyed by
`KeyID`: **60 requests per minute per key**. Identity operator requests and
Housing shift requests share the same key budget because they pass through the
same middleware. When the budget is exceeded, the Gateway returns `429` and a
`Retry-After` header. The limiter is per Gateway process, not shared across
replicas; if we scale the Gateway horizontally, this policy will need shared
storage or an accepted per-node limit.

This partner-key limit is separate from the `api-gateway/internal/middleware`
campus limiter added with the configurable-routing change. The campus limiter
has a capacity of 100 tokens and refills at 10 tokens per second. It applies to
ordinary authenticated routes after JWT verification; public routes and
`/api/v1/partner/*` are excluded. Partner calls therefore consume only their
per-key budget, not both budgets. Both implementations are process-local, so
their effective quotas are per Gateway replica rather than global.

Once the key is accepted, the Gateway injects:

```text
X-Partner-Company-Id
X-Partner-Campus-Id
X-Partner-Key-Id
```

The service uses these headers as tenant context. The caller never gets to
choose their values.

### Routing and route guards

![Gateway route selection by request path](./svg/gateway-routing.svg)

*The mux keeps the metrics endpoint separate, blocks internal paths, and sends
normal and partner requests through their respective auth flows.*

The reverse proxy sends `/api/v1/partner/operators` to Identity and
`/api/v1/partner/shifts` to Housing. Partner contract paths are registered by
the services with `/api/v1` included, so the Gateway preserves that prefix for
partner routes. Existing Identity and Housing routes still have their normal
version prefix removed before forwarding.

Internal service routes are blocked at the edge with `404`. The Gateway also
keeps normal bearer-token behavior for non-partner endpoints; partner routes
use the API key instead of JWT bearer authentication.

## Phase B — create an operator in Identity

The first public service endpoint was `POST /api/v1/partner/operators`. I built
this first as the reference vertical slice: it proves that the Gateway can
resolve a partner, the service can trust the injected tenant, and Identity can
create a worker without treating the partner as an end user signing themselves
up.

The request passes through these layers:

```text
partner request
  → Gateway PartnerAuth
  → Identity generated partner route
  → PartnerHandler: read company/campus/key headers and validate body
  → PartnerService: hash password and construct worker account
  → PartnerOperatorRepository: transaction
       users row + partner_operators row + operator.created outbox event
  → 201 partner.Operator response
```

The created user is a `worker` with `worker_role = housekeeper_operator`,
`status = active`, and the campus from the resolved partner key. The campus is
not accepted from the request body. The service hashes the password with the
shared bcrypt helper before it reaches the repository. The public response
contains operator details but never a password or hash.

The repository inserts the user, the roster row, and `operator.created` in one
transaction. This prevents a user from being created without a company roster
entry, or a roster entry from being committed without its user/event. Duplicate
email maps to `409`; malformed or invalid input maps to `422`; internal errors
are hidden behind a generic `500` problem response.

The partner handler is registered without bearer or internal-token middleware.
That is intentional: it trusts only the tenant headers inserted by the
Gateway. It never reads `X-API-Key` itself.

## Phase C — list, update, and offboard operators

The same Identity surface now has:

```text
GET    /api/v1/partner/operators
PUT    /api/v1/partner/operators/{operatorId}
DELETE /api/v1/partner/operators/{operatorId}
```

The roster table is the tenancy boundary. Every list/update lookup is scoped by
both `company_id` and `offboarded_at IS NULL`. A company cannot use a guessed
operator id to read or update another company's operator.

### Listing

`GET` returns the active roster for the resolved company, newest first. An
empty roster is serialized as `[]`, not `null`. Offboarded operators are
excluded, and the response does not include credentials. Responses use
`Cache-Control: no-store` because they contain account data.

### Updating

`PUT` is full-replace for the required profile fields: first name, last name,
and email. The handler rejects unknown JSON properties and trailing data to
match the contract's `additionalProperties: false` rule. It trims names,
normalizes email, and validates lengths and phone/password bounds before the
service is called.

There are two optional-field rules worth remembering:

- Omit `password` (or send `null`) to keep the current password. If a password
  is supplied, the service hashes it and the repository revokes active
  sessions in the same transaction.
- `phone` is treated as replace/clear: a nil value clears the stored number.
  The generated request type represents both omitted and JSON `null` as nil, so
  this endpoint cannot distinguish those two cases. That matches the chosen
  full-replace behavior, but callers should send a phone value when they want
  one to remain set.

An operator outside the caller's active roster returns `404`. A duplicate
email returns `409`.

### Offboarding

`DELETE` is idempotent and returns `204`, including for an unknown id, an
already-offboarded operator, or an id belonging to another company. This
intentionally follows the public contract even though an earlier plan bullet
said off-roster DELETE should be `404`.

For a real first offboard, one transaction:

1. Sets `partner_operators.offboarded_at`.
2. Changes the Identity account to `suspended`.
3. Revokes active sessions.
4. Inserts `operator.offboarded` into the outbox.

Identity's status enum has `pending_verification`, `active`, and `suspended`,
not `inactive`, so `suspended` is the available state that prevents login. The
roster row and user are retained for audit. A lock/check in the transaction
ensures that repeated DELETE calls do not create duplicate offboard events.
A cross-company DELETE is a no-op and cannot suspend the other company's user.

### Lifecycle events

The outbox now records the three partner lifecycle events:

- `operator.created`
- `operator.updated`
- `operator.offboarded`

The update event is committed with the profile/password/session update. The
offboard event is committed with the first offboard. Neither event includes a
password or password hash; a password rotation is represented only by
`passwordChanged: true`. Repeated or cross-tenant DELETE calls do not produce a
new lifecycle event.

This work writes transactional outbox rows; it does not add a downstream event
broker or publisher. An event being present in `outbox_events` means it was
recorded reliably with the database change, not that another system has
consumed it.

## Phase D — list partner shifts from Housing

Housing implements `GET /api/v1/partner/shifts`. Its partner handler uses the
same trust model: it reads the company/campus headers injected by the Gateway,
not `X-API-Key`, and it is registered without bearer middleware.

The call passes from the generated partner route to the partner shift handler,
then to the cleaning service, and finally to `CleaningRepository.ListPartnerShifts`.
The repository joins `cleaning_shifts` to `housekeeper_assignments` and filters
on `housekeeper_assignments.partner_company_id = companyId`. That join is what
keeps another cleaning company's shifts out of the result. An optional
`operatorId` narrows the result further. The optional `date` defaults to today
using the Housing service's configured Casablanca time zone.

The response follows the public `CleaningShift` type and includes shift id,
operator id, date, start/end time, status, and campus id. It does not expose a
residence or Housing's residence assignment data; the public contract is
residence-blind. An empty result is `[]` and the response is marked
`Cache-Control: no-store`.

Routes now live in `api-gateway/config/routes.yaml` (override the path with
`ROUTES_CONFIG_PATH`). The loader strictly parses and validates route IDs,
prefixes, upstream origins, and strip prefixes. `NewProxy` sorts routes by
descending prefix length, so `/api/v1/partner/shifts` is selected before the
broader `/api/v1/partner` route. Partner routes use an empty strip prefix and
preserve `/api/v1`; ordinary Identity and Housing routes strip `/api/v1`.
The `health` route sends `/healthz` to Identity without stripping a prefix.

## Where the code lives

This is the path I use when I need to trace a request or debug a failure:

| Part of the flow | Main code |
| --- | --- |
| Gateway settings and secret loading | `api-gateway/internal/config/config.go` |
| YAML route schema, validation, and loading | `api-gateway/internal/config/routes.go`, `api-gateway/config/routes.yaml` |
| Raw-key hashing and Identity HTTP call | `api-gateway/internal/partnerintrospect/client.go` |
| Successful lookup cache | `api-gateway/internal/partnercache/partner_cache.go` |
| Per-key token bucket | `api-gateway/internal/ratelimit/partner_ratelimit.go` |
| Per-campus token bucket for ordinary authenticated routes | `api-gateway/internal/middleware/ratelimit.go` |
| Strip, resolve, limit, inject, and fail-closed behavior | `api-gateway/internal/middleware/partner.go` |
| Bearer bypass and edge internal-route guard | `api-gateway/internal/middleware/auth.go` |
| Prefix selection and reverse proxy | `api-gateway/internal/proxy/proxy.go`, `director.go` |
| Metrics mux and middleware wiring | `api-gateway/cmd/server/main.go` |
| Internal key lookup and `last_used_at` update | `services/identity/api/internal/handler/auth.go`, `repository/partner_key.go` |
| Public operator request validation and response mapping | `services/identity/api/internal/handler/partner_operator.go` |
| Operator business rules and password hashing | `services/identity/api/internal/service/partner.go` |
| Operator roster, transactions, sessions, and outbox | `services/identity/api/internal/repository/partner_operator.go` |
| Housing partner route and response mapping | `services/housing/api/internal/handler/partner_shifts.go` |
| Housing date defaults and shift query delegation | `services/housing/api/internal/service/cleaning.go` |
| Company-scoped assignment/shift join | `services/housing/api/internal/repository/cleaning.go` |
| Service route registration | `services/identity/api/cmd/server/main.go`, `services/housing/api/cmd/server/main.go` |

In practice, I start at the outermost layer and follow the call downward. For
example, if a partner shift list is empty, I check that the key resolved to the
expected company, that Housing received `X-Partner-Company-Id`, and then that
the operator has a `housekeeper_assignments.partner_company_id` row matching
that company and a shift on the requested date.

## The places that took extra work

These are the issues that were easy to miss when reading only the endpoint
specification:

1. **The Gateway must preserve partner contract paths.** The services register
   partner routes exactly as written in their contracts. The original fix used
   a `stripV1` boolean; the current YAML route table expresses the same policy
   with `strip_prefix: ""` for partner routes and `/api/v1` for ordinary
   Identity/Housing routes.
2. **The migration container needed the API token secret too.** Identity's
   config loader requires `INTERNAL_API_TOKEN_PATH`; the migration command uses
   the same config loader as the server. Without mounting `internal_api_token`
   into `identity-migrate`, the service could fail before applying migrations.
   The gRPC `internal_token` is a different secret and is not a substitute.
3. **The generated phone type loses omitted-versus-null information.** A
   `*string` cannot represent all three JSON states (missing, null, string).
   We chose full-replace semantics, where nil clears the phone; the testing guide
   calls this out so API clients do not assume omission preserves it.
4. **Offboarding did not have an `inactive` Identity status.** I checked the
   actual database enum and used `suspended`, which is already understood by
   login. This also lets us revoke sessions and prevent future logins without
   deleting an account we need for audit.
5. **The plan and public contract disagreed about DELETE.** The contract says
   idempotent `204`, including unknown/out-of-roster ids. I followed the
   externally visible contract rather than the earlier `404` plan note, while
   keeping the actual mutation tenant-scoped.
6. **Outbox events needed the same transaction as the state change.** Writing
   an event after committing the profile or status update could leave downstream
   consumers unaware of a change. The repository now writes update/offboard
   events inside the transaction, and only the first offboard emits an event.
7. **The Gateway now has two rate-limit scopes.** The partner limiter is per
   resolved key; the newer campus limiter is for ordinary JWT-authenticated
   traffic. Partner paths must bypass the campus limiter because they do not
   carry a user `X-Campus-Id`, and they already have a per-key budget.
8. **Routing is now declarative.** `routes.yaml` replaces the fixed Go route
   table. Sorting by longest prefix keeps the Housing shifts route from being
   swallowed by the broader Identity partner route, and the per-route strip
   prefix preserves the public partner contract paths.
9. **A slow `make build` was not a migration problem.** The all-profile Docker
   build spent most of its time downloading frontend packages and exporting the
   frontend image; the Housing Go image build also took a while. Both migration
   tables were at their latest versions with `dirty = false`, and rerunning each
   migration completed immediately with “database is at the latest version.”
   No Postgres volume reset was needed. The seed Make targets also expect
   service-local environment files/secrets that are not present in every local
   setup, so I ran the idempotent seeds with explicit database URLs instead.

## How I checked it

The code was checked in the three Go modules with build, vet, and package tests:

```bash
cd api-gateway && go build ./... && go vet ./... && go test ./...
cd services/identity/api && go build ./... && go vet ./... && go test ./...
cd services/housing/api && go build ./... && go vet ./... && go test ./...
```

The live Identity/Gateway operator flow was also exercised against Compose
Postgres. It covered create/list/update, duplicate and invalid input, tenant
spoofing and cross-tenant access, password rotation/session revocation,
offboarding, login rejection after suspension, and outbox event contents. The
observed lifecycle responses were `201`, `200`, `204`, and a repeated `204`;
the outbox contained one event of each lifecycle type and no password fields.

For Housing, build, vet, and handler tests cover parameter parsing, tenant
header requirements, date/operator filtering, response mapping, and safe error
handling. The partner-shifts database query is tenant-filtered in the
repository.

The Identity and Housing seeds now provide a live partner-shifts fixture:
Identity creates `Demo Cleaning Co`, `demo-partner-key`, an operator roster row,
and `Other Cleaning Co`/`other-partner-key`; Housing creates a matching
`housekeeper_assignments.partner_company_id` row and a planned shift for the
seeded operator on the Casablanca current date. The fixture was tested through
the Gateway, including operator filtering, an unused date, and a cross-company
key that returned `[]`.

## What is still worth doing

- Do not expose Identity/Housing directly to untrusted clients. Bind their host
  ports to loopback for local development and avoid publishing them in
  production; the Gateway must remain the trust boundary for `X-Partner-*`.
- If the Gateway gets multiple replicas, decide whether the 60/min limit should
  be shared across nodes. Both the partner-key and campus limiters are currently
  per process. The campus limiter's `100` capacity and `10`-tokens/second refill
  are currently configured in `cmd/server/main.go`, not environment variables.
- Account for the 45-second successful-key cache when rotating or revoking a
  key.
- Add a real outbox consumer when downstream systems need these events; this
  implementation only records them transactionally.
- Extend the seeded Housing fixture as needed for additional operators,
  residences, dates, and shift statuses when more partner-shift scenarios are
  added.

The part I wanted to keep simple was the service boundary: the Gateway owns
partner credentials, Identity owns partner companies/operators, and Housing
owns shifts and residence assignments. The injected tenant context is the small
piece that lets those responsibilities connect without making either service
understand or store the raw partner API key.
