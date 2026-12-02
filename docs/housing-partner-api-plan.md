# SCRUM-148 — Cleaning Partner API: implementation status (v12)

Updated: 2026-11-30  
Branch: `feat/SCRUM-148-Housing-Public-API`  
HEAD: `84b11c4` (`add public apis yaml`, same as `dev`)  
Authoritative plan: **`docs/adr/0001-partner-api-split.md`** (status: Proposed,
amended 2026-11-30)

> **Source of truth:** the code and the live schema. ADR 0001 is the design
> record; this file tracks implementation against it.

> **v12 change:** added the Identity internal introspection contract and
> reordered the plan into the four workstreams below. Migration `0007` is
> applied locally; nothing in the gateway or the partner handlers exists yet.

---

## 1. Non-negotiable rules

### 1.1 The partner surface is residence-blind

- No partner request or response contains a residence. `residenceId` is absent
  from `Operator`, `OperatorCreateRequest`, `OperatorUpdateRequest` and
  `CleaningShift`, and no endpoint accepts one.
- `PUT /api/v1/partner/operators/{operatorId}` updates name, email and phone
  only (plus an optional password). `additionalProperties: false` makes
  `residenceId` a `422`.
- The operator↔residence assignment lives only in Housing's
  `housekeeper_assignments`, created by housing staff after the account exists.
  A new operator has no residence and no shifts until then.
- Identity never stores or proxies a residence.

### 1.2 Every partner list is company-scoped

- `GET /api/v1/partner/operators` returns only the calling company's roster.
- `GET /api/v1/partner/shifts` returns only shifts of that company's operators.
- The company is derived from the resolved `X-API-Key`; a client cannot choose
  it, and `X-Partner-*` headers from clients are stripped at the edge.

### 1.3 Runtime note

`additionalProperties: false` is enforced by the schema, not by
`encoding/json`. The partner handlers must enable
`binding.EnableDecoderDisallowUnknownFields` (gin) or use a strict decoder,
otherwise `residenceId` is silently ignored instead of returning `422`.

---

## 2. Status at a glance

| Workstream | State | Verdict |
|---|---|---|
| ADR 0001 | Amended 2026-11-30, residence-blind | **Done** |
| Housing public contract | `/api/v1/partner/shifts`, no residence | **Done** |
| Identity public contract | `/api/v1/partner/operators`, no residence | **Done** |
| Identity internal contract | `POST /identity/internal/partner-keys/introspect` added (`openapi.yaml` 0.3.0) | **Done** |
| Identity generated code | `generated.go` is stale; `IntrospectPartnerKey` not generated/implemented | **Stale** |
| Identity migration `0007` | Created and **applied** locally (`campus_identity` at version 7) | **Done** |
| Housing migration `0005` | SQL created, **not applied** (`campus_housing` still at version 4) | **SQL done** |
| Secrets & compose isolation | No `internal_token`; `4040`/`4041` still on `0.0.0.0` | **Not started** |
| Identity introspection implementation | No config, middleware, repository, service or handler | **Not started** |
| Registration regression test | `TestRegisterRejectsPrivilegedAndWorkerRoles` missing | **Not started** |
| Gateway partner routes | No `/api/v1/partner/*` route | **Not started** |
| Gateway API-key auth | No `X-API-Key` handling, cache, introspection client | **Not started** |
| Gateway rate limit / JWT bypass | Not implemented | **Not started** |
| Public contract codegen | `gen-go-public` writes `internal/partner/generated.go` in both services; `gen`/`check-gen` include it | **Done** |
| Identity partner operators API | No repository/service/handler | **Not started** |
| Housing partner shifts API | No partner handler | **Not started** |
| Partner tests | None | **Not started** |

Build/test status: `services/identity/api`, `services/housing/api` and
`api-gateway` all pass `go test ./...`. `make check-gen` will now fail because
`openapi.yaml` changed and `generated.go` was not regenerated.

---

## 3. Implementation plan

### 3.1 Secrets & Compose Isolation (prerequisite)

- [x] Create `infra/compose/secrets/internal_token_api`:
      `openssl rand -hex 32 > infra/compose/secrets/internal_token_api`.
- [x] Mount the secret into **Identity** and **API Gateway** and expose it as
      `INTERNAL_TOKEN_API_PATH`. The token is never given to
      partners or the browser.
- [?] Bind dev ports to loopback: `127.0.0.1:4040:8080` and
      `127.0.0.1:4041:8080`. Drop the published ports in production.
- [?] Gateway edge: reject `/api/v1/identity/internal/*` and
      `/api/v1/housing/internal/*` so internal routes are unreachable from 
      outside even though the prefix router would forward them.
- [?] Gateway edge: strip client-supplied `X-Internal-Token` and
      `X-Partner-*` headers before proxying.
 [?] = not yet implemented; gateway should implement them later.

### 3.2 Database Migrations (Identity & Housing)

Identity `0007_partner_companies` — **created and applied**:

- [x] `partner_companies(id, name, campus_id, status, created_at)`
- [x] `partner_api_keys(id, company_id, key_hash BYTEA UNIQUE, label,
      created_at, last_used_at, revoked_at)`
- [x] `partner_operators(user_id, company_id, created_at, offboarded_at)`
      — no residence column
- [x] Partial index `partner_operators_roster_idx (company_id)
      WHERE offboarded_at IS NULL`
- [x] Verified live: version 7, FKs, check constraint and index present

Housing `0005_partner_company` — **created, not applied**:

- [x] `housekeeper_assignments.partner_company_id BIGINT`
- [x] `idx_housekeeper_assignments_partner_company_id`
- [ ] Apply it (`campus_housing` is still at version 4)

Merge risk: `0005` collides with SCRUM-150's `0005_cleaning_request_slot`.
Renumber one of them when that branch merges; golang-migrate keys on version,
not filename.

### 3.3 Identity Internal Introspection API

Contract (done in `services/identity/contracts/openapi.yaml`, 0.3.0):

- [x] `POST /identity/internal/partner-keys/introspect`
- [x] `X-Internal-Token` security scheme (`internalToken`)
- [x] Request `{ keyHash }`: SHA-256 of the raw key, lowercase hex, 64 chars
- [x] Response `{ companyId, campusId, keyId }`
- [x] `400` malformed JSON, `401` bad internal token, `404` invalid/revoked/
      inactive key, `422` malformed hash

Design decision: the gateway sends the **hash**, not the raw key, so the raw
credential never leaves the edge. The gateway already computes it for its
cache key.

Implementation:

- [ ] Config: add required `INTERNAL_TOKEN` to Identity; refuse to start when
      it is empty or shorter than 32 bytes.
- [ ] Middleware `RequireInternalToken`: constant-time compare
      (`crypto/subtle.ConstantTimeCompare`), `401 invalid_internal_token` on
      mismatch or absence.
- [ ] Regenerate Go from `openapi.yaml`; this adds `IntrospectPartnerKey` to
      `ServerInterface` (the build breaks until it is implemented).
- [ ] Handler: decode hex, require exactly 32 bytes, reject anything else with
      `422`.
- [ ] Repository (single round trip where possible):
      ```sql
      UPDATE partner_api_keys k
         SET last_used_at = now()
       FROM partner_companies c
      WHERE k.company_id = c.id
        AND k.key_hash = $1
        AND k.revoked_at IS NULL
        AND c.status = 'active'
      RETURNING k.id, c.id, c.campus_id;
      ```
      Unknown, revoked and inactive-company rows all produce no row → `404`
      with the same body. The update is part of the lookup, so a successful
      call always refreshes `last_used_at`; at a 30–60 s gateway cache TTL the
      write rate is one row update per key per TTL.
- [ ] Tests: valid key, unknown hash, revoked key, inactive company, missing/
      wrong internal token, non-hex hash, `last_used_at` updated.
- [ ] Confirm the route is not exposed in the public partner contract.

Registration boundary:

- [ ] Add `TestRegisterRejectsPrivilegedAndWorkerRoles` asserting `worker`,
      `staff` and `admin` return `422 invalid_role` from
      `POST /identity/auth/register`.

### 3.4 API Gateway Internal Middleware & Plumbing

- [ ] Header sanitization at the edge: drop client-supplied `X-Partner-*`
      (`X-Partner-Company-Id`, `X-Partner-Campus-Id`, `X-Partner-Key-Id`) and
      `X-Internal-Token` before authentication.
- [ ] `ApiKeyAuth` middleware:
      - extract `X-API-Key`, compute SHA-256;
      - look up a thread-safe, bounded in-memory TTL cache (30–60 s) keyed by
        the hash;
      - on miss, call
        `POST {IDENTITY_URL}/identity/internal/partner-keys/introspect` with
        `X-Internal-Token`, a short timeout, and `{keyHash}`;
      - cache only `200` results; map `404` to partner `401`; treat `5xx` as
        fail-closed (`503`, never allow the request through);
      - inject `X-Partner-Company-Id`, `X-Partner-Campus-Id`,
        `X-Partner-Key-Id` on the upstream request.
- [ ] Cache requirements: bounded size (LRU or shard + cap), per-entry TTL,
      no unbounded growth from random keys.
- [ ] Per-key rate limiter after resolution: `429` + `Retry-After`.
- [ ] `JwtAuth` bypass for exactly the partner paths/methods, nothing else.
- [ ] Routes:
      - `/api/v1/partner/shifts` → housing
      - `/api/v1/partner/operators` → identity
- [ ] Block `/api/v1/identity/internal/*` and `/api/v1/housing/internal/*`
      at the edge (see 3.1).
- [ ] Tests: valid/invalid/revoked key, cache hit/miss/expiry, spoofed
      `X-Partner-*`, spoofed `X-Internal-Token`, internal-path block, rate
      limit, forwarded paths.

### 3.5 Public Contract Codegen

- [x] Add a `gen-go-public` target for both public contracts into a separate
      `internal/partner` package to avoid `Problem`/`Unauthorized` collisions.
- [x] Generate Housing and Identity partner packages; add them to
      `gen` / `check-gen`.
- [ ] Add a TypeScript partner client only if the frontend needs it.

### 3.6 Identity Partner Operators API

- [ ] Partner repository/service/handler:
      - list the calling company's roster, excluding offboarded operators;
      - create a `worker` / `housekeeper_operator` account plus roster row in
        one local transaction — no Housing call, no residence;
      - update name/email/phone/password only;
      - offboard: set inactive, revoke sessions, mark `offboarded_at`.
- [ ] Strict JSON decoding so `residenceId` returns `422`.
- [ ] Resolve contract-vs-`users` length limits (names 70 vs `VARCHAR(30)`,
      email 254 vs `VARCHAR(150)`).
- [ ] Decide whether offboarding releases the Housing assignment (see open
      questions).

### 3.7 Housing Partner Shifts API

- [ ] Implement `GET /api/v1/partner/shifts`:
      - company from injected `X-Partner-*` headers;
      - filter by `partner_company_id` through `housekeeper_assignments`, plus
        date and optional `operatorId`;
      - return `id`, `operatorId`, `shiftDate`, `startTime`, `endTime`,
        `status` (+ `campusId` if kept) — no residence.
- [ ] Merge SCRUM-150's staff assignment route; add `PUT`/`DELETE` staff
      routes there if move/release is needed.

### 3.8 Tests

- [ ] Contract validation for both public YAMLs and the internal identity
      YAML.
- [ ] Schema test asserting `residenceId` is rejected by the operator request
      schemas and absent from every partner response.
- [ ] Introspection and gateway tests from 3.3/3.4.
- [ ] Identity partner roster tests, including cross-company isolation.
- [ ] Housing partner shifts tests, including cross-company isolation and
      "operator with no assignment has no shifts".
- [ ] End-to-end: onboarding creates an account with no shifts; staff
      assignment makes shifts visible; offboarding removes the operator from
      the roster.

---

## 4. ADR vs current code

Accurate claims:

- The gateway routes by first path segment only; partner paths have no route.
- `X-API-Key` and the partner surface are contract-only.
- Identity owns `users`; Housing owns assignments and shifts.
- No cleaning-company entity existed before `0007`; it exists now in Identity.
- Compose still publishes `4040`/`4041` on all interfaces.

Still to fix:

1. `infra/compose/secrets/internal_token` does not exist yet.
2. `TestRegisterRejectsPrivilegedAndWorkerRoles` does not exist.
3. SCRUM-150's staff assignment route is JWT `housing_manager`, not an
   internal-token route, and is not merged.
4. Identity contract name/email limits exceed the `users` columns.
5. `operator_id`/`supervisor_id` remain `NOT NULL`; assignment must precede
   scheduling for a shift to be partner-visible.
6. Offboarding leaves the Housing assignment in place until staff release it.
7. `CleaningShift.campusId` is still exposed (not a residence; open question).

---

## 5. Open questions

1. **Re-hiring:** should an offboarded operator's email reactivate the
   existing account instead of returning `409`?
2. **Assignment release on offboarding:** housing staff manually, or a
   token-guarded Identity→Housing call?
3. **Company lifecycle:** who creates companies and rotates keys — admin
   tooling or a pilot seed script?
4. **Campus scope:** can one company operate across campuses? If yes, campus
   belongs on the assignment, not the company.
5. **Suspended-but-rostered operators:** keep `inactive` visible on
   `GET /operators`, or hide it until reactivated?
6. **`campusId` on shifts:** keep it, or drop the last location hint?

---

## 6. First actions

1. Create and wire `internal_token`; loopback-bind `4040`/`4041`; block
   `/api/v1/{identity,housing}/internal/*` at the gateway.
2. Apply Housing `0005` (Identity `0007` is already applied).
3. Regenerate Identity Go and implement the introspection endpoint + internal
   token middleware + tests.
4. Add the gateway `ApiKeyAuth` middleware, cache, limiter, JWT bypass and
   partner routes.
5. Add public contract codegen, then the Identity roster and Housing shifts
   handlers.
