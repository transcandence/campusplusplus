# ADR 0001 — Split the cleaning-partner API between Housing and Identity

- **Status:** Proposed (needs sign-off on the open questions at the bottom)
- **Date:** 2026-11-29
- **Contracts:** `services/housing/contracts/openapi.public.yaml`,
  `services/identity/contracts/openapi.public.yaml`

## Context

The partner surface started life as a single contract,
`services/housing/contracts/openapi.public.yaml`, that mixed two different
ownership domains:

| Endpoint | Real owner | Why |
|---|---|---|
| `GET /shifts` | **Housing** | Shifts are scheduled against residences and operators, from housing data. |
| `GET /operators` | **Identity** | An operator is a `users` row (`role: worker`, `worker_role: housekeeper_operator`). |
| `POST /operators` | **Identity** | Creating an operator means creating an account with a password. |
| `PUT /operators/{id}` | **Identity** | Name, email, phone, password live in `users`. |
| `DELETE /operators/{id}` | **Identity** | Offboarding is suspending an account and revoking its sessions. |

Housing's own contract already says operator ids are Identity user ids, not
duplicated data. Letting Housing create and mutate Identity accounts made
Housing the de-facto owner of credentials, which contradicts the service
boundary. The user-visible consequence is that `/auth/register` could be
mistaken for the operator provisioning path; it must not be.

Facts that constrain the design:

- The gateway routes by first path segment only:
  `/api/v1/identity`, `/api/v1/housing`, `/api/v1/transport`. The current
  public paths (`/api/v1/shifts`, `/api/v1/operators`) have **no route**.
- `X-API-Key` and the whole public surface are contract-only today; no
  service implements partner keys.
- `infra/compose/secrets/internal_token` exists but is unused. It is the
  natural credential for service-to-service calls.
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

The gateway gains two prefix routes (`/api/v1/partner/shifts` → housing,
`/api/v1/partner/operators` → identity). Resource-based routing means the
partner URLs stay stable even if a resource later moves between services; the
gateway absorbs the change.

Housing keeps **only** the shifts endpoint. Everything about an operator —
creation, profile, credentials, status, sessions — is Identity's.

### 2. One key, validated once, at the gateway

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
surfaces. Validation lives in one place:

```
Partner ──X-API-Key──▶ API gateway
                        │ hash + in-memory cache (30–60 s)
                        │ miss → POST identity /identity/internal/partner-keys/introspect
                        │        (X-Internal-Token from infra/compose/secrets/internal_token)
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
- Rate limiting (per key, `429` + `Retry-After`) is enforced at the gateway,
  after key resolution, so both surfaces share the same budget.

Alternative rejected for now: making partner keys signed JWTs so each
service verifies locally. It removes the introspection call but makes
revocation slow (a leaked key stays valid until expiry) and split rate
limiting across services. Revisit if introspection latency ever matters.

### 3. Identity owns companies, keys and the roster

New Identity tables (migration `0007_partner_companies`):

```sql
CREATE TABLE partner_companies (
    id         BIGSERIAL PRIMARY KEY,
    name       TEXT        NOT NULL,
    campus_id  BIGINT      NOT NULL REFERENCES campuses(id),
    status     TEXT        NOT NULL DEFAULT 'active',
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
    user_id       BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    company_id    BIGINT NOT NULL REFERENCES partner_companies(id) ON DELETE RESTRICT,
    residence_id  BIGINT NOT NULL,             -- external ref, authoritative in housing
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    offboarded_at TIMESTAMPTZ
);

CREATE INDEX partner_operators_roster_idx
    ON partner_operators (company_id) WHERE offboarded_at IS NULL;
```

`partner_operators.residence_id` is a **projection**, not the source of
truth. Housing's `housekeeper_assignments` owns the operator↔residence
invariant ("an operator never leaves their residence"). The projection exists
so `GET /operators` stays one query instead of N calls to Housing; drift is
repairable by a reconciliation job.

Housing gets a matching migration `0005_partner_company`:

```sql
ALTER TABLE housekeeper_assignments ADD COLUMN partner_company_id BIGINT;
CREATE INDEX idx_housekeeper_assignments_partner_company_id
    ON housekeeper_assignments (partner_company_id);
```

It is an external id to Identity's `partner_companies`, in the same spirit as
`user_id`. `GET /partner/shifts` filters shifts through this column, which is
how "the company sees only its own shifts" is enforced without calling
Identity on the hot path.

### 4. Onboarding is a saga, not a distributed transaction

`POST /api/v1/partner/operators`:

1. Resolve the company and its campus from `X-Partner-Company-Id`.
2. Validate input and global email/phone uniqueness.
3. In one Identity transaction: insert the `users` row
   (`role: worker`, `worker_role: housekeeper_operator`, `status: active`,
   bcrypt hash) and the `partner_operators` row.
4. Call Housing `POST /internal/housekeeper-assignments`
   `{userId, residenceId, companyId}` with `X-Internal-Token`.
5. If Housing rejects (unknown residence, conflicting assignment), run a
   compensating transaction that removes the `partner_operators` row and the
   user, then return `422`/`409`.

Housing's internal routes (not in the JWT contract, guarded by the internal
token):

| Route | Purpose |
|---|---|
| `POST /internal/housekeeper-assignments` | bind operator → residence + company |
| `PUT /internal/housekeeper-assignments/{userId}` | move operator to another residence |
| `DELETE /internal/housekeeper-assignments/{userId}` | release the residence |

Updates and offboarding follow the same pattern: local transaction first,
Housing call second, compensation or retry on failure. Offboarding is
idempotent, sets `offboarded_at`, suspends the user, revokes all sessions and
deletes the assignment.

### 5. Registration boundary

`POST /identity/auth/register` stays public and keeps `userType` restricted
to `student` and `guest`. The service already enforces this through
`model.IsSelfRegisterRole`, so `worker`, `staff` and `admin` return
`422 invalid_role`. This ADR makes the rule explicit in the contract (each
public contract now says so too) and adds a regression test
(`TestRegisterRejectsPrivilegedAndWorkerRoles`).

Operator accounts can therefore come from exactly two places:

- this partner API (the normal path), and
- the admin/seed path for platform staff.

## Consequences

**Good**

- Each service owns its data: Housing never writes credential fields,
  Identity never writes shift data.
- One key, one validation point, one rate-limit scope; revocation is
  immediate at the gateway.
- `/api/v1/partner/*` makes the external surface impossible to confuse with
  the internal JWT routes, and fixes the currently unroutable paths.
- The operator payload now carries the initial password the partner needs to
  supply, while responses never leak it.

**Costs / risks**

- Operator creation is a cross-service saga; it needs compensation tests and
  a reconciliation job for the `residence_id` projection.
- The gateway needs an introspection call and a small cache; services must be
  network-isolated so injected headers cannot be spoofed.
- `DELETE` is a soft offboard. Re-hiring the same person is currently blocked
  by email uniqueness (open question below).

## Follow-ups

1. `Makefile`: generate the public contracts into a separate package to avoid
   type collisions with the JWT one (`Problem`, `Unauthorized`, …):

   ```make
   PUBLIC_GEN = identity housing
   $(SERVICES_DIR)/%/api/internal/partner/generated.go: \
       $(SERVICES_DIR)/%/contracts/openapi.public.yaml
   	$(CODEGEN) -generate types,gin-server -package partner -o $@ $<
   ```

2. Gateway: `ApiKeyAuth` middleware + introspection client + per-key limiter;
   partner routes bypass `JwtAuth`.
3. Identity: `partner` repository/handler/service, introspection endpoint,
   migration `0007`.
4. Housing: partner shifts handler + `partner_company_id` migration `0005`,
   and the internal assignment routes behind `X-Internal-Token`.
5. Compose: stop publishing `4040`/`4041` on `0.0.0.0`; wire `internal_token`
   into both services.

## Open questions

1. **Re-hiring.** Should `POST /operators` with an offboarded operator's email
   reactivate the existing account instead of returning `409`? Today's
   contract says `409`, which blocks a legitimate re-hire.
2. **Residence changes.** Is moving an operator between residences allowed
   once they have shifts? The domain note says "an operator never leaves their
   residence"; the `PUT` currently exposes `residenceId`.
3. **Company lifecycle.** Who creates `partner_companies` and rotates keys —
   admin-only tooling, or a seed script for the pilot?
4. **Campus scope.** The contract derives campus from the company. Does one
   company ever operate across campuses? If yes, campus belongs on the
   assignment (and shift filtering), not on the company.
5. **Response for suspended-but-rostered operators.** Keep the `inactive`
   status visible on `GET /operators`, or hide it until re-activated?
