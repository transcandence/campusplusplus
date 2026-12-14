# Campus++ — end-to-end Postman collection (Identity + Housing + Partner + Gateway)

One collection that exercises **every implemented HTTP endpoint** of the platform through the API
gateway — Identity (auth, sessions, admin users), Housing (stays, cleaning requests/shifts/tasks,
assignments, lookup), the public **Partner API** (operator roster + partner shifts, `X-API-Key`),
and the **gateway edge** itself (malformed auth, internal-path blocking, header spoofing, wrong
methods, oversized bodies) — plus the **verification-email** flow over local Mailpit and every
**rate limiter** (identity IP limiters, login failure limiter, gateway partner limiters, nginx
partner `limit_req`).

**423 requests · 14 folders · 896 assertions.** Every run creates its own users/stays/requests
with a unique suffix and cleans them up. Expectations were written against the **implemented
code** (handlers/services/middleware) and verified live with Newman — where the OpenAPI specs
disagree with the code, the tests assert the code and the difference is listed in §9.

The last-but-one folder is a dedicated **hacker layer** (JWT forgery, cookie attacks, injection
payloads, spoofing, parser differentials, session-cap exhaustion, CORS abuse) written as if an
elite attacker were probing every surface; the final folder is a **manual circuit-breaker fault
injection** procedure (default-skipped, §10).

---

## 1. Prerequisites

```bash
make dev-up                       # stack + Mailpit (verification mail, NOT Mailtrap)
make seed service=identity        # seeded accounts + partner companies/keys (below)
make seed service=housing         # residences/units
make seed service=assignments     # housekeeper_assignments (scheduler eligibility)
```

* Gateway via nginx: `https://localhost/api/v1` (self-signed cert → Newman needs `--insecure`).
* Mailpit: `http://localhost:8025` (UI + API, no token). The collection **clears the inbox** in
  Setup and reads verification tokens back from the Mailpit API.
* Seeded partner keys (dev only, from `services/identity/api/cmd/seed`):
  `demo-partner-key` → *Demo Cleaning Co* (worker@campus.ma on roster),
  `other-partner-key` → *Other Cleaning Co* (cross-tenant checks). Outside dev seed, mint a key
  with `services/identity/api/cmd/partner-company create-key --name "<company>"` (raw key shown
  once) and set `{{partnerApiKey}}` / `{{otherPartnerApiKey}}`.
* Optional — scheduler-seeded positives (shift assign/unassign, task start/complete/skip):
  `make demo N=20` seeds today's pending requests, runs the real scheduler and assigns
  worker@campus.ma shifts with tasks. Without it those requests assert their documented 404
  branch explicitly (see §7); with it they execute the real state machines.
* **Pacing:** identity limiters are fixed 60s windows per IP (login 10, register 5, …).
  Wait ≥60s between back-to-back runs or use `--delay-request 250` (recommended below).
  The collection's auth requests also retry-loop on 429, so a hot window degrades to a slow
  pass instead of a failure — but two immediate full runs will still collide on register/login.

## 2. Import / run

**Postman:** Import both files, select environment **Campus Local**, run the collection
top-to-bottom (folder order matters; **Rate Limiters must stay last**).

**Newman (used for verification here):**

```bash
cd /home/_hippo/dev/campus
npx newman run infra/postman/campus.postman_collection.json \
  -e infra/postman/campus.local.postman_environment.json \
  --insecure --delay-request 250
# different seed passwords:  --env-var adminPassword=... (one per role)
# different partner keys:    --env-var partnerApiKey=... --env-var otherPartnerApiKey=...
```

`--insecure` is for the local self-signed nginx cert only — never against a real environment.

## 3. Environment (`campus.local.postman_environment.json`, 156 vars)

Pre-filled (dev seed values, runs as imported): `baseUrl=https://localhost/api/v1`,
`rootUrl=http://localhost:8080`, the five seeded role e-mails/passwords
(admin/manager/supervisor/worker-operator/`housing@campus.ma`, Sara), `partnerApiKey`,
`otherPartnerApiKey`, `partnerKeyHash` (= sha256 of the demo key), `campusId=1`, `mailpitApiBaseUrl`.

Written at runtime (leave empty): all `*AccessToken`/`*RefreshToken`, `*Id`, run e-mails/phones/
passwords (`partnerOperator*`, `resendStudent*`, …), verification tokens, scheduler discovery
vars (`schedShiftId`, `workerShiftId`, `schedTask*Id`, …), dates.

Fill in only if you need them: `internalApiToken` (from `infra/compose/secrets/internal_api_token`
— never commit a real value; used only by the direct Internal folder), `identityDirectUrl`
(default `http://localhost:4040`), `tomorrowOverride` (Ramadan UTC+0 edge).

## 4. Run order — what each folder proves

| # | Folder | Requests | What happens |
|---|---|---|---|
| 1 | Setup | 7 | Clears Mailpit, generates run suffix/e-mails/phones/passwords/dates (Africa/Casablanca), health probes, registers 4 students (main/peer female Rabat, male Rabat, remote Benguerir). |
| 2 | Email Verification | 23 | Mailpit fetch+extract+verify for the 4 students, **then a resend-positive sequence**: register → login-blocked 403 → resend ×2 (204, cooldown) → newest-email token → wrong-password 400 (not consumed) → correct 204 → replay 400 → login 200 → /me active. |
| 3 | Auth | 14 | One login per role + run students. **Cookie transport**: refresh tokens are parsed from `Set-Cookie` (see §8). Rotation, 2nd/3rd sessions, refresh-reuse family revocation, unknown-token 401. |
| 4 | Identity | 28 | `/me` GET/PUT (incl. `{}` no-op via Negative/88), e-mail change + re-login, sessions list/revoke, per-role `/me`, full admin users API (list filters/pagination, create worker, get, demote, suspend→session-revoke→403 login, reactivate, login again). |
| 5 | Housing | 49 | Residences/units discovery, stay create (+10 validation/conflict cases), check-in/out/cancel state machine, cleaning booking (booking-window aware: 201 in-window/demo, else asserted 422), quota, assignments create (+negatives). |
| 6 | Housing — Supervisor, Shifts & Tasks | 57 | Campus cleaning-request list, campus shift list (+discovery), **shift assign/unassign/re-assign**, **task start/complete/skip + invalid transitions** (conditional on seeded plan, §7), completed/cancelled propagation, **users/lookup scoping** (manager/supervisor/housing-operator/student/operator), **assignments list + DELETE** (+404/403). |
| 7 | Partner API | 35 | Demo-key roster list/onboard (+409 dup, 422 short-pw/invalid-email/strict `residenceId`, missing field), PUT update (+strict, +404, +cross-tenant 404), **operator login → /me worker claims → supervisor lookup → housing assignment**, partner shifts today/filtered/other-tenant, missing/invalid/JWT-instead-of-key 401s, **X-Partner spoofing stripped**, password rotation (+old 401, new 200), assignment release, offboard 204 → absent → idempotent 204 → login 403. |
| 8 | Negative tests | 93 | 401/403/400/404/409/422 matrices for both services: authz per role, enumeration resistance, malformed JSON (identity 422 / housing 400), strict vs lax unknown fields, invalid filters, admin self-protection, pagination/sort validation, verification negatives (pending login 403, wrong-password, consumed token, resend anti-enumeration), bad-input edges (empty bodies, `userType=admin`, 73-char password, `studentId=0`, invalid slot/occupancy, non-numeric IDs). Register/login/refresh clusters retry-loop on 429. |
| 9 | Gateway & Edge Cases | 15 | Bare `Bearer`, Basic scheme, garbage JWT → gateway 401 `invalid_token`; **internal introspect blocked 404** (with bearer and with internal token); unknown route 401-anon/404-auth; wrong methods 405+Allow (both services); oversized 1.1MB register → 422; text/plain login → 422; **X-User-*/X-Campus-Id spoofing ignored**; partner route ignores JWT. |
| 10 | Security — Hacking & Abuse | 59 | Hostile layer (§4a): JWT forgery/tamper (none, HS256-with-public-key, expired, wrong-iss, wrong-aud, no-exp, flipped signature), header malformations, bearer-only/wrong-case/duplicate-cookie refresh attacks, parser differentials (duplicate JSON keys last-wins, missing Content-Type, uppercase/spaced e-mail login), SQLi payloads (login/search/unitType), path normalization/case tricks, public-route method bypass, CORS wildcard + **preflight gap**, logout→stateless-access-token window, immediate suspension on both services, demoted-admin fresh-role rejection, **10-session cap eviction loop (12 logins)**, mass-assignment attempt, int64-overflow/negative IDs, partner-key case/padding/query tricks, conditional revoked-key probe, remote-campus isolation. Disposable users self-clean inside the folder. |
| 11 | Cleanup | 30 | Cookie logouts for every session (incl. partner/resend/housing-operator), logout-all, residue checks (no planned/active stays, empty run lists), admin soft-delete of every run-owned user (students, admin-created worker, partner operator, resend student, pending student), deleted-user login 403s. |
| 12 | Internal Introspection (direct) | 1 | Conditional direct-to-identity probes (no-token 401, good hash 200, unknown hash 404, short hash 422) via `sendRequest`. Skips explicitly unless `identityDirectUrl`+`internalApiToken` are set and reachable (§10). |
| 13 | Rate Limiters (run last-but-one) | 9 | Loop-until-429 per limiter (§6), incl. **XFF-rotation resistance** and the **gateway generic per-user bucket**. Near-last on purpose: it consumes the windows. |
| 14 | Circuit Breaker (manual fault injection) | 3 | Gated manual procedure (§10): opens after 5 consecutive upstream failures (30s), per-upstream isolation, half-open recovery. **Skip-passes by default**; enable only with housing stopped (§10). Placed last so fault injection can never disturb other folders. |

### 4a. Security folder threat model

Assumes a hostile user with network access to the public/base URLs, a stolen/old token or two,
and knowledge of the APIs (they are documented). For each surface the tests assert the *protective*
outcome where the code provides one, and *characterize* the outcome (labelled KNOWN GAP/WINDOW)
where it currently doesn't — so a future hardening change flips the characterization test red and
forces a conscious update. Covered classes: token forgery & alg confusion (§9.12), credential
substitution (query/bearer-only refresh/wrong-case cookies), parser differentials across stacks
(Go JSON duplicate keys, Content-Type indifference, header OWS trimming, slash/dot/percent path
normalization against gateway+nginx+gin routing), injection (SQLi strings in every interpretable
field), authorization freshness (suspension immediate ✓, demotion immediate ✓, logout-revocation
of access JWTs ✗ window), session exhaustion (cap 10 ✓), tenant isolation (partner keys, campuses,
students/operators scoping), CORS (wildcard ✗, preflight-to-public-routes broken at gateway ✗),
and limiter bypass attempts (XFF rotation ✗). Raw-socket attacks (request smuggling, slowloris,
header floods) and timing side-channels are **not** Postman-testable — see §10.

## 5. Endpoint map (implemented code = truth)

Gateway mounts (`api-gateway/config/routes.yaml`): `/api/v1/identity`→identity (strip `/api/v1`),
`/api/v1/housing`→housing (strip), `/api/v1/partner/operators`→identity (no strip),
`/api/v1/partner/shifts`→housing (no strip), `/healthz`→identity. Public routes:
login/refresh/logout/register/verify-email/resend-verification + both healthz
(`api-gateway/config/public_routes.yaml`). All paths below are relative to `{{baseUrl}}`.

**Identity** (`services/identity/api/internal/handler/generated.go:1338-1354`, + health/metrics in `cmd/server/main.go`):
`POST auth/register|login|refresh|logout|logout-all|verify-email|resend-verification`,
`GET|PUT /me`, `GET /sessions`, `DELETE /sessions/{id}`,
`GET|POST /users`, `GET|PATCH|DELETE /users/{id}`,
`POST /internal/partner-keys/introspect` (internal-only, §10),
`GET /healthz|/livez|/readyz`, `GET /metrics` (direct-service probes, §10).
Coverage: Auth + Identity + Negative + Gateway folders (every row above has positive,
authn, authz and bad-input cases).

**Housing** (`services/housing/api/internal/handler/generated.go:1444-1468`):
`GET|POST /stays`, `GET /users/lookup`, `GET /stays/{id}`, `POST /stays/{id}/check-in|check-out|cancel`,
`GET /me/stay`, `GET|POST /cleaning-requests`, `GET /me/cleaning-requests`, `GET /me/shifts`,
`GET /shifts`, `POST /shifts/{id}/assign|unassign`, `GET /cleaning-tasks`,
`POST /cleaning-tasks/{id}/start|complete|skip`, `GET /residences`, `GET /dorm-units`,
`GET|POST /housekeeper-assignments`, `DELETE /housekeeper-assignments/{id}`, `GET /healthz`
(+ direct `/livez|/readyz|/metrics` as identity).
Coverage: Housing + Housing-Extra folders (every row; seeded positives conditional per §7).

**Partner** (`services/{identity,housing}/api/internal/partner/generated.go`):
`GET|POST /partner/operators`, `PUT|DELETE /partner/operators/{id}` (identity),
`GET /partner/shifts` (housing). Coverage: Partner API folder, end to end including the
identity-login → housing-assignment bridge.

## 6. Rate limiters (all of them)

| Limiter | Where | Limit | Proven by |
|---|---|---|---|
| Login IP | identity `handler/ratelimit.go` (`RATE_LIMIT_LOGIN_PER_MIN`) | 10/min/IP fixed window | Rate/01 loop → 429 `rate_limited` + Retry-After |
| Login failure (per e-mail) | identity `FailureLimiter` (10 fails / 15min, `handler/auth.go`) | 10 fails then 429 | Rate/01 (same throwaway e-mail; either layer may fire first). Real accounts unaffected — success resets the counter. |
| Refresh IP | `RATE_LIMIT_REFRESH_PER_MIN` | 30/min | Rate/02 |
| Register IP | `RATE_LIMIT_REGISTER_PER_MIN` | 5/min | Rate/03 (invalid bodies count: limiter precedes validation) |
| Verify-email IP | `RATE_LIMIT_VERIFY_PER_MIN` | 10/min | Rate/04 |
| Resend IP | `RATE_LIMIT_RESEND_PER_MIN` | 5/min | Rate/05 |
| Partner per-key | gateway `PartnerAuth` (`PARTNER_RATE_LIMIT_PER_MIN`) | 60/min/key token bucket | Rate/06 |
| Partner pre-auth | gateway (burst 20, `PARTNER_PREAUTH_PER_MIN=60`) per source IP | burst→429 | Rate/07 (invalid key loops) |
| Gateway generic per-user | gateway `middleware/ratelimit.go` `NewRateLimiter(100, 10)` — bucket **100, refill 10/s**, keyed by JWT user-id; public+partner routes exempt | 429 `rate_limit_exceeded` + Retry-After | Rate/09 (loop GET /me with admin bearer; distinct code from identity's `rate_limited`) |
| Login XFF-rotation resistance | nginx overwrites XFF with `$remote_addr`; gateway resolver trusts only `TRUSTED_PROXY_CIDRs` (nginx /32); identity `TRUSTED_PROXIES` private ranges | spoofed XFF/X-Real-IP still 429 at ~10 | Rate/08 (rotating XFF **and** e-mail per attempt; verified live) |
| nginx partner `limit_req` | `infra/compose/nginx/nginx.conf` zone=partner | 20r/s burst 40 on `/api/v1/partner/*` | Documented in Rate/06-07 descriptions; unpaced Newman loops hit nginx 429 (text/html) first, so the loop paces ~150ms to reach the gateway buckets. Verified by curl both ways. |
| Verification resend cooldown/cap | identity service+repo (`EMAIL_VERIFICATION_RESEND_COOLDOWN=60s`, daily cap 5) | 2nd resend suppressed, still 204 | Email Verification/07-08 + §4 |
| Register duplicate-pending replace cooldown/cap | same config | re-register pending replaces token (cooldown/cap) | Setup duplicates are avoided by run suffixes; behaviour noted in Negative/24-25 area. |

Auth-endpoint clusters elsewhere in the collection retry-loop on 429 (same credentials, until the
fixed window resets) instead of failing — pacing is a test-environment concern, not a product bug.

## 7. Scheduler-seeded coverage (shifts & tasks)

Shifts/tasks are created **only** by the housing scheduler CLI (`cmd/scheduler`), never by HTTP.
Housing-Extra therefore *discovers* data (first planned shift today/tomorrow; worker@campus.ma's
shifts today and their pending tasks) and:

* **seeded** (`make demo N=20`, or `make scheduler mode=write SUPERVISOR_ID=<supervisor-id>`):
  assign→unassign→re-assign, start→double-start 409→complete→restart 409, skip,
  complete-from-pending 409, and propagation to completed/cancelled requests all execute for real;
* **unseeded**: the same requests assert the 404 branch with an explicit `SKIP positive …` test
  name, so a clean-DB run is still green and honest about what was not exercised.

All role/validation negatives for these endpoints are deterministic and run either way.

## 8. Auth transport truth (read before editing Auth requests)

Implemented code issues the refresh token **only** as an `HttpOnly` cookie
(`refresh_token`, `Path=/api/v1/identity/auth`); login/refresh JSON bodies contain only
`{accessToken, tokenType, expiresIn}`. Refresh and logout **read only the cookie** (JSON body is
ignored — malformed body + valid cookie refreshes fine; valid body token + no cookie is 401).
The collection therefore parses `Set-Cookie` at login/refresh and sends
`Cookie: refresh_token={{…RefreshToken}}` explicitly (Newman's jar would otherwise replay stale
cookies nondeterministically — Negative/36-38 pin this down). This differs from
`openapi.yaml` (`RefreshRequest.refreshToken` body) — see §9.

## 9. Spec vs. code differences (asserted = code)

1. Identity server URL in spec `http://localhost:8080/v1`; actual gateway prefix `/api/v1`
   (+`/identity` mount). Housing spec's `/api/v1` is correct.
2. JWT is **RS256** (spec identity says HS256); claims include `user_id`/`worker_role`/
   `family_id` beyond the documented set; `campus_id` is numeric.
3. Refresh/logout are **cookie-only** (§8); spec implies body tokens (missing body token → spec
   422, code 401 `invalid_refresh`; malformed refresh body → code ignores it).
4. Identity validation errors are plain `Problem` (no `errors[]`) with `type: about:blank`;
   Housing/Partner validation errors carry `errors[]`. Spec advertises `https://api.campus.ma/…`
   types (gateway 401 excepted). Gateway `requestId` is 32 hex chars, not a UUID.
5. Identity does **not** enforce `additionalProperties:false` (unknown fields ignored);
   Housing `POST /stays` and **both Partner surfaces** reject unknown fields (400/422).
6. Registration: only `campus_code` of `subtypeAttributes` is read; `affiliation` is always
   stored `um6p`. Duplicate-contact code is `user_already_exists` (spec example:
   `duplicate_contact`).
7. `UserMe.workerRole` is omitted (not `null`) for non-workers (`omitempty`).
8. Oversized bodies (>1MiB, identity `MaxBytesReader`) surface as **422** `validation_failed`,
   not 413.
9. Housing `campusId`/`status` query filters: campus is overwritten from the JWT; invalid
   `status`/`unitType`/`occupancy`/task-status return undocumented 422s (asserted).
10. Stay window validation (`stay_not_started`) runs **before** transition/duplicate checks —
    Housing/25,31,33 assert the codes that actually fire.
11. Method-not-allowed is a proper 405 problem+json + `Allow` (both services); unknown routes
    are 401 anonymous / 404 authenticated at the gateway.
12. **Gateway uses a stale pinned auth library.** `api-gateway/go.mod` has no `replace` for
    `platform/go`, so the gateway binary verifies JWTs with pseudo-version
    `v0.0.0-20261202030538` whose `VerifyAccessToken` enforces **neither issuer/audience nor
    required expiry** (identity/housing use the local `replace` version which enforces all
    three). Tokens with wrong iss/aud or no exp therefore pass the gateway and are rejected by
    the services — end-to-end still 401 everywhere (Security/04-06), but gateway-side defence
    is weaker than it looks. Fix: add the same `replace` to `api-gateway/go.mod` (Docker build
    context already copies `platform/go/`) and rebuild. Also note the pinned keyfunc accepts
    any RSA method (RS384/512 too); the local version pins RS256 only.
13. **Stateless access-token window after logout/session-revoke.** Services verify signature +
    per-request user status, not session revocation: a logged-out session's access JWT keeps
    working on both services until its 10-minute expiry (Security/22 characterization; verified
    live). Suspension and role demotion, by contrast, are enforced **immediately** (per-request
    DB status / fresh role reads — Security/24-25, 31), contrary to the spec's stale-claim note.
14. **CORS is wildcard and gateway breaks public-route preflights.** Platform CORS emits
    `Access-Control-Allow-Origin: *` (no credentials header) on both services — any origin can
    read bearer-authorized responses it already holds a token for (Security/43,45). And browser
    preflights (`OPTIONS` without Authorization) to *public* routes (login/register/…) are
    rejected 401 by gateway JwtAuth, which only exempts the exact public method+path — third-
    party browser integrations cannot preflight those endpoints (Security/44). Same-origin
    frontend (nginx) is unaffected. Harden: allow-list origins at the gateway, exempt OPTIONS
    preflights there, add security headers at nginx (none are set today: no HSTS/CSP/X-Frame/
    nosniff on API responses).
15. **Cookie `Secure` is environment-dependent.** Refresh cookie is `HttpOnly; SameSite=Lax;
    Path=/api/v1/identity/auth` with `Secure` only when `COOKIE_SECURE=true` (dev compose:
    **false** for local HTTP; production must set true — code default is true). Security tests
    assert HttpOnly/SameSite/Path always, and logout clearing (`Max-Age=0`).

Historical, now fixed in code (kept as regression tests): `GET /identity/users?role=bogus` → 422
(not 500); cleaning-task list scan mismatch (now 21 destinations); **partner introspection
bulkhead double-acquire leak** in `api-gateway/internal/middleware/partner.go` — every cache-miss
introspection acquired two bulkhead slots and released one, so after
`PARTNER_INTROSPECT_MAX_INFLIGHT` (32) misses since gateway start, all partner auth degraded to
503 `upstream_unavailable`. Fixed alongside this collection (single acquire + deferred release;
`go test` middleware package passes); Partner/35 and Rate/06-07 are its regression tests.
Restart/rebuild the gateway after pulling that fix, or partner calls will 503 once the leaked
slots from an old process are exhausted — valid-key calls still work from the 10s cache.

## 10. Known gaps / direct-only probes

| Surface | Why not in the main run |
|---|---|
| `POST /identity/internal/partner-keys/introspect` (direct) | Gateway blocks `/internal/*` externally (asserted 404 in Gateway/04-05). The Internal folder probes it directly **only** when `{{identityDirectUrl}}` + `{{internalApiToken}}` are set and the port is reachable (publish identity :8080 or run Newman in the compose network). Verified manually via `docker exec` against the container during development (200 known / 404 unknown / 401 no token). |
| `GET /livez|/readyz|/metrics` (both services), gateway `/healthz` on :8080 | Not routed through nginx/gateway to the host. Probe inside the network, e.g. `docker compose exec api-gateway wget -qO- http://identity:8080/readyz`. Housing/identity contract healthz **is** covered (Setup + Housing/01). |
| Expired JWT | Cannot be forged from Postman (no private key); garbage/truncated tokens cover the same verify path (Gateway/03). |
| `last_admin` guard | Unreachable via API (self-protection fires first; any other admin actor is a second admin). Negative/61-63 cover `cannot_modify_self`. |
| Scheduler CLI, seeds, partner-company CLI | Not HTTP surfaces. Seeding them is documented in §1/§7; partner keys are minted by CLI. |
| Email deliverability beyond Mailpit | Production SMTP (Mailtrap/Resend) is out of scope; the collection asserts the platform-side flow against local Mailpit only. |
| **Circuit breaker (live trip/recovery)** | Manual-only gated folder (last). Procedure: (1) fresh login, note `managerAccessToken`; (2) `docker compose -f infra/compose/docker-compose.yml stop housing`; (3) run **only** the Circuit Breaker folder via Newman `--folder "Circuit Breaker (manual fault injection)"` with `--env-var enableCircuitBreakerTest=true --env-var circuitFaultBaseUrl=https://localhost/api/v1 --env-var managerAccessToken=<fresh>` — CB/01 loops housing health until `503 circuit_breaker_open` + Retry-After (5 consecutive transport failures, 30s open), CB/02 proves identity unaffected; (4) `docker compose ... up -d housing`, wait ≥30s, re-run CB/03 alone (half-open probe `200` closes it). Breaker semantics (threshold 5, neutral 4xx, success resets, generation-guarded permits) are unit-tested in `api-gateway/internal/proxy/circuit_breaker*_test.go`. |
| Raw-socket attacks (smuggling, slowloris, header/document floods, TLS attacks) | Not expressible in Postman/Newman. Mitigations present in code/config (nginx `client_header_timeout 15s`, `MaxHeaderBytes 16K` at gateway, proxy timeouts 3–30s) are listed here for manual/tool-based testing (e.g. h2spec, slowhttptest). |
| Timing side-channels | Login does dummy bcrypt for unknown e-mails (code-level constant-work), but HTTP timing assertions are flaky in CI and intentionally not asserted. |

Residual data an HTTP run cannot remove (by design — no DELETE endpoints): ended/cancelled
stays, terminal cleaning requests, seeded-by-scheduler shifts/tasks. Run-created users,
assignments and partner operators **are** deleted in Cleanup.

## 11. Verification

```bash
npx newman run infra/postman/campus.postman_collection.json \
  -e infra/postman/campus.local.postman_environment.json --insecure --delay-request 250
# → 423 test-scripts, 896 assertions, 0 failed (verified 2026-12-14, 6m47s incl. limiter loops;
#    request count in the summary is higher because sendRequest loops execute thousands of HTTP calls)
# Re-run after:  make demo N=20   (scheduler positives in Housing-Extra execute for real)
# Circuit breaker: manual gated procedure in §10 (folder skip-passes by default).
```

## 12. Files

| File | Purpose |
|---|---|
| `campus.postman_collection.json` | 423 requests in 14 folders (table in §4). |
| `campus.local.postman_environment.json` | 156 vars; seeded dev credentials/keys + offline JWT attack fixtures (none/HS256-confusion/expired/wrong-iss/wrong-aud/no-exp, signed with the dev keypair — regenerate if dev keys rotate; all still reject as invalid-signature otherwise) pre-filled, everything else runtime-written. |
| `README.md` | This file. |
