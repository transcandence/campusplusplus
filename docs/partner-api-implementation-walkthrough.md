# Partner API: what I built and how it fits together
 
This is my walkthrough of the partner API work: one public surface that spans
the API Gateway, Identity and Housing. It covers the decisions I made, how a
request actually travels, and the things that tripped me up. It's meant to sit
next to the longer plan and the testing guides:
 
- [Original implementation plan](./partner-api-gateway-plan.md)
- [Terminal and Postman testing guide](./partner-public-api-testing.md)
- [Identity introspection endpoint testing](./identity-internal-partner-key-introspect-testing.md)
 
One warning: the old plan has dated notes from when the early phases were still
pending, so parts of it are stale. This doc describes what the code does today.
 
## The basic design
 
The big call was making the Gateway the **only place that ever sees or validates
a partner API key**. Identity and Housing never read `X-API-Key`. When the
Gateway accepts a key, it wipes whatever tenant headers the client sent and sets
its own `X-Partner-*` headers.
 
I like this because the services don't need to know anything about the public
credential format, and key revocation, rate limits and error responses all live
in one spot. The catch is that the services must only be reachable through the
Gateway. If a client can hit Housing directly, it can forge those headers and
we've lost the whole model. Right now the Compose file still publishes the
Identity and Housing ports on the host. That's fine on my machine, but on a
shared dev box those should be bound to loopback, and in production they
shouldn't be published at all.
 
Here's the path a request takes:
 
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
 
`/metrics` gets its own spot on the Go `ServeMux` so it never touches the
application middleware. Everything else goes through
`Metrics(PartnerAuth(JwtAuth(CampusRateLimit(ReverseProxy))))`. The partner
rate limiter lives inside `PartnerAuth`. After that, partner requests slip past
JWT (it has a partner bypass) and past the campus limiter (it skips partner
paths). Normal authenticated requests go through JWT and then the campus
limiter like before.
 
## Phase A: partner auth at the Gateway
 
![Partner API key authentication flow through the Gateway](./svg/partner-key-flow.svg)
 
*Phase A end to end: snapshot lookup, tenant header injection, and the auth /
rate-limit failure responses.*
 
### What happens to a key
 
For anything under `/api/v1/partner/`, the Gateway reads `X-API-Key` and then
deletes it from the request. It also deletes every incoming `X-Partner-*`,
`X-Internal-Api-Token` and `X-Internal-Token` header. Doing the stripping
before validation is what stops a caller from sneaking in a fake company or
campus header.
 
Then it hashes the raw key with SHA-256 and looks it up in a snapshot of the
active key set that a background poller keeps current:
 
```text
GET /identity/internal/partner-keys/keyset
X-Internal-Api-Token: <mounted internal_api_token>
If-None-Match: "<ETag from the previous poll>"
```
 
The poller calls this once per `PARTNER_KEYSET_REFRESH` (10s default), never per
request, and swaps the snapshot atomically. A `304 Not Modified` keeps the
current snapshot and only refreshes its age. Only keys that are not revoked and
belong to an `active` company are returned. The raw key never goes to Identity
and never ends up in logs; the request carries hashes only.
 
The public endpoint shapes are defined in
`services/identity/contracts/openapi.public.yaml` and
`services/housing/contracts/openapi.public.yaml`. Each service generates its Gin
interfaces into `api/internal/partner/`, and the handlers implement those, so
the routes and response types stay tied to the contract. The Gateway-to-Identity
key lookup is a separate internal contract. What matters at runtime there is the
protected keyset endpoint, not some API-key handler inside a service.
 
The Gateway then maps the snapshot state:
 
| Snapshot state | Gateway result |
| --- | --- |
| Hash found | Inject the tenant and continue |
| Hash missing (unknown, revoked, or company inactive) | `401` |
| No snapshot yet (cold start) | `503`, request is not forwarded |
| Snapshot older than `PARTNER_KEYSET_MAX_STALENESS` | `503`, request is not forwarded |
 
Failing closed on a missing or stale snapshot was on purpose. If the Gateway
can't confirm a key, it shouldn't act as if the key is fine.
 
### Cache and rate limit
 
Redis felt like overkill for a single-node setup, so the Gateway keeps the
whole active key set in memory. Identity's key table is small (one row per
issued key), so the poller fetches all of it every **10 seconds** and swaps it
in atomically; a `304` costs no body. The trade-off is that changes take up to
one refresh interval: a revoked key can keep working for up to 10 seconds, and a
newly issued key can be rejected for up to 10 seconds. If polling fails, the
last good snapshot keeps serving until `PARTNER_KEYSET_MAX_STALENESS`
(5 minutes), after which partner auth fails closed. Use
`partner-company revoke-key` to disable one key and `partner-company suspend`
to disable all of a company's keys; see the
[testing guide](./partner-public-api-testing.md#21-managing-existing-companies-and-keys).

![Partner key revocation and the 10-second refresh window](./svg/revocation-timeline.svg)
 
*A revoked key can still be accepted from the snapshot until the next refresh.*
 
Once a key resolves, the Gateway runs an in-memory token bucket keyed by
`KeyID`: **60 requests per minute per key**. Operator calls (Identity) and shift
calls (Housing) share one budget since they go through the same middleware. Go
over it and you get a `429` with a `Retry-After` header. It's per Gateway
process, not shared, so with multiple replicas we'd need shared storage or we'd
have to accept a per-node limit.
 
This is a different limiter from the campus one in
`api-gateway/internal/middleware`, which came in with the configurable-routing
change. The campus limiter has a capacity of 100 tokens and refills at 10 per
second. It only applies to ordinary authenticated routes after JWT
verification; public routes and `/api/v1/partner/*` are excluded. So a partner
call only ever spends its per-key budget, never both. Both limiters are
process-local, so the real quota scales with the number of replicas.
 
When the key is accepted, the Gateway injects:
 
```text
X-Partner-Company-Id
X-Partner-Campus-Id
X-Partner-Key-Id
```
 
Services treat those as the tenant context. The caller has no say in them.
 
### Routing and route guards
 
![Gateway route selection by request path](./svg/gateway-routing.svg)
 
*The mux keeps metrics separate, blocks internal paths, and sends normal and
partner requests down their own auth flows.*
 
`/api/v1/partner/operators` goes to Identity and `/api/v1/partner/shifts` goes
to Housing. The services register their partner routes with `/api/v1` already
in the path, so for partner routes the Gateway leaves the prefix alone. The
older Identity and Housing routes still get `/api/v1` stripped before
forwarding.
 
Internal service routes are blocked at the edge with a `404`. Non-partner
endpoints keep their usual bearer-token behavior; partner routes use the API
key instead of a JWT.
 
## Phase B: creating an operator in Identity
 
`POST /api/v1/partner/operators` was the first public endpoint, and I built it
as the reference slice for everything after it. It shows that the Gateway can
resolve a partner, that a service can trust the injected tenant, and that
Identity can create a worker without treating the partner like a user signing
themselves up.
 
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
 
The new user is a `worker` with `worker_role = housekeeper_operator` and
`status = active`, on the campus from the resolved key. The campus is never read
from the request body. The password is hashed with the shared bcrypt helper in
the service layer, before the repository sees it, and the response never
contains a password or hash.
 
The user row, the roster row and the `operator.created` event are inserted in
one transaction, so you can't end up with a user that has no roster entry (or
the reverse). Errors: duplicate email is `409`, bad or malformed input is `422`,
and anything internal comes back as a generic `500` problem response.
 
The partner handler has no bearer or internal-token middleware, deliberately.
It only trusts the headers the Gateway put there and never touches `X-API-Key`.
 
## Phase C: list, update, offboard
 
Same Identity surface, three more routes:
 
```text
GET    /api/v1/partner/operators
PUT    /api/v1/partner/operators/{operatorId}
DELETE /api/v1/partner/operators/{operatorId}
```
 
The roster table is the tenancy boundary. Every list and update lookup is scoped
by `company_id` and `offboarded_at IS NULL`, so guessing another company's
operator id gets you nothing.
 
### Listing
 
`GET` returns the resolved company's active roster, newest first. An empty
roster comes back as `[]`, not `null`. Offboarded operators are left out, there
are no credentials in the response, and it's sent with `Cache-Control:
no-store` since it's account data.
 
### Updating
 
`PUT` is full-replace for the required fields (first name, last name, email).
The handler rejects unknown JSON properties and trailing data, matching the
contract's `additionalProperties: false`. It trims names, normalizes the email,
and checks lengths and phone/password bounds before the service gets involved.
 
Two optional-field behaviors to remember:
 
- Leave out `password` (or send `null`) and the current one is kept. If you do
  send one, the service hashes it and the repository revokes active sessions in
  the same transaction.
- `phone` is replace/clear. A nil value clears the number, and the generated
  request type can't tell an omitted field from an explicit `null`, so both
  look the same. That fits the full-replace behavior I chose, but clients need
  to send a phone value if they want it to stay set.
 
Operator not on the caller's active roster: `404`. Duplicate email: `409`.
 
### Offboarding
 
`DELETE` is idempotent and returns `204` every time, including for unknown ids,
already-offboarded operators and ids from another company. An earlier plan
bullet said off-roster DELETE should be `404`, but the public contract says
idempotent `204`, so I went with the contract.
 
The first real offboard does four things in one transaction:
 
1. Sets `partner_operators.offboarded_at`.
2. Moves the Identity account to `suspended`.
3. Revokes active sessions.
4. Writes `operator.offboarded` to the outbox.
 
There's no `inactive` status in Identity. The enum is `pending_verification`,
`active` and `suspended`, so `suspended` is the one that blocks login. The
roster row and the user stay around for audit. A lock/check inside the
transaction makes sure repeated DELETEs don't emit duplicate events, and a
cross-company DELETE is a no-op that can't suspend someone else's user.
 
### Lifecycle events
 
Three events now land in the outbox:
 
- `operator.created`
- `operator.updated`
- `operator.offboarded`
 
The update event commits with the profile/password/session change, and the
offboard event commits with the first offboard. Neither carries a password or
hash; a password rotation just shows up as `passwordChanged: true`. Repeated or
cross-tenant DELETEs emit nothing.
 
To be clear about the scope: this only writes transactional outbox rows. There's
no broker or publisher yet, so a row in `outbox_events` means the event was
recorded safely with the change, not that anything consumed it.
 
## Phase D: partner shifts from Housing
 
Housing implements `GET /api/v1/partner/shifts` with the same trust model: it
reads the company and campus headers the Gateway injected, ignores `X-API-Key`,
and has no bearer middleware.
 
The flow is generated partner route → partner shift handler → cleaning service →
`CleaningRepository.ListPartnerShifts`. The repository joins `cleaning_shifts`
to `housekeeper_assignments` and filters on
`housekeeper_assignments.partner_company_id = companyId`, and that join is what
keeps other companies' shifts out. `operatorId` is an optional extra filter.
`date` is optional too and defaults to today in the Housing service's
configured Casablanca time zone.
 
The response follows the public `CleaningShift` type: shift id, operator id,
date, start/end time, status and campus id. No residence data is exposed. The
public contract is residence-blind on purpose. Empty results are `[]`, and the
response is `no-store`.
 
Routing moved into `api-gateway/config/routes.yaml` (override the path with
`ROUTES_CONFIG_PATH`). The loader strictly validates route IDs, prefixes,
upstream origins and strip prefixes. `NewProxy` sorts routes by descending
prefix length, so `/api/v1/partner/shifts` wins over the broader
`/api/v1/partner`. Partner routes use an empty strip prefix and keep
`/api/v1`; normal Identity and Housing routes strip it. The `health` route sends
`/healthz` to Identity with no stripping.
 
## Where the code lives
 
This is the map I use when I'm tracing a request or chasing a bug:
 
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
 
My habit is to start at the outermost layer and work down. If a partner shift
list comes back empty, I check, in order: did the key resolve to the company I
expected, did Housing actually get `X-Partner-Company-Id`, and does the operator
have a `housekeeper_assignments.partner_company_id` row for that company plus a
shift on the requested date.
 
## Things that took extra work
 
Stuff I wouldn't have caught from the endpoint spec alone:
 
1. **Partner paths have to survive the proxy.** The services register partner
   routes exactly as the contracts write them, `/api/v1` included. I first
   fixed this with a `stripV1` boolean. The YAML route table does the same
   thing now: `strip_prefix: ""` for partner routes, `/api/v1` for ordinary
   Identity/Housing routes.
2. **`identity-migrate` needed the API token secret.** Identity's config loader
   requires `INTERNAL_API_TOKEN_PATH`, and the migration command uses that same
   loader. Without `internal_api_token` mounted into the container, it could
   fail before running any migration. The gRPC `internal_token` doesn't
   substitute for it.
3. **The generated phone type loses information.** A `*string` can't express
   missing vs `null` vs a value. I went with full-replace (nil clears the
   phone) and documented it in the testing guide so clients don't assume
   omission keeps the old number.
4. **No `inactive` status for offboarding.** I checked the actual database enum
   and used `suspended`, which login already rejects. It also lets us revoke
   sessions and block logins without deleting an account we want for audit.
5. **Plan vs contract on DELETE.** Covered above: I followed the contract's
   idempotent `204`, and kept the mutation itself tenant-scoped.
6. **Outbox events have to share the transaction.** If the event were written
   after the profile or status commit, a crash in between would leave consumers
   unaware of a change. Update and offboard events are written inside the
   transaction now, and only the first offboard emits one.
7. **Two rate-limit scopes.** Partner limiter per key, campus limiter for JWT
   traffic. Partner paths must skip the campus one because they don't carry a
   user `X-Campus-Id` and already have their own budget.
8. **Declarative routing.** `routes.yaml` replaced the hardcoded Go route
   table. Longest-prefix sorting stops the Identity partner route from
   swallowing the Housing shifts route, and per-route strip prefixes keep the
   public contract paths intact.
9. **The slow `make build` wasn't a migration problem.** I suspected migrations
   at first, but most of the time was the all-profile Docker build downloading
   frontend packages and exporting the frontend image, plus the Housing Go
   image. Both migration tables were at their latest version with
   `dirty = false`, and rerunning each migration returned "database is at the
   latest version" right away, so no Postgres volume reset was needed. Also, the
   seed Make targets expect service-local env files and secrets that not every
   local setup has, so I ran the idempotent seeds with explicit database URLs.
 
## How I checked it
 
Build, vet and tests in each of the three Go modules:
 
```bash
cd api-gateway && go build ./... && go vet ./... && go test ./...
cd services/identity/api && go build ./... && go vet ./... && go test ./...
cd services/housing/api && go build ./... && go vet ./... && go test ./...
```
 
I also ran the live Identity/Gateway operator flow against Compose Postgres:
create/list/update, duplicate and invalid input, tenant spoofing and
cross-tenant access, password rotation with session revocation, offboarding,
login rejection after suspension, and the contents of the outbox events. The
lifecycle responses came back `201`, `200`, `204`, and `204` again on the
repeat. The outbox had one event of each type and no password fields.
 
On the Housing side, build, vet and handler tests cover parameter parsing,
tenant header requirements, date and operator filtering, response mapping and
safe error handling. The partner-shifts query is tenant-filtered in the
repository.
 
Seeds now give a live partner-shifts fixture. Identity creates `Demo Cleaning
Co`, `demo-partner-key`, an operator roster row, and `Other Cleaning
Co`/`other-partner-key`. Housing creates the matching
`housekeeper_assignments.partner_company_id` row and a planned shift for the
seeded operator on the current Casablanca date. I tested it through the Gateway:
operator filtering, an unused date, and a cross-company key that returned `[]`.
 
The boundary I cared most about keeping simple: the Gateway owns partner
credentials, Identity owns partner companies and operators, Housing owns shifts
and residence assignments. The injected tenant headers are the only thing
connecting them, so neither service ever has to understand or store the raw
key.
 