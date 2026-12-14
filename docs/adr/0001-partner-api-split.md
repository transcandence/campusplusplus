# ADR 0001 — Split the cleaning-partner API between Housing and Identity

- **Status:** Implemented; formal sign-off on the remaining open questions is still pending
- **Date:** 2026-11-29
- **Amended:** 2026-11-30 — the partner surface is residence-blind
- **Implementation update:** 2026-12-07 — merged with configurable Gateway routing and campus rate limiting
- **Implementation update:** 2026-12-14 — the Gateway validates keys against a snapshot polled from `GET /identity/internal/partner-keys/keyset`; the per-request introspection endpoint was removed
- **Contracts:** `services/housing/contracts/openapi.public.yaml`,
  `services/identity/contracts/openapi.public.yaml`

## Context

The partner surface started life as a single contract,
`services/housing/contracts/openapi.public.yaml`, that mixed two different
ownership domains:

| Endpoint | Real owner | Why |
|---|---|---|
| `GET /shifts` | **Housing** | Shifts are scheduled against operators, from housing data. |
| `GET /operators` | **Identity** | An operator is a `users` row (`role: worker`, `worker_role: housekeeper_operator`). |
| `POST /operators` | **Identity** | Creating an operator means creating an account with a password. |
| `PUT /operators/{id}` | **Identity** | Name, email, phone, password live in `users`. |
| `DELETE /operators/{id}` | **Identity** | Offboarding is suspending an account and revoking its sessions. |

Housing's own contract already says operator ids are Identity user ids, not
duplicated data. Letting Housing create and mutate Identity accounts made
Housing the de-facto owner of credentials, which contradicts the service
boundary. The user-visible consequence is that `/auth/register` could be
mistaken for the operator provisioning path; it must not be.

Facts that constrained the original design (2026-11-29; some implementation
details have since changed):

- The gateway then routed by first path segment only:
  `/api/v1/identity`, `/api/v1/housing`, `/api/v1/transport`. The committed
  partner paths (`/api/v1/partner/*`) have **no route**.
- `X-API-Key` and the whole public surface are contract-only today; no
  service implements partner keys.
- `infra/compose/secrets/internal_token` does **not** exist yet. It must be
  created before the gateway can call Identity's introspection endpoint.
- Both services already mount the same JWT public key, and the gateway is the
  only place that currently authenticates callers.
- There is no "cleaning company" entity anywhere yet.

## Decision

### 1. One partner namespace, two backends

The partner surface is exposed under `/api/v1/partner/*`, separate from the
internal JWT surface (`/api/v1/{identity,housing,transport}/*`):

| Partner path | Backend | Contract |
|---|---|---|
| `GET /api/v1/partner/shifts` | Housing | `services/housing/contracts/openapi.public.yaml` |
| `GET/POST /api/v1/partner/operators` | Identity | `services/identity/contracts/openapi.public.yaml` |
| `PUT/DELETE /api/v1/partner/operators/{operatorId}` | Identity | `services/identity/contracts/openapi.public.yaml` |

The gateway routes `/api/v1/partner/shifts` to Housing and the broader
`/api/v1/partner` prefix to Identity. The routes are now entries in
`api-gateway/config/routes.yaml`, not a fixed Go route table. Resource-based
routing means the partner URLs stay stable even if a resource later moves
between services; the gateway absorbs the change.

Housing keeps **only** the shifts endpoint. Everything about an operator —
creation, profile, credentials, status, sessions — is Identity's.

### 2. The partner surface is residence-blind

The partner API never accepts or returns a residence:

- `Operator`, `OperatorCreateRequest`, `OperatorUpdateRequest` and
  `CleaningShift` contain no `residenceId`, and no endpoint takes one.
- `PUT /api/v1/partner/operators/{operatorId}` updates **name, email and
  phone only** (plus an optional password). Both request schemas set
  `additionalProperties: false`, so a client that sends `residenceId` gets
  `422` with the field named.
- The operator-to-residence assignment lives only in Housing's
  `housekeeper_assignments`. It is created by **housing staff** through the
  staff assignment API, after the Identity account exists. Partners cannot
  read or change it.
- A newly onboarded operator therefore has **no residence and no shifts**
  until staff assign one.
- Identity never stores, projects or proxies a residence. There is no
  onboarding saga and no `residence_id` column in Identity.

### 3. One key, validated once, at the gateway

Both contracts declare the same scheme:

```yaml
components:
  securitySchemes:
    ApiKeyAuth:
      type: apiKey
      in: header
      name: X-API-Key
```

A key is issued to exactly one cleaning company and works on **both**
surfaces. Every list is implicitly scoped to that company: `GET /operators`
returns only the roster rows of the calling company, and `GET /shifts`
returns only shifts of that company's operators. Validation lives in one
place:

```
Partner ──X-API-Key──▶ API gateway
                        │ hash + in-memory cache (30–60 s)
                        │ miss → POST identity /identity/internal/partner-keys/introspect
                        │        (X-Internal-Api-Token from infra/compose/secrets/internal_api_token)
                        ▼
                  X-Partner-Company-Id / X-Partner-Campus-Id / X-Partner-Key-Id
                        │
            ┌───────────┴────────────┐
            ▼                        ▼
      housing /partner/...     identity /partner/...
```

Rules:

- The gateway **strips** any client-supplied `X-Partner-*` header before
  validating, exactly as it already does for `X-User-Id` / `X-Campus-Id`.
- Services trust the injected headers and never read `X-API-Key` themselves.
- Validation is only sound if services are unreachable directly: bind the
  published ports (`4040`, `4041`) to `127.0.0.1` in dev and drop them in
  production. The compose file currently publishes them on all interfaces.
- Partner rate limiting (per key, `429` + `Retry-After`) is enforced at the
  gateway after key resolution, so both partner surfaces share the same budget.
  Ordinary JWT-authenticated traffic has a separate per-campus limiter; partner
  and public routes skip that limiter.

Alternative rejected for now: making partner keys signed JWTs so each
service verifies locally. It removes the introspection call but makes
revocation slow (a leaked key stays valid until expiry) and split rate
limiting across services. Revisit if introspection latency ever matters.

### 4. Identity owns companies, keys and the roster

New Identity tables (migration `0008_partner_companies`; `0007` is used by admin user management):

```sql
CREATE TABLE partner_companies (
    id         BIGSERIAL PRIMARY KEY,
    name       TEXT        NOT NULL,
    campus_id  INTEGER     NOT NULL REFERENCES campuses(id) ON DELETE RESTRICT,
    status     TEXT        NOT NULL DEFAULT 'active'
               CHECK (status IN ('active', 'suspended')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE partner_api_keys (
    id           BIGSERIAL PRIMARY KEY,
    company_id   BIGINT NOT NULL REFERENCES partner_companies(id) ON DELETE CASCADE,
    key_hash     BYTEA  NOT NULL UNIQUE,       -- sha256(raw key); raw key shown once
    label        TEXT,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_used_at TIMESTAMPTZ,
    revoked_at   TIMESTAMPTZ
);

CREATE TABLE partner_operators (
    user_id       INTEGER PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    company_id    BIGINT  NOT NULL REFERENCES partner_companies(id) ON DELETE RESTRICT,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    offboarded_at TIMESTAMPTZ
);

CREATE INDEX partner_operators_roster_idx
    ON partner_operators (company_id) WHERE offboarded_at IS NULL;
```

`partner_operators` is the only roster: it answers "which operators belong to
which company", and every partner query filters on `company_id` (and
`offboarded_at IS NULL` for listings). It carries **no residence**, because
residence is Housing data.

Housing gets a matching migration `0010_partner_company` (after the existing `0009`):

```sql
ALTER TABLE housekeeper_assignments ADD COLUMN partner_company_id BIGINT;
CREATE INDEX idx_housekeeper_assignments_partner_company_id
    ON housekeeper_assignments (partner_company_id);
```

It is an external id to Identity's `partner_companies`, in the same spirit as
`user_id`. `GET /partner/shifts` filters shifts through this column, which is
how "the company sees only its own shifts" is enforced without calling
Identity on the hot path. Because the shift response no longer contains a
residence, the partner query does not need to join the residence table at all.

### 5. Onboarding and offboarding are local Identity transactions

`POST /api/v1/partner/operators`:

1. Resolve the company and its campus from `X-Partner-Company-Id`.
2. Validate input and global email/phone uniqueness.
3. In one Identity transaction: insert the `users` row
   (`role: worker`, `worker_role: housekeeper_operator`, `status: active`,
   bcrypt hash) and the `partner_operators` row.

There is **no Housing call**: the account is created with no residence and
therefore no shifts. Housing staff assign the residence afterwards through
their own API, after the operator exists.

`PUT /api/v1/partner/operators/{operatorId}` updates name, email and phone
(and optionally rotates the password). It is a local Identity update. A
`residenceId` in the body is an unknown property and is rejected with `422`.

`DELETE /api/v1/partner/operators/{operatorId}` is idempotent: it sets
`offboarded_at`, suspends the user, and revokes all sessions. Releasing the
Housing assignment is a housing-staff action (see open questions); Identity
does not touch residence data.

Staff assignment today exists on `origin/feat/SCRUM-150-cleaning-operations`,
not on this branch:

| Route | Guard | Body |
|---|---|---|
| `POST /housing/housekeeper-assignments` | bearer JWT, `housing_manager` | `{userId, residenceId}` |

That branch has no `PUT`/`DELETE` assignment routes and no
`X-Internal-Api-Token`. Merge it (and add move/release routes there if needed)
rather than duplicating assignment logic in Identity.

### 6. Registration boundary

`POST /identity/auth/register` stays public and keeps `userType` restricted
to `student` and `guest`. The service already enforces this through
`model.IsSelfRegisterRole` (`services/identity/api/internal/model/user.go`),
so `worker`, `staff` and `admin` return `422 invalid_role`. This ADR makes
the rule explicit in the contract (each public contract now says so too) and
adds a regression test (`TestRegisterRejectsPrivilegedAndWorkerRoles`) that
does not exist yet.

Operator accounts can therefore come from exactly two places:

- this partner API (the normal path), and
- the admin/seed path for platform staff.

## Implementation update after the `dev` merge

The following implementation decisions supplement the original design above:

- **Declarative routing:** `LoadRoutes` strictly parses and validates route IDs,
  unique prefixes, clean path prefixes, and HTTP(S) origin-only upstream URLs.
  The proxy sorts routes longest-prefix-first. Ordinary Identity/Housing routes
  strip `/api/v1`; partner routes preserve it because the public service
  registrars include that prefix. `ROUTES_CONFIG_PATH` can select another file.
- **Introspection target:** the Gateway derives the Identity base URL from the
  configured `/api/v1/identity` route. `IDENTITY_URL` and `HOUSING_URL` are no
  longer the routing source of truth.
- **Two rate-limit scopes:** partner requests are limited per resolved key
  (60/minute by default); ordinary authenticated traffic is limited per campus
  (capacity 100, refill 10 tokens/second). The campus limiter skips public and
  partner paths. Both are in-memory per Gateway process, so quotas are not
  shared across replicas.
- **Middleware order:** application requests enter
  `Metrics -> PartnerAuth -> JwtAuth -> campus limiter -> proxy`. PartnerAuth is
  deliberately outside JwtAuth so it can resolve API keys first; JwtAuth skips
  bearer verification for partner paths. The campus limiter also skips partner
  paths because those calls do not have a user campus header.
- **Migration numbering:** Identity admin soft-delete is migration `0007` and
  partner companies/keys/operators is `0008`; Housing's partner-company column
  is migration `0010`, after its existing `0009`.

The 10-second successful-key cache means revocation is **not strictly
immediate**: a Gateway may accept a recently revoked key until its cache entry
expires (or the process restarts). This is the chosen trade-off between
introspection traffic and revocation latency.

## Consequences

**Good**

- Each service owns its data: Housing never writes credential fields,
  Identity never stores residence or shift data.
- Onboarding is a single local transaction; there is no cross-service saga,
  no compensation path and no reconciliation job.
- One key and one validation point; both partner endpoints share a per-key
  limit. Revocation is bounded by the Gateway cache TTL, not instantaneous.
- `/api/v1/partner/*` makes the external surface impossible to confuse with
  the internal JWT routes, and fixes the currently unroutable paths.
- The operator payload carries the initial password the partner needs to
  supply, while responses never leak it and never leak a residence.

**Costs / risks**

- Onboarding does not produce a working operator by itself: a partner can
  create an account that has no shifts until housing staff assign a
  residence. Support must know this.
- Offboarding leaves the Housing assignment in place unless staff release
  it, so shifts may outlive the roster entry.
- The gateway needs an introspection call and a small cache; services must be
  network-isolated so injected headers cannot be spoofed.
- `DELETE` is a soft offboard. Re-hiring the same person is currently blocked
  by email uniqueness (open question below).

## Original follow-ups (status)

The original follow-up list is retained here as a record of the design process.
The Gateway auth/cache/limit path, separate public contract generation,
Identity partner handlers and introspection endpoint, Housing partner shifts,
and the required API-token secret wiring are now implemented. Remaining
operational work is to keep Identity/Housing unreachable from untrusted clients
and decide how partner company/key lifecycle is administered. See the
implementation walkthrough and testing guide for current behavior.

## Open questions

1. **Re-hiring.** Should `POST /operators` with an offboarded operator's email
   reactivate the existing account instead of returning `409`? Today's
   contract says `409`, which blocks a legitimate re-hire.
2. **Assignment release on offboarding.** Should housing staff release the
   assignment manually, or should Identity call a token-guarded Housing
   release route? Manual keeps rule 2 intact; automatic needs the internal
   token and a small saga.
3. **Company lifecycle.** Who creates `partner_companies` and rotates keys —
   admin-only tooling, or a seed script for the pilot?
4. **Campus scope.** The contract derives campus from the company. Does one
   company ever operate across campuses? If yes, campus belongs on the
   assignment (and shift filtering), not on the company.
5. **Response for suspended-but-rostered operators.** Keep the `inactive`
   status visible on `GET /operators`, or hide it until re-activated?
6. **`campusId` on shifts.** It is not a residence, so rule 2 allows it, but
   it is the only location hint left. Keep it, or drop it for a fully
   location-blind shift payload?
