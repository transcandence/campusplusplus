# Campus++ — Stability Report

**Branch:** `SCRUM-XX-STABILITY-REPORT` (merged with `origin/dev` at `4a96cf2`)  
**Base reviewed:** `bd40b41` (`Feat/scrum 200 healthcheck backup status pages (#86)`)  
**Date:** 2026-12-12  
**Scope:** remaining correctness/security bugs + dead code/endpoints to remove before calling the branch stable.

---

## 0. Verification status

| Check | Result |
|---|---|
| `go vet ./...` (gateway, platform, identity, housing) | clean |
| `go test ./...` (gateway, platform, identity) | pass |
| `go test ./...` (housing) | **FAIL**: 3 booking-window tests in `internal/service` |
| `tsc --noEmit` (frontend) | pass |
| `staticcheck -checks=U1000 ./...` | no findings (does not report dead exported symbols) |
| `golangci-lint run --default=none --enable-only unused ./...` | no findings (same limitation) |
| Python test harnesses (`python3 -m py_compile tools/*.py`) | pass |

The branch already fixed the merge-conflict markers that used to break the frontend, but it introduced a booking-window regression in commit `5f21120`.

---

## 1. Blockers — must fix before stable

### B1. Booking window is `10:00–19:59` instead of `20:00–23:59`

- **File:** `services/housing/api/internal/service/cleaning.go:95`
- **Regression commit:** `5f21120` changed `< 20` to `< 10`.
- **Impact:** students can book during the whole working day; the documented `422 outside_booking_window` is wrong for 10:00–19:59.
- **Evidence:**

```text
--- FAIL: TestResolveScheduledDateBookingWindow/before_window
--- FAIL: TestResolveScheduledDateBookingWindow/daytime_closed
--- FAIL: TestCreateCleaningRequestRejectsOutsideWindowBeforeRepo
```

**Fix:**

```go
if now.Hour() < 20 {
    return time.Time{}, model.ErrOutsideBookingWindow
}
```

The same commit deleted `services/housing/api/internal/handler/handler_cleaning_test.go`. Restore that test (or an equivalent) and keep the service tests.

---

### B2. Partner API is unreachable through the gateway

- **Files:** `api-gateway/cmd/server/main.go:43-46`, `api-gateway/internal/middleware/ratelimit.go:142-145`
- **Cause:** middleware order is `PartnerAuth -> JwtAuth -> RateLimiter -> proxy`. `PartnerAuth` injects `X-Partner-Campus-Id`, but `RateLimiter` requires `X-Campus-Id`.
- **Result:** every `/api/v1/partner/*` request returns `401`:

```text
{"code":"invalid_token","detail":"Missing authenticated campus identity."}
```

**Fix (choose one):**

1. In `PartnerAuth`, also set the header expected by the limiter:

```go
r.Header.Set("X-Campus-Id", strconv.FormatInt(info.CampusID, 10))
```

2. Or skip partner paths in the gateway limiter (they already have a per-key limiter):

```go
if isPartnerPath(r.URL.Path) {
    next.ServeHTTP(w, r)
    return
}
```

---

### B3. Service ports expose unauthenticated partner routes

- **File:** `infra/compose/docker-compose.yml:37-38` and `113-114`
- **Problem:** Identity (`4040`) and Housing (`4041`) are published on `0.0.0.0`. Their partner routes are registered with no middleware because they trust the gateway:

  - `services/identity/api/cmd/server/main.go:133-137`
  - `services/housing/api/cmd/server/main.go:116-120`

- **Impact:** anyone who can reach the host ports can spoof `X-Partner-Company-Id` / `X-Partner-Campus-Id` and create operators or read shifts without an API key.

**Fix:**

```yaml
ports:
  - "127.0.0.1:4040:8080"   # identity
  - "127.0.0.1:4041:8080"   # housing
```

Or add a real service-to-service authentication layer on partner routes. Do not treat the Docker network as a security boundary.

---

### B4. `AuthProvider` clears the access token right after loading the session — ✅ fixed

The merge removed the stray `clearTokens()` from the `finally` block in
`frontend/src/providers/auth-provider.tsx`. The `logoutAll` path is now wired
to the header button as well.

---

## 2. Functional bugs — stable target

### F1. Housekeeper page calls an endpoint forbidden to operators

- **Files:** `frontend/src/app/(profiles)/housekeeper/page.tsx:73`, `services/housing/api/internal/service/inventory.go:31-33`, `services/housing/api/internal/model/account.go:31-33`
- **Problem:** `listDormUnits()` returns `403` for `housekeeper_operator` (`CanReadInventory()` only allows manager/supervisor). The call happens before `setTasks(...)`, so the operator sees an error and no tasks.

**Fix:** allow operators to read units of their own campus, or stop calling this endpoint from the operator page and enrich tasks with unit codes server-side.

---

### F2. `GET /identity/me` never returns `phone` or `gender`

- **Files:** `services/identity/api/internal/repository/user.go:230-247`, `services/identity/api/internal/model/user.go:105-118`
- **Problem:** `FindMeByID` selects neither `phone_number` nor `gender`. The profile page always shows empty values and cannot edit them; `UpdateMe` accepts both fields but its response omits them.
- **Fix:** add `u.phone_number, u.gender` to the `SELECT` and `Scan`.

---

### F3. Affiliation chosen at registration is silently ignored

- **Files:** `services/identity/api/internal/handler/auth.go:184-193`, `services/identity/api/internal/service/auth.go:210-213`, `frontend/src/app/(auth)/register/register-form.tsx:229-233`
- **Problem:** the frontend sends `subtypeAttributes.affiliation`, but the handler only reads `campus_code` and `Affiliation` is commented out. Every self-registered user falls back to `um6p`.
- **Fix:** parse and validate `subtypeAttributes.affiliation` (string, one of the enum values), assign it to `RegisterInput.Affiliation`, and keep the `um6p` fallback when omitted.

---

### F4. `userType` contract is inconsistent — ✅ fixed

Self-registration is now `student` only:

- OpenAPI `RegisterRequest.userType` enum is `[student]`.
- `IsSelfRegisterRole` accepts only `RoleStudent`.
- The frontend no longer offers `Worker` and always sends `"student"`.
- `MsgInvalidRole` was updated accordingly; generated Go/TS code was regenerated.

---

### F5. Students with gender `other` can never be housed — ✅ fixed by removing `other`

`other` was removed from the register/profile forms, the validation schema,
`validGender`, and the OpenAPI request/response gender enums. Seed data no
longer creates `other` users. The PostgreSQL enum still contains the legacy
value; no data migration was added, so existing `other` rows remain readable
and are rejected by the housing gender policy until a male/female value is set.
Missing gender is still rejected by the housing policy.

---

### F6. Check-in/check-out do not validate stay dates

- **File:** `services/housing/api/internal/repository/stay.go:194-267`
- **Problem:** a planned stay can be checked in months early or after `end_date`; an active stay can be checked out outside its window.

**Fix:** enforce `start_date <= today <= end_date` on check-in and `today >= start_date` on check-out.

---

### F7. Shift statuses are inconsistent

- **Files:** `services/housing/api/internal/repository/cleaning.go:498-518` and `629-678`
- **Problem:** `cleaning_shift_status.in_progress` is never written. `SkipTask` does not complete/cancel the shift, so a shift whose tasks are all skipped stays `planned` forever.

**Fix:** move the shift to `in_progress` on first task start; complete it when no `pending`/`in_progress` task remains after skip/complete.

---

### F8. Session cleanup and outbox consumer are not wired

- **Session cleanup:** `SessionRetention`, `SessionCleanupInterval`, `SessionRepository.DeleteStale` exist (`identity/config/config.go:36-37`, `repository/session.go:280`) but no goroutine/ticker calls them.
- **Outbox:** `outbox_events` is written (`identity/repository/user.go:71-78`, `repository/partner_operator.go:89-95`) but no worker consumes it.

**Fix (stable version):** either wire both jobs in `cmd/server/main.go` or remove the dead configuration and document the limitation.

---

### F9. Soft-deleted users permanently block their email — ✅ accepted by design

Blocking the email of a soft-deleted account is intentional: identities are
retained for audit and referential integrity, and an email cannot be reused
after deletion. No code change is required.

---

### F10. Scheduler can assign suspended/offboarded operators

- **Files:** `services/housing/api/internal/repository/scheduler.go:25-36`, `repository/scheduler_write.go:314-334`
- **Problem:** operator selection reads only `housekeeper_assignments`; it never checks Identity status. Partner offboarding does not remove the Housing assignment.

**Fix:** filter active operators via Identity, or remove/neutralize assignments on offboarding via an event/outbox.

---

### F11. Partner company deletion is impossible after any offboarding

- **File:** `services/identity/api/cmd/partner-company/main.go:246-290`
- **Problem:** `partner_operators` is `ON DELETE RESTRICT`, and offboarding is a soft delete. Any company that ever had an operator cannot be deleted.

**Fix:** hard-delete roster rows (or detach them) before company deletion, or change the policy/message.

---

## 3. Security / robustness — stable target

### S1. No login rate limiting

`RATE_LIMIT_LOGIN_PER_MIN` is loaded (`identity/config/config.go:82`) but never used. The gateway explicitly skips login/register/refresh. Implement a per-IP + per-email limiter; otherwise brute force and registration spam are unlimited.

### S2. Gateway rate limit is per campus, not per user

`api-gateway/internal/middleware/ratelimit.go:135-160` keys buckets by `X-Campus-Id`. One user can exhaust the quota for the whole campus. Key by `X-User-Id`/session instead.

### S3. JWT validation is incomplete

`platform/go/auth/jwt.go:66-81` validates signature and expiration only. It does not validate `iss`, `aud`, require `exp`, or restrict the algorithm to RS256 (`*jwt.SigningMethodRSA` accepts RS384/RS512). Wire `JWT_ISSUER`/`JWT_AUDIENCE` (currently unused) and use `jwt.WithIssuer`, `jwt.WithAudience`, `jwt.WithExpirationRequired`.

### S4. Access tokens survive logout and role changes

`BearerAuthMiddleware` never checks session revocation. `UpdateUser` revokes sessions only on `status = suspended` (`service/user_admin.go:160-163`); a demoted admin or campus change keeps old privileges until the 10-minute access token expires. Revoke sessions on role/campus/status changes.

### S5. CORS is incompatible with credentials and preflight

`platform/go/httpmw/middleware.go:46-58` returns `Access-Control-Allow-Origin: *` without `Access-Control-Allow-Credentials`. `isPublicRoute` does not handle `OPTIONS`, so the gateway returns 401 to preflight. Same-origin nginx works; cross-origin dev is broken.

### S6. Missing body limits and incomplete timeouts

- Handlers use `ShouldBindJSON` / `io.ReadAll` without `http.MaxBytesReader` (`identity/handler/user_admin.go:273`).
- Housing has only `ReadHeaderTimeout` (`services/housing/api/cmd/server/main.go:122`); add `ReadTimeout`, `WriteTimeout`, `IdleTimeout`.

### S7. Partner key revocation is delayed by the cache

`partnercache.Delete` was added but is never called. A revoked key remains valid for `PARTNER_CACHE_TTL` (45 s). Call `Delete` on `ErrKeyNotFound`, or shorten the TTL.

### S8. Session IP is spoofable

The gateway appends client `RemoteAddr` to any `X-Forwarded-For` (`director.go:94-99`), and Gin trusts all proxies by default. Configure trusted proxies.

### S9. Demo seed contains a predictable partner key and logs passwords

`identity/cmd/seed/main.go:220-227` creates `sha256("demo-partner-key")`; `main.go:185-186` prints passwords. Never run this seed outside local development.

### S10. `INTERNAL_TOKEN` is not validated at startup

If empty, gRPC `ServerAuth` rejects everything (`grpcx/server.go:56`), but services still start. Fail fast in config.

---

## 4. Code to delete for a stable version

### 4.1 Dead Go functions (no reference anywhere in the repo)

| Symbol | Location |
|---|---|
| `CleaningService.Reject` | `services/housing/api/internal/service/cleaning.go:263` |
| `CleaningRepository.RejectRequest` (interface + implementation) | `service/cleaning.go:45`, `repository/cleaning.go:89` |
| `model.IsValidRejectionReason` | `model/cleaning.go:128` |
| `RejectionReasonNoCapacity/NoShift/Expired/StayEnded` | `model/cleaning.go:122-125` |
| `ErrCleaningRequestNotFound` | `model/error.go:22` |
| `ErrInvalidCleaningRequestTransition` | `model/error.go:23` |
| `SessionRepository.DeleteStale` | `identity/repository/session.go:280` (or wire the cleanup job) |
| `Identity.Gender` | `housing/client/identity.go:102` |
| `User.ToMe` | `identity/model/user.go:135` |
| `Session.Active` | `identity/model/session.go:36` |
| `Cache.Delete` | `api-gateway/internal/partnercache/partner_cache.go:83` (or use it for revocation) |
| `Cache.Len` | `partner_cache.go:91` (no test uses it) |
| `WorkerRole.Level` | `platform/go/auth/worker_role.go:21` |
| `WorkerRole.IsSupervisor` | `worker_role.go:34` |
| `WorkerRole.IsOperator` | `worker_role.go:39` |
| `WorkerLevel` and its constants | `worker_role.go:13-18` |
| `scheduler.Block.Valid` | `housing/scheduler/model.go:74` |

**Cascade note:** deleting `CleaningService.Reject` also makes `RejectRequest`, `IsValidRejectionReason`, the `RejectionReason*` constants and the two cleaning-request errors removable. The scheduler uses its own `scheduler.Reject*` constants and `updateRejections`, not this chain.

### 4.2 Dead fields (optional cleanup)

| Field | Location |
|---|---|
| `PartnerContext.KeyID` | `identity/model/operator.go:15` (set, never read) |
| `Claims.CampusID` / `Claims.SessionID` | `housing/handler/auth.go:14-15` (set, never read) |
| `Session.ReplacedBy` | `identity/model/session.go:31` (scanned, never used) |

### 4.3 Endpoints with no consumer at all

| Endpoint | Definition | Recommendation |
|---|---|---|
| `GET /housing/cleaning-requests` | `handler/generated.go:1425` | add a supervisor UI/client, or remove from contract + handler + service + repo |
| `GET /housing/housekeeper-assignments` | `handler/generated.go:1438` | same |
| `DELETE /housing/housekeeper-assignments/{assignmentId}` | `handler/generated.go:1440` | same |
| `GET /readyz` (identity) | `identity/cmd/server/health.go:14` | wire it into healthchecks/K8s, or remove |
| `GET /readyz` (housing) | `housing/cmd/server/health.go:16` | same |

If removing the three Housing endpoints, remove the full stacks:
- `HousingHandler.ListCleaningRequests` → `CleaningService.ListCleaningRequestsForCampus` → `CleaningRepository.ListRequestsForCampus`.
- `HousingHandler.ListHousekeeperAssignments` → `CleaningService.ListHousekeeperAssignments` → `CleaningRepository.ListHousekeeperAssignments`.
- `HousingHandler.DeleteHousekeeperAssignment` → `CleaningService.DeleteHousekeeperAssignment` → `CleaningRepository.DeleteHousekeeperAssignment`.

### 4.4 Endpoints with no application consumer (Postman/docs only)

| Endpoint | Note |
|---|---|
| `POST /identity/auth/logout-all` | TS method exists but is never called by the UI |
| `GET /identity/sessions` | no TS client, no UI |
| `DELETE /identity/sessions/{sessionId}` | no TS client, no UI |
| `GET/POST /identity/users` | no admin UI/client |
| `GET/PATCH/DELETE /identity/users/{userId}` | no admin UI/client |
| `GET /housing/stays/{stayId}` | TS method exists but is never called |
| `POST /housing/housekeeper-assignments` | TS method exists but is never called |
| `GET /housing/healthz` | Postman only; runtime probes use `/livez` |

Keep these if they are planned API surface; otherwise remove them from the contract to avoid maintaining untested code.

### 4.5 Partner endpoints

`GET/POST/PUT/DELETE /api/v1/partner/operators…` and `GET /api/v1/partner/shifts` have **no in-repo consumer**. They are a product surface for external partners, so do not delete them outright — but they must be tested end-to-end through the gateway once B2 is fixed.

### 4.6 Dead TypeScript code

| Symbol | File | Action |
|---|---|---|
| `housingApi.getStay` | `housing/housing.api.ts:65` | remove or add UI |
| `housingApi.createHousekeeperAssignment` | `housing.api.ts:211` | remove or add UI |
| `housingApi.listHousekeeperAssignments` | `housing.api.ts:223` | remove |
| `HttpClientConfig.getRefreshToken` | `client/types.ts:6` | remove (cookie-based refresh) |
| `RefreshRequest` | `identity/identity.types.ts:6` | remove (never sent) |
| `LogoutRequest` | `identity/identity.types.ts:7` | remove (never sent) |
| `LoginFormValues` | `frontend/src/lib/validation/login-schema.ts:14` | remove export |
| `RegisterFormValues` | `frontend/src/lib/validation/register-schema.ts:59` | remove export |
| `ApiError.requestId` / `ApiError.code` getters | `client/errors.ts:42-48` | remove if unused by callers |
| `@platform/ui` package | `platform/ts/ui` | unused by the frontend; `footer.tsx` and `input.tsx` are empty and `index.ts` exports a missing default `Footer` |

### 4.7 Dead Python helpers

| Function | File:line |
|---|---|
| `buffer_minutes` | `tools/scheduler_compare.py:314` |
| `stats_from_batch` | `tools/scheduler_compare.py:188` |
| `pack_tasks` | `tools/scheduler_task_sim.py:267` |
| `schedule_total` | `tools/scheduler_sim.py:361` |

### 4.8 Dead configuration / routes

| Item | Location | Action |
|---|---|---|
| `HousingURL` | `api-gateway/internal/config/config.go:25,47` | remove (routes come from `routes.yaml`) |
| `JWTIssuer` / `JWTAudience` | `identity/config/config.go:29-30` | do not remove: wire them into JWT validation |
| `LogLevel` | identity/housing configs | wire the logger or remove |
| `RateLimitLoginPerMin` | `identity/config/config.go:82` | do not remove: implement the limiter |
| `SessionRetention` / `SessionCleanupInterval` | `identity/config/config.go:36-37` | do not remove: start the cleanup job |
| `health` route | `api-gateway/config/routes.yaml` | remove; the gateway mux already serves `/healthz` |
| `/api/v1/transport` metric label | `api-gateway/internal/middleware/metrics.go` | remove, no transport service exists |

### 4.9 Committed build artifact

`services/housing/api/scheduler` is a **15 MB tracked binary** (`100755`, commit `5f21120`). Remove it:

```bash
git rm --cached services/housing/api/scheduler
echo "services/housing/api/scheduler" >> .gitignore
```

(If you want to keep the local binary, `git rm --cached` only removes it from Git.)

### 4.10 Do not delete these (false positives)

These have no direct call site but are used implicitly or are entry points:

- `statusRecorder.Unwrap` — used by `http.ResponseController` / `errors`.
- `CircuitOpenError.Unwrap` — used by `errors.Is` / `errors.As`.
- `CustomErrorHandler` — passed as a function value in `GinServerOptions`.
- `main` functions — process entry points.
- Methods in `*generated.go` / `*.pb.go` — generated; `RegisterHandlers` is unused but regenerated by `make gen`.
- `UnimplementedInternalIdentityServiceServer` methods — generated gRPC plumbing.

---

## 5. Recommended stable-version plan

### Step 1 — Restore correctness and tests
1. Fix B1 (`now.Hour() < 20`) and re-run `go test ./...` in `services/housing/api`.
2. Restore `handler_cleaning_test.go` or add equivalent coverage.
3. Fix B2 (partner flow) and add a gateway test using `PartnerAuth -> JwtAuth -> RateLimiter -> upstream`.

### Step 2 — Close security gaps
1. Bind service ports to `127.0.0.1` (B3).
2. Implement login rate limiting (S1).
3. Validate JWT `iss`/`aud`/`exp`, restrict to RS256 (S3).
4. Revoke sessions on role/campus changes (S4).
5. Add body limits and HTTP timeouts (S6).

### Step 3 — Fix functional gaps
1. `FindMeByID` phone/gender (F2).
2. Registration affiliation (F3).
3. Stay date checks (F6).
4. Shift status transitions (F7).
5. Scheduler active-operator filtering (F10).

### Step 4 — Remove dead code
1. Delete the `CleaningService.Reject` chain (§4.1).
2. Delete `Identity.Gender`, `User.ToMe`, `Session.Active`, `Block.Valid`, `WorkerRole` helpers.
3. Either use or delete `Cache.Delete/Len`.
4. Delete unused TS methods/types (§4.6).
5. Delete dead Python helpers (§4.7).
6. Remove the tracked scheduler binary (§4.9).
7. Make an explicit decision on dormant endpoints (§4.3) and remove them from the contract if not planned.

### Step 5 — Green gates
```bash
cd services/housing/api && go test ./...
cd services/identity/api && go test ./...
cd api-gateway && go test ./...
cd platform/go && go test ./...
cd frontend && ./node_modules/.bin/tsc --noEmit
make lint
```

Expected final state: all Go tests pass, `tsc` passes, no tracked build artifact, no partner 401, and no documented endpoint without a consumer or a test.

---

## 6. Quick reference — files with the highest impact

| File | Why |
|---|---|
| `services/housing/api/internal/service/cleaning.go:95` | booking-window regression |
| `api-gateway/internal/middleware/ratelimit.go` + `cmd/server/main.go` | partner API 401 |
| `infra/compose/docker-compose.yml` | exposed service ports |
| `services/identity/api/internal/repository/user.go` | missing phone/gender, deleted-email blocking |
| `services/identity/api/internal/handler/auth.go` | ignored affiliation, userType mismatch |
| `services/housing/api/internal/repository/stay.go` | check-in/out dates |
| `services/housing/api/internal/service/stay.go` | gender policy |
| `services/housing/api/internal/repository/scheduler*.go` | suspended operators |
| `services/housing/api/internal/service/cleaning.go:263` | dead `Reject` chain |
| `platform/ts/ui` | unused/broken package |
