# API Gateway Service (`api-gateway`)

> Source of truth: the code in `api-gateway/` and the compose/infra files at the current tree. Where existing docs, comments or README disagree with the code, the code is documented here and the disagreement is listed in [Discrepancies](#12-discrepancies).

## 1. Purpose and role

`api-gateway` is a Go HTTP service (`api-gateway/go.mod`: `github.com/transcandence/campusplusplus/api-gateway`) and the single backend entry point behind Nginx. It:

- routes `/api/*` requests to `identity:8080` or `housing:8080` from a YAML route table (`api-gateway/config/routes.yaml`),
- authenticates users with RS256 JWT bearer tokens and partner clients with `X-API-Key`,
- applies two in-memory token-bucket rate limiters (per user and per partner key),
- wraps upstream calls with per-upstream circuit breakers and HTTP timeouts,
- returns RFC 9457-style `application/problem+json` errors,
- exposes Prometheus metrics on `/metrics` and liveness on `/livez`.

Nginx terminates TLS on `:443` (HTTP `:80` redirects with `308`) and proxies API traffic to `api-gateway:8080`; the gateway itself serves plain HTTP on its internal Docker network (`infra/compose/nginx/nginx.conf:34-91`, `infra/compose/docker-compose.yml:2-28`, `api-gateway/cmd/server/main.go:70-78`).

```mermaid
flowchart LR
    C[Client / Browser] -->|HTTP :80 redirect / HTTPS :443| N[Nginx<br/>container :80/:443]
    N -->|/api/* -> http://api-gateway:8080| G[api-gateway<br/>:8080]
    N -->|/ -> http://frontend:3000| F[frontend<br/>:3000]
    G -->|/api/v1/identity, /healthz| I[identity<br/>:8080]
    G -->|/api/v1/housing| H[housing<br/>:8080]
    G -->|/api/v1/partner| I
    G -->|/api/v1/partner/shifts| H
    G -.->|GET /identity/internal/partner-keys/keyset, every PARTNER_KEYSET_REFRESH| I
    P[Prometheus] -->|GET /metrics| G
    GA[Gatus] -->|GET /livez| G
```

## 2. What was built

| Feature | What the code does today | Source reference |
|---|---|---|
| Config loading | Loads env vars (and tries `../../.env`), validates required values, loads both YAML route files. | `api-gateway/internal/config/config.go:37-115` (`Load`, `LoadFromEnv`) |
| Declarative routes | Strict YAML route schema: `id`, `prefix`, `upstream` (HTTP/S origin only), `strip_prefix`; rejects duplicates/invalid paths. | `api-gateway/internal/config/routes.go:15-24,81-137` (`LoadRoutes`, `Validate`) |
| Reverse proxy routing | Builds a Go `httputil.ReverseProxy`; sorts routes longest-prefix-first; rewrites scheme/host/path and strips configured prefix. Static load at startup only (no watcher). | `api-gateway/internal/proxy/proxy.go:32-63` (`NewProxy`), `api-gateway/internal/proxy/director.go:22-58` (`newDirector`), `api-gateway/cmd/server/main.go:34-37` |
| Forwarding headers / request ID | Ensures a valid UUID `X-Request-Id` on outbound requests; sets `X-Forwarded-Proto`/`X-Forwarded-Host` when absent. Leaves `X-Forwarded-For` to Nginx/`httputil`. | `api-gateway/internal/proxy/director.go:10-16,48-57` |
| Public-route allowlist | Exact method+path allowlist loaded from YAML; validated non-empty, unique ids/paths, method restricted to `GET`/`POST`. | `api-gateway/internal/config/routes.go:26-79` (`LoadPRoutes`, `validatePRoute`), `api-gateway/config/public_routes.yaml` |
| JWT authentication | Strips client `X-User-Id`, `X-User-Role`, `X-Campus-Id`, `X-Session-Id`; blocks `/api/v1/{identity,housing}/internal*` with `404`; allows public routes and partner paths; verifies `Bearer` RS256 token; injects trusted identity headers. No role authorization at the gateway. | `api-gateway/internal/middleware/auth.go:18-119` (`JwtAuth`, `isPublicRoute`, `isInternalPath`), `platform/go/auth/jwt.go:65-104` (`VerifyAccessToken`) |
| Partner API-key authentication | For paths `/api/v1/partner` or `/api/v1/partner/*`: reads and removes `X-API-Key`, removes all `X-Partner-*`, `X-Internal-Api-Token`, `X-Internal-Token`; resolves SHA-256 lowercase hex key hash in local snapshot; fails closed on cold/stale snapshot; enforces per-key limiter; injects `X-Partner-Company-Id`, `X-Partner-Campus-Id`, `X-Partner-Key-Id`. | `api-gateway/internal/middleware/partner.go:15-22,44-53,66-134` (`PartnerAuth`, `stripClientIdentityHeaders`) |
| Partner keyset poller | Background goroutine fetches `GET {IDENTITY_URL}/identity/internal/partner-keys/keyset` with `X-Internal-Api-Token` and `If-None-Match`; stores an atomically replaced in-memory snapshot; `304` refreshes age; rejects malformed hashes/null entries; 2-confirmation guard before replacing non-empty snapshot with empty; keeps last good snapshot on error until max staleness. | `api-gateway/internal/partnerkeys/client.go:16,51-121`, `keyset.go:28-91`, `poller.go:55-150`, `api-gateway/cmd/server/main.go:39-52` |
| User rate limiter | In-memory token bucket keyed by `X-User-Id` (set by JWT middleware); hard-coded capacity 100, refill 10 tokens/s; skips exact public routes and partner paths; inactive bucket cleanup (10 min timeout checked at most every 1 min); `429` + `Retry-After`. | `api-gateway/internal/middleware/ratelimit.go:14-151`, initialized at `api-gateway/cmd/server/main.go:60-61` |
| Partner rate limiter | In-memory token bucket keyed by resolved `KeyID`; `PARTNER_RATE_LIMIT_PER_MIN` used as both per-minute rate and burst; shared by all partner routes; `429` + `Retry-After`. | `api-gateway/internal/ratelimit/partner_ratelimit.go:22-129`, `api-gateway/cmd/server/main.go:56` |
| Circuit breaker | One breaker per upstream `scheme://host`; states Closed/Open/HalfOpen; opens after 5 failures; stays open 30 s; one half-open probe at a time. Counts transport errors and upstream `500`/`503` as failures, `2xx`/`3xx` as success, other statuses and context cancellation/deadline as neutral. Returns `503 circuit_breaker_open` with `Retry-After`. | `api-gateway/internal/proxy/circuit_breaker.go:17-20,56-208`, `circuit_breaker_Transport.go:37-187` |
| Upstream HTTP transport | Dial timeout 3 s, keep-alive 30 s, response-header timeout 5 s, idle timeout 90 s, expect-continue 1 s, 100 max idle conns / 10 per host. | `api-gateway/internal/proxy/transport.go:9-34` (`NewUpstreamTransport`) |
| Error responses | One Problem Details writer: `application/problem+json`, fields `type`, `title`, `status`, `code`, `detail`, `instance`, `requestId`; validates incoming `X-Request-Id` as UUID or generates a new UUID; writes `X-Request-Id`. Proxy error handler maps unmatched route `404`, circuit open `503`, other upstream errors `502`. | `api-gateway/internal/problem/problem.go:16-64`, `api-gateway/internal/proxy/error.go:12-45` |
| Liveness endpoint | Local `GET /livez` outside middleware returns `200 {"status":"ok"}`; used by compose healthcheck and Gatus. | `api-gateway/cmd/server/health.go:7-13`, `infra/compose/docker-compose.yml:20-25`, `infra/compose/gatus/config.yaml` |
| Health proxy route | `GET /healthz` is a public proxied route to `identity:8080/healthz` (not a local handler; see Discrepancies). | `api-gateway/config/routes.yaml:12-15`, `api-gateway/config/public_routes.yaml:18-20` |
| Prometheus metrics | Counters/histograms/gauges for HTTP requests, duration, in-flight, partner auth results, partner limiter rejections, partner keyset size/age/refresh results. `GET /metrics` served by `promhttp` outside middleware. | `api-gateway/internal/middleware/metrics.go:13-139`, `api-gateway/internal/partnerkeys/metrics.go:11-38`, `api-gateway/cmd/server/main.go:67` |
| Server lifecycle | Timeouts: ReadHeader 5 s, Read 30 s, Write 30 s, Idle 60 s, MaxHeaderBytes 16 KiB. On SIGINT/SIGTERM cancels poller then `Shutdown` with 15 s timeout, force-close fallback. | `api-gateway/cmd/server/main.go:70-108` |
| Logging | Auth middleware and keyset poller use JSON `slog` to stdout; proxy circuit-breaker code uses default `slog`; main uses standard `log`. No per-request access log middleware. | `api-gateway/internal/middleware/auth.go:16,61-66,73-77,82-117`, `api-gateway/internal/partnerkeys/poller.go:37-43,83,127-137`, `api-gateway/internal/proxy/circuit_breaker_Transport.go:54-181`, `api-gateway/cmd/server/main.go:50,85,92,101,108` |
| Not implemented in gateway code | CORS headers/middleware, retries, route hot reload, load balancing/multiple upstream targets, tracing/OpenTelemetry, role-based authorization, request-body validation, readiness endpoint `/readyz`, automated tests. | Search across `api-gateway/`; no matching code; `api-gateway/go.mod:5-11` dependencies; no `_test.go` files |

### Module evidence

- **Backend as microservices (Major, 2 pts)** — gateway supports the single external API entry and routes by config to two separately deployed services (`identity:8080`, `housing:8080`) over HTTP; service-internal gRPC/DB architecture is outside this service. No message queue or service-discovery integration exists in the gateway.
- **Public API (Major, 2 pts)** — gateway enforces `X-API-Key` authentication, hashes keys, fails closed on unknown/stale keys, and enforces a per-key rate limit shared across partner surfaces. The actual public endpoints (`GET/POST/PUT/DELETE` on `/api/v1/partner/operators`, `GET /api/v1/partner/shifts`) and their docs/contracts live in `services/identity`, `services/housing` and `services/*/contracts`; the gateway does not implement API-key lifecycle management or generate API docs.
- **Monitoring Prometheus + Grafana (Major, 2 pts)** — gateway exposes Prometheus metrics (`/metrics`), Prometheus scrapes `api-gateway:8080` (`infra/compose/prometheus/prometheus.yml:110-113`), alert rules use gateway metrics (`infra/compose/prometheus/alerts.yml`, `CampusHighGateway5xxRate`, `CampusHighGatewayLatency`, `CampusServiceDown`), and the Grafana dashboard queries gateway metrics (`infra/compose/grafana/dashboards/campus-overview.json`). Grafana admin auth/provisioning is in compose, not gateway code.
- **Health check / status page + backups + DR (Minor, 1 pt)** — gateway contributes `/livez`, compose healthcheck on `/livez`, and a Gatus check on `http://api-gateway:8080/livez` (`infra/compose/gatus/config.yaml`). Gateway has no `/readyz`; backups/DR are outside this service (`infra/backup`, `docs/disaster-recovery.md`).
- **Custom "API Gateway" Major claim in existing docs** — `docs/nginxAndApiGateway/ApiGateway/apiGateway0.md` claims 2 points, but the proposal says `Status: proposal / not approved yet` (`docs/proposals/api-gateway-major.md:3-5`). Code implements the listed routing/auth/partner snapshot/rate-limit/circuit-breaker/metrics features, but **not** hot reload, retries, health-aware load balancing/outlier ejection, tracing, or automated tests claimed/planned in those docs. Do not claim those sub-features as implemented.

## 3. Route table

Counts verified in current tree: **5** proxied route entries in `api-gateway/config/routes.yaml`, **8** public JWT-exempt entries in `api-gateway/config/public_routes.yaml`, and **2** local mux endpoints in `api-gateway/cmd/server/main.go:65-68`.

### Gateway-local endpoints (`http.ServeMux`, not wrapped by application middleware)

| Method | Public path | Upstream | Auth required | Rate limit | Notes |
|---|---|---|---|---|---|
| `GET` | `/livez` | gateway itself | No | No (bypasses limiter) | Returns `200 {"status":"ok"}`; registered in `api-gateway/cmd/server/health.go:7-13`; not covered by `/metrics` middleware. |
| `GET` | `/metrics` | gateway itself (`promhttp.Handler`) | No at gateway | No (bypasses limiter) | Prometheus exposition; registered in `api-gateway/cmd/server/main.go:67`; not published by Nginx (Nginx only proxies `/api/` and `/`), scraped internally by Prometheus. |

### Proxied routes (`api-gateway/config/routes.yaml`)

Route prefix matching is exact-prefix or prefix followed by `/` (`api-gateway/internal/proxy/director.go:29`). Routes are sorted descending by prefix length (`api-gateway/internal/proxy/proxy.go:52-54`), so `/api/v1/partner/shifts` wins over `/api/v1/partner`.

| ID | Method(s) | Public path prefix | Upstream service / origin | Upstream path after `strip_prefix` | Auth required | Rate limit | Notes |
|---|---|---|---|---|---|---|---|
| `identity` | Any | `/api/v1/identity` | `http://identity:8080` | Strip `/api/v1` → `/identity/...` (e.g. `/api/v1/identity/auth/login` → `/identity/auth/login`) | JWT (any valid role) except exact public routes; `/api/v1/identity/internal*` returns `404` | Per-user bucket (100 cap, 10/s) except public routes | Public JWT-exempt routes listed below; upstream role checks are not done by gateway. |
| `housing` | Any | `/api/v1/housing` | `http://housing:8080` | Strip `/api/v1` → `/housing/...` | JWT (any valid role) except `GET /api/v1/housing/healthz`; `/api/v1/housing/internal*` returns `404` | Per-user bucket except public route | `GET /api/v1/housing/healthz` is public and bypasses limiter. |
| `health` | Any | `/healthz` | `http://identity:8080` | Strip `""` → `/healthz` | `GET` exact public; other methods JWT | `GET` bypasses limiter; other methods per-user limiter | Proxied to Identity; not the local liveness handler. |
| `partner-shifts` | Any | `/api/v1/partner/shifts` | `http://housing:8080` | Strip `""` → `/api/v1/partner/shifts...` | Partner API key (`X-API-Key`) | Partner per-key limiter (default 60/min) | Recognized as partner path by `isPartnerPath`; JWT skipped; user limiter skipped. |
| `partner` | Any | `/api/v1/partner` | `http://identity:8080` | Strip `""` → `/api/v1/partner/...` | Partner API key (`X-API-Key`) | Partner per-key limiter (default 60/min) | Sorted after `partner-shifts`; covers Identity partner operator endpoints and any other `/api/v1/partner/*` paths. |

### Public JWT-exempt exact routes (`api-gateway/config/public_routes.yaml`)

`isPublicRoute` compares method and path exactly (`api-gateway/internal/middleware/auth.go:18-25`); these routes skip JWT auth **and** the user rate limiter (`ratelimit.go:126-129`), but still go through `PartnerAuth` passthrough and proxy routing.

| ID | Method | Path | Matches route | Notes |
|---|---|---|---|---|
| `logout` | `POST` | `/api/v1/identity/auth/logout` | `identity` | Public |
| `login` | `POST` | `/api/v1/identity/auth/login` | `identity` | Public |
| `refresh` | `POST` | `/api/v1/identity/auth/refresh` | `identity` | Public |
| `register` | `POST` | `/api/v1/identity/auth/register` | `identity` | Public |
| `identity-healthz` | `GET` | `/healthz` | `health` | Public; proxies to Identity `/healthz` |
| `housing-healthz` | `GET` | `/api/v1/housing/healthz` | `housing` | Public; proxies to Housing `/housing/healthz` |
| `verify-email` | `POST` | `/api/v1/identity/auth/verify-email` | `identity` | Public |
| `resend-verification` | `POST` | `/api/v1/identity/auth/resend-verification` | `identity` | Public |

Unknown/unmatched paths: for non-public, non-partner paths JWT runs before route matching, so an unauthenticated unknown path returns `401`; with a valid token it reaches the proxy and returns `404` (`api-gateway/internal/proxy/error.go:30-38`). For partner-prefixed unknown paths, a valid partner key is required first, then the proxy returns `404`. Internal paths `/api/v1/identity/internal*` and `/api/v1/housing/internal*` are blocked with `404` at the edge (`api-gateway/internal/middleware/auth.go:31-38,60-66`).

## 4. Authentication and authorization flow

### Order of identity handling

1. `Metrics` wraps everything (`cmd/server/main.go:64`).
2. `PartnerAuth` runs first (`main.go:63`), but immediately passes non-partner paths through (`middleware/partner.go:72-76`).
3. `JwtAuth` (`main.go:62`, `middleware/auth.go:50-119`) deletes client-supplied `X-User-Id`, `X-User-Role`, `X-Campus-Id`, `X-Session-Id` on every request before checking anything (`auth.go:52-55`).
4. `JwtAuth` checks in this order:
   - internal path → log warning, `404 not_found`;
   - partner path → bypass JWT and call next;
   - exact public route → log info, bypass JWT and call next;
   - otherwise require `Authorization: Bearer <token>` with exactly two fields (`auth.go:79-89`);
   - verify token via `auth.VerifyAccessToken` (`platform/go/auth/jwt.go:65-104`): RS256 only, RSA public key from `JWT_PUBLIC_KEY_PATH`, expiration required, issuer `campus-identity`, audience exactly `campus-api`;
   - on success set headers (`auth.go:101-108`): `X-User-Id` = decimal `claims.UserID`, `X-User-Role` = `claims.Role`, `X-Campus-Id` = decimal `claims.CampusID`, `X-Session-Id` = decimal `claims.SessionID`.
5. The gateway does **not** enforce roles/authorization. It forwards the role header and leaves role checks to upstream services. It also does not remove the client's `Authorization` header.

### JWT rejection responses

| Condition | Status | Problem `code` | Extra headers / detail |
|---|---|---|---|
| Missing/malformed `Authorization` on protected route | `401` | `invalid_token` | `WWW-Authenticate: Bearer realm="campus-api"`; detail "Missing or malformed Authorization header." (`auth.go:40-48,79-89`) |
| Token signature/claims invalid or expired | `401` | `invalid_token` | Same `WWW-Authenticate`; detail "Access token is invalid or expired." (`auth.go:90-99`) |
| `/api/v1/identity/internal*` or `/api/v1/housing/internal*` | `404` | `not_found` | `problem.Respond`; detail "No upstream route matches the requested path" (`auth.go:60-66`) |
| `X-User-Id` missing in rate limiter | `401` | `invalid_token` | `WWW-Authenticate`; detail "Missing authenticated user identity." (`ratelimit.go:131-135`) |
| `X-User-Id` not integer in rate limiter | `401` | `invalid_token` | Same auth headers; detail "Invalid authenticated user identity." (`ratelimit.go:137-140`) |
| User bucket exhausted | `429` | `rate_limit_exceeded` | `Retry-After`; detail "Too many requests. Please try again later." (`ratelimit.go:107-120,142-146`) |

### Partner key flow (`middleware/partner.go:66-134`)

For any path matching `isPartnerPath` (`== /api/v1/partner` or prefix `/api/v1/partner/`, `auth.go:27-29`):

1. Read `X-API-Key`, then `stripClientIdentityHeaders` removes `X-API-Key`, `X-Internal-Api-Token`, `X-Internal-Token`, and every `X-Partner-*` header (`partner.go:78-82`).
2. Missing key → `401 missing_api_key`.
3. Key length > `PARTNER_KEY_MAX_LEN` → `401 invalid_api_key` (before hashing).
4. Snapshot not initialized (`!Keys.Synced()`) → `503 upstream_unavailable`, detail "Partner key validation is starting up."
5. Snapshot age > `PARTNER_KEYSET_MAX_STALENESS` (when non-zero) → `503 upstream_unavailable`, `Retry-After: 5`.
6. `Snapshot.Lookup(sha256Hex(rawKey))` miss → `401 invalid_api_key`.
7. Per-key token bucket keyed by `KeyID` exhausted → `429 rate_limited`, `Retry-After` ceil seconds.
8. Success → injects decimal-string `X-Partner-Company-Id`, `X-Partner-Campus-Id`, `X-Partner-Key-Id`; raw key is not forwarded; `JwtAuth` partner bypass and user limiter skip apply; proxy forwards to Identity/Housing.

Keyset snapshot details (`partnerkeys/`):

- Poller starts in `main.go:42-52` before the HTTP server; first `Refresh` runs immediately then every `PARTNER_KEYSET_REFRESH` (`poller.go:55-69`).
- Request: `GET {IDENTITY_URL}/identity/internal/partner-keys/keyset`, header `X-Internal-Api-Token` from `INTERNAL_API_TOKEN`/`INTERNAL_API_TOKEN_PATH`, optional `If-None-Match` (`client.go:16,64-76`).
- `200` body capped at 1 MiB; fields `generatedAt`, `entries[{keyHash,keyId,companyId,campusId}]`; `entries` cannot be `null`; every `keyHash` must be 64-char lowercase hex SHA-256 (`client.go:88-121`).
- `304` calls `Snapshot.Touch(now)` and increments `not_modified`; `200` replaces snapshot and stores ETag (`poller.go:73-110`).
- An empty key set replaces a non-empty snapshot only after 2 consecutive empty responses (`emptySetConfirmations = 2`, `poller.go:14,115-139`).
- On fetch/parse failure the old snapshot is kept; stale check bounds how long it is trusted. Cold start returns `503` until first successful poll.
- Revocation/new keys propagate within up to `PARTNER_KEYSET_REFRESH` (default 10 s), or up to `PARTNER_KEYSET_MAX_STALENESS` (default 5 m) if Identity is unreachable, then partner auth fails closed.

### User limiter details

- Middleware skips exact public routes and partner paths (`ratelimit.go:126-129`).
- Bucket key is `X-User-Id` (per user), **not** campus ID; capacity 100 and refill 10 tokens/s are hard-coded in `cmd/server/main.go:60`. `NewRateLimiter` fallback defaults also 100/10 (`ratelimit.go:14-20,36-50`).
- Inactive buckets are deleted after 10 min without use; cleanup attempt is throttled to once per minute (`ratelimit.go:18-20,52-64`). In-memory per gateway process.

## 5. Middleware pipeline

Exact composition from `api-gateway/cmd/server/main.go:54-68`:

```text
http.ServeMux
├── GET /livez   -> health handler (no application middleware)
├── GET /metrics -> promhttp.Handler() (no application middleware)
└── /            -> Metrics
                     -> PartnerAuth
                          ├─ non-partner: pass through
                          └─ partner: strip, validate key, per-key limit, inject X-Partner-*
                     -> JwtAuth
                          ├─ internal path: 404
                          ├─ partner path: bypass
                          ├─ exact public route: bypass
                          └─ protected: strip identity headers, verify Bearer JWT, inject X-User-*
                     -> RateLimiter.Middleware
                          ├─ public/partner path: bypass
                          └─ else: require X-User-Id, per-user token bucket
                     -> httputil.ReverseProxy
                          ├─ Director: route match, prefix strip, X-Request-Id, X-Forwarded-*
                          ├─ CircuitBreakerTransport (per upstream scheme://host)
                          ├─ http.Transport (timeouts/pool)
                          └─ ErrorHandler on proxy/transport error -> problem JSON
```

Each layer:

| Order | Component | What it does | Source |
|---|---|---|---|
| 1 | `Metrics` | Normalizes route label, records in-flight gauge, requests counter (`method, route, status`), duration histogram (`method, route`). | `middleware/metrics.go:64-95` |
| 2 | `PartnerAuth` | Only acts on `/api/v1/partner*`; otherwise passes through. For partner paths strips identity/partner/internal-token headers, validates key against snapshot, applies per-key limiter, injects `X-Partner-*`. | `middleware/partner.go:44-134` |
| 3 | `JwtAuth` | Deletes client identity headers (`X-User-Id`, `X-User-Role`, `X-Campus-Id`, `X-Session-Id`), blocks internal paths, bypasses public/partner, verifies Bearer JWT, sets trusted identity headers. Panics at runtime if public route list empty (startup config validation prevents empty). | `middleware/auth.go:50-119` |
| 4 | `RateLimiter.Middleware` | Skips public routes and partner paths; requires integer `X-User-Id`; enforces per-user token bucket. | `middleware/ratelimit.go:122-151` |
| 5 | Reverse proxy | `Director` rewrites URL; `Transport` invokes `CircuitBreakerTransport.RoundTrip` then upstream `http.Transport`; `ErrorHandler` converts errors to problem JSON. | `proxy/proxy.go:32-63`, `proxy/director.go:22-58`, `proxy/error.go:12-45` |

## 6. Error handling and resilience

### Error response format

All gateway-generated errors use `api-gateway/internal/problem/problem.go:16-64`:

```json
{
  "type": "about:blank",
  "title": "Unauthorized",
  "status": 401,
  "code": "invalid_token",
  "detail": "Missing or malformed Authorization header.",
  "instance": "/api/v1/...",
  "requestId": "<uuid>"
}
```

- `Content-Type: application/problem+json`; `X-Request-Id` response header set to the same ID.
- Incoming `X-Request-Id` is echoed only if it parses as a UUID; otherwise `uuid.NewString()` is generated (`problem.go:28-35,56-64`).
- `type` defaults to `about:blank`, `title` defaults to HTTP status text, `instance` defaults to `r.URL.Path` (`problem.go:47-55`).
- Error types/codes set by code:
  - JWT/identity failures: type `https://api.campus.ma/errors/unauthorized`, code `invalid_token` (`middleware/auth.go:40-48`).
  - User limiter: type `https://api.user.ma/errors/rate-limit-exceeded`, code `rate_limit_exceeded` (`middleware/ratelimit.go:114-119`).
  - Proxy unmatched route: type `https://datatracker.ietf.org/doc/html/rfc9110#section-15.5.5`, code `not_found` (`proxy/error.go:30-37`).
  - Other gateway problem errors use default `about:blank` unless explicitly set.

### Status mapping

| Source | Condition | HTTP status | `code` |
|---|---|---:|---|
| `PartnerAuth` | Missing `X-API-Key` | 401 | `missing_api_key` |
| `PartnerAuth` | Key longer than max / unknown hash | 401 | `invalid_api_key` |
| `PartnerAuth` | Snapshot never synced / stale | 503 | `upstream_unavailable` |
| `PartnerAuth` | Per-key limit exceeded | 429 | `rate_limited` |
| `JwtAuth` | Missing/malformed bearer or invalid/expired token | 401 | `invalid_token` |
| `JwtAuth` | Internal path (`/api/v1/{identity,housing}/internal*`) | 404 | `not_found` |
| `JwtAuth` | Not public and token valid bypass; if unknown path reaches proxy | 404 | `not_found` (via proxy) |
| User limiter | Missing/invalid `X-User-Id` | 401 | `invalid_token` |
| User limiter | Per-user bucket exhausted | 429 | `rate_limit_exceeded` |
| Proxy error handler | `CircuitOpenError` | 503 | `circuit_breaker_open` |
| Proxy error handler | No matching upstream (`r.URL.Host == ""`) | 404 | `not_found` |
| Proxy error handler | Any other upstream/transport error | 502 | `bad_gateway` |
| Upstream | Any upstream response not overridden | upstream status | upstream body passed through |

### Timeouts and retries

- HTTP server (`cmd/server/main.go:70-78`): `ReadHeaderTimeout` 5 s, `ReadTimeout` 30 s, `WriteTimeout` 30 s, `IdleTimeout` 60 s, `MaxHeaderBytes` 16 KiB.
- Upstream client (`proxy/transport.go:9-18`): dial/connect 3 s, TCP keep-alive 30 s, response-header timeout 5 s, idle connection 90 s, expect-continue 1 s, max idle conns 100 (10/host).
- No retry loop exists in gateway code (`proxy/proxy.go`, `proxy/circuit_breaker_Transport.go`); each request attempts upstream once.
- `CircuitBreakerTransport.RoundTrip` treats a context canceled/deadline exceeded as neutral, other transport errors as failures; return error to ReverseProxy ErrorHandler, which maps to `502` unless it is a `CircuitOpenError` (`circuit_breaker_Transport.go:112-187`, `proxy/error.go:12-45`).
- Per-upstream breaker: `failureThreshold = 5`, `openStateTimeout = 30s` hard-coded (`circuit_breaker.go:17-20`). Upstream `500`/`503` and non-context transport errors count as failures; `200-399` success; other statuses neutral (`circuit_breaker_Transport.go:68-71,144-184`). Open state rejects immediately with `503 circuit_breaker_open`, `Retry-After` ceil seconds (minimum 1) (`error.go:14-28`, `circuit_breaker.go:187-204`). After 30 s the next request becomes the single HalfOpen probe; probe success closes, probe failure reopens (`circuit_breaker.go:56-147`). Breaker keys are `scheme://host` (`circuit_breaker_Transport.go:37-39`), so all routes to `http://identity:8080` share one breaker.

## 7. Configuration

Code reads variables via `api-gateway/internal/config/config.go:42-115` (and `platform/go/config/config.go:70-83` for `INTERNAL_API_TOKEN`/`INTERNAL_API_TOKEN_PATH`). `config.Load` also calls `godotenv.Load("../../.env")` and ignores its error (`config.go:37-40`); existing process env wins for normal env reads except as noted below. `.env`, `.env.*` variants are Git-ignored; `.env.example` and `.env.docker.example` are tracked (`/.gitignore:10-13`).

| Variable | Purpose | Code default | Required | In `.env.example` | Notes |
|---|---|---:|---|---|---|
| `PORT` | Listen address; prefix `:` added if absent | `:8080` | No | Yes | `config.go:44,49-51` |
| `IDENTITY_URL` | Base URL for Identity keyset poller (`GET {url}/identity/internal/partner-keys/keyset`) | none (empty → startup error) | Yes | Yes | `config.go:45,52-54`; required non-empty |
| `JWT_PUBLIC_KEY_PATH` | Path to Identity RSA public key PEM; gateway never loads private key | none (empty → startup error) | Yes | Yes | `config.go:46,55-57`; file read at `main.go:29` |
| `INTERNAL_API_TOKEN` | Shared token sent as `X-Internal-Api-Token` on keyset poll; trimmed | none | Yes (one of value/path must yield ≥32 bytes) | Yes (`=` value empty) | `config.go:72-82`; `platform/go/config/config.go:70-73` checks value **first**, then path |
| `INTERNAL_API_TOKEN_PATH` | File path fallback for the shared token | none | Yes if value empty | Yes | `platform/go/config/config.go:74-82`; compose mounts `/run/secrets/internal_api_token` and sets this env (`compose:9-10`) |
| `ROUTES_CONFIG_PATH` | YAML proxy route table | `/config/routes.yaml` | No | Yes (`config/routes.yaml`) | `config.go:59-63`; read once at startup |
| `PUBLIC_ROUTES_CONFIG_PATH` | YAML JWT-exempt route allowlist | `/config/public_routes.yaml` | No | **No** (absent from both tracked examples) | `config.go:65-70`; read once at startup |
| `PARTNER_RATE_LIMIT_PER_MIN` | Partner per-key requests/minute; also used as burst in `main.go:56` | `60` | No | Yes | `config.go:84`; invalid integer silently falls back (`platform/go/config/config.go:46-56`); `<= 0` makes `Limiter.Allow` allow all (`ratelimit/partner_ratelimit.go:59-61`) |
| `PARTNER_KEY_MAX_LEN` | Reject partner keys longer than this before hashing | `128` | No | Yes | `config.go:85-88`; must be `> 0` at startup |
| `PARTNER_KEYSET_REFRESH` | Keyset poll interval | `10s` | No | Yes | `config.go:90-96`; must be `> 0` |
| `PARTNER_KEYSET_TIMEOUT` | HTTP client timeout per keyset fetch | `2s` | No | Yes | `config.go:98-101`; `NewClient` also falls back to 2 s if `<= 0` (`partnerkeys/client.go:51-59`) |
| `PARTNER_KEYSET_MAX_STALENESS` | Fail partner auth closed if snapshot unconfirmed this long | `5m` | No | Yes | `config.go:103-112`; must be `>= PARTNER_KEYSET_REFRESH` |

Variables present in ignored local env files or Makefile checks but **not read by gateway Go code**: `HOUSING_URL` (`api-gateway/.env`, `.env.docker`, `Makefile:140`), `TRANSPORT_URL` (`api-gateway/.env.docker`). Route upstreams are exclusively `api-gateway/config/routes.yaml`.

## 8. Running and testing

Prerequisites from compose/Dockerfile/Makefile: Docker Compose, `make`, and `openssl` (for `make secrets`); Go `1.26.12` is the module/Docker build version (`api-gateway/go.mod:3`, `api-gateway/Dockerfile:1`).

```bash
# From repository root. Creates missing .env/.env.docker from tracked examples.
make env

# Generate JWT keys, internal tokens and self-signed nginx cert (idempotent).
make secrets

# Build images (uses docker compose -f infra/compose/docker-compose.yml --profile all build).
make build

# Start full stack via compose profile all (runs env-check, secrets, secrets-check first).
make up

# Or start the gateway profile only (identity, housing, postgres, migrations, nginx, api-gateway).
make up svc=gateway
```

Verified against `Makefile:127-151,198-203`: `up` runs `env-check`, `secrets`, `secrets-check` then `docker compose -f infra/compose/docker-compose.yml --profile $(profile) up -d`. Current `make env-check` requires `HOUSING_URL` in `api-gateway/.env` (`Makefile:140`) even though the tracked `api-gateway/.env.example` no longer contains it; a fresh `make env` can therefore fail `env-check` until that value is present. Also see Discrepancies for `.env.docker.example` path defaults.

Ports / reachability (from `infra/compose/docker-compose.yml` and `infra/compose/nginx/nginx.conf`):

- Nginx: host `80` and `443` (`compose:252-269`), TLS on 443, HTTP→HTTPS `308` (`nginx.conf:34-52`); `/api/*` proxied to `api-gateway:8080` (`nginx.conf:56-91`).
- `api-gateway`: listens `:8080` inside `app_net`, no host port published (`compose:2-28`); `Dockerfile:23` exposes 8080.
- Identity/Housing: `:8080` internal (`compose:30-37,105-136`); Identity gRPC `:9090` not used by gateway.
- Monitoring: Prometheus `127.0.0.1:9090`, Grafana `127.0.0.1:3001`, Gatus `127.0.0.1:3002` (`compose:298-363`).

Health and metrics checks (verified from paths/config):

```bash
# Container statuses and compose healthcheck result
docker compose -f infra/compose/docker-compose.yml --profile all ps

# Gateway local liveness (inside container; /livez is not exposed by nginx)
docker compose -f infra/compose/docker-compose.yml --profile all \
  exec api-gateway wget -qO- http://127.0.0.1:8080/livez

# Gateway Prometheus metrics (inside container)
docker compose -f infra/compose/docker-compose.yml --profile all \
  exec api-gateway wget -qO- http://127.0.0.1:8080/metrics | head

# Through nginx, public Housing health route (gateway public GET route -> housing /housing/healthz)
curl -k -i https://localhost/api/v1/housing/healthz
```

`GET /healthz` on the gateway is proxied to Identity `/healthz` and requires Identity to be running; it is not local `/livez` (`routes.yaml:12-15`, `public_routes.yaml:18-20`, `health.go:7-13`).

Tests:

```bash
# Makefile gateway target (verified: runs go test in api-gateway)
make test target=gateway

# Equivalent direct command
cd api-gateway && go test ./...
```

At current HEAD the gateway has **no test files**: every package reports `[no test files]` and `go test ./...` exits 0. `api-gateway` contains no `*_test.go` files. The `Makefile:246-248` target therefore only verifies package compilation today.

## 9. Security notes

- **TLS/transport**: TLS is terminated at Nginx (`ssl_protocols TLSv1.2 TLSv1.3`, `nginx.conf:44-52`); gateway itself serves plain HTTP on `:8080` inside `app_net` and the keyset client calls Identity over internal HTTP (`IDENTITY_URL`), both allowed internal container traffic. Nginx enforces `client_max_body_size 15M` and an outer per-IP partner rate limit `20r/s` burst 40 (`nginx.conf:9,14-17,56-57`). Gateway does not implement TLS or HSTS.
- **Secrets**: gateway loads only the JWT **public** key (`cmd/server/main.go:29-32`, `config.go:46`) and `INTERNAL_API_TOKEN` (via env or file path, min 32 bytes after trim, `config.go:72-82`; `platform/go/config/config.go:70-83`). Compose mounts `jwt_public_key` and `internal_api_token` secrets and injects `*_PATH` (`compose:8-13`); private key is only mounted into Identity. Secrets are not logged by gateway code; keyset errors log only error text/status.
- **Headers injected to upstreams**:
  - JWT path: `X-User-Id`, `X-User-Role`, `X-Campus-Id`, `X-Session-Id` decimal/string values (`auth.go:101-108`); origin `Authorization` is left intact.
  - Partner path: `X-Partner-Company-Id`, `X-Partner-Campus-Id`, `X-Partner-Key-Id` (`partner.go:127-129`); `X-API-Key` is removed before forwarding (`partner.go:80-82`).
  - Forwarding: `X-Request-Id` valid UUID on outbound request (`director.go:10-16`); `X-Forwarded-Proto` and `X-Forwarded-Host` set only if absent (`director.go:48-57`); `X-Forwarded-For` intentionally left to Nginx/`httputil.ReverseProxy` (`director.go:18-21`).
- **Headers stripped**: on all requests, `JwtAuth` deletes `X-User-Id`, `X-User-Role`, `X-Campus-Id`, `X-Session-Id` (`auth.go:52-55`). On partner paths only, `PartnerAuth` deletes `X-API-Key`, `X-Internal-Api-Token`, `X-Internal-Token` and every `X-Partner-*` (`partner.go:44-53,80-82`). Caveat: non-partner requests do not pass through `stripClientIdentityHeaders`, so client-supplied `X-Partner-*`/internal-token headers are not removed on ordinary JWT routes (they are removed only for partner paths and identity headers are removed everywhere).
- **Input validation at gateway**: strict route/public-route YAML validation (`config/routes.go:100-186`), Bearer format validation, JWT RS256/exp/iss/aud validation, `X-API-Key` max length, keyset JSON entry shape/hash validation (1 MiB cap), UUID validation for `X-Request-Id`, `MaxHeaderBytes` 16 KiB. No request body/query validation or JSON schema enforcement at the gateway; that belongs to upstream services.
- **Trust boundary**: partner services trust injected headers and only safe if Identity/Housing are not publicly reachable. Compose publishes no ports for gateway/identity/housing; only Nginx 80/443 is public, with Postgres port published per `${POSTGRES_PORT}` and monitoring bound to loopback (`compose:212-226,298-363`). Gateway does not inject `X-Internal-Api-Token` to upstreams; upstream partner handlers rely on network isolation and header trust (see security review note in `edits.md`, which is untracked/stale in places).
- **CORS**: no CORS middleware or `Access-Control-*` headers exist in gateway or Nginx config (frontend is same-origin behind Nginx). Not implemented.
- **Rate limiting**: in-memory per gateway process; not shared across replicas. User limiter keyed per `X-User-Id`; partner limiter keyed per resolved key ID. `PARTNER_RATE_LIMIT_PER_MIN <= 0` disables partner limiting because `Limiter.Allow` returns allowed (`ratelimit/partner_ratelimit.go:58-61`). Public routes and partner paths bypass the user limiter by design (`ratelimit.go:124-129`).

## 10. Observability

- **Metrics endpoint**: `GET /metrics` served by `promhttp.Handler()` on the mux, outside auth/rate-limit/metrics middleware (`cmd/server/main.go:67`). Prometheus config scrapes `api-gateway:8080` every 15 s (`infra/compose/prometheus/prometheus.yml:4-5,110-113`).
- **Metric families**:
  - `campus_gateway_http_requests_total{method,route,status}` — counter (`middleware/metrics.go:14-22`).
  - `campus_gateway_http_request_duration_seconds{method,route}` — histogram (`metrics.go:24-32`).
  - `campus_gateway_http_requests_in_flight` — gauge (`metrics.go:34-41`).
  - `campus_gateway_partner_auth_total{result}` — results `missing`, `invalid`, `unsynced`, `stale`, `limited`, `ok` (`metrics.go:43-51`; `partner.go:84-131`).
  - `campus_gateway_partner_limiter_rejections_total{scope}` — only `scope="key"` used (`metrics.go:53-61`; `partner.go:121`).
  - `campus_gateway_partner_keyset_entries` gauge (`partnerkeys/metrics.go:12-19`).
  - `campus_gateway_partner_keyset_age_seconds` gauge (`partnerkeys/metrics.go:21-28`).
  - `campus_gateway_partner_keyset_refresh_total{result}` — `ok`, `not_modified`, `error`, `rejected_empty` (`partnerkeys/metrics.go:30-38`; `poller.go:73-92`).
- **Metric route labels**: `normalizeRoute` buckets paths into `/api/v1/identity`, `/api/v1/housing`, `/api/v1/partner`, `/api/v1/transport`, `/healthz`, or `other` (`metrics.go:122-139`). `/api/v1/transport` has no route in `routes.yaml` (stale label); local `/livez` and `/metrics` bypass `Metrics` middleware and are not counted.
- **Prometheus alerts** (`infra/compose/prometheus/alerts.yml`): `CampusServiceDown` (`up == 0`, 2m), `CampusPostgresDown` (`pg_up == 0`), `CampusHighGateway5xxRate` (>5% gateway 5xx over 5m for 2m), `CampusHighGatewayLatency` (gateway p95 >1 s for 2m).
- **Grafana**: provisioned datasource/dashboard (`infra/compose/grafana/provisioning`, `infra/compose/grafana/dashboards/campus-overview.json`) contains panels using `up{job="api-gateway"}`, gateway request rate, 5xx ratio, p50/p95/p99 duration, in-flight, status breakdown.
- **Gatus status page**: `infra/compose/gatus/config.yaml` checks `http://api-gateway:8080/livez` every 60 s expecting HTTP 200, body `.status == ok`, response <1500 ms; runs on `127.0.0.1:3002` (container 8080). Identity/Housing `/readyz` and frontend `/` are also checked; gateway has no `/readyz`.
- **Logging**: auth middleware logs JSON to stdout for public bypass/auth success/unauthorized/internal block with method/path/remote_addr/user/role/campus/session/error (`middleware/auth.go:16,61-117`). Keyset poller logs JSON (`cmd/server/main.go:50`; `partnerkeys/poller.go`). Circuit breaker uses unconfigured `slog` default (`circuit_breaker_Transport.go`, `circuit_breaker.go`), and `main.go` uses standard `log`. No structured access log per request and no OpenTelemetry tracing code exists.

## 11. Known limitations and TODOs

- **No automated tests at HEAD**: `api-gateway` has zero `*_test.go` files; earlier tests were removed in PRs `427c4ed` and `9b5784e`. `make test target=gateway` only compiles packages. Restore unit/integration tests before evaluation if tests are claimed.
- **No hot route reload**: route and public-route YAML files are loaded once at startup (`config.go:59-70`, `main.go:34-37`); no filesystem watcher or control API exists. `/metrics` route label `/api/v1/transport` is stale.
- **Health endpoint mismatch**: local liveness only `GET /livez`; `/healthz` is proxied to Identity and depends on Identity being up. `health.go` comment and docs claim `/healthz` is a local alias. No `/readyz`. Dockerfile healthcheck still probes `/healthz` (`Dockerfile:24-25`), while compose overrides it with `/livez`.
- **Fresh-checkout env/startup risks**: `make env-check` requires `HOUSING_URL` in `api-gateway/.env` (`Makefile:140`) but `api-gateway/.env.example` does not define it; `.env.docker.example` omits `ROUTES_CONFIG_PATH` and `PUBLIC_ROUTES_CONFIG_PATH`, while code defaults `/config/routes.yaml` and `/config/public_routes.yaml` (`config.go:59,65`) and the Dockerfile copies config to `/app/config` with `WORKDIR /app` (`Dockerfile:19-21`) — a fresh clone using the tracked docker example can fail to find routes unless paths are overridden. Local ignored `.env.docker` currently supplies `config/...` paths.
- **Config paths / dotenv**: `config.Load` loads literal `../../.env` and ignores the error (`config.go:37-40`); `.env.example` uses relative paths (`../../infra/...`) that depend on working directory. `PARTNER_RATE_LIMIT_PER_MIN <= 0` silently disables partner limiting; invalid integers silently fall back to defaults (`platform/go/config/config.go:46-56`).
- **In-memory state only**: both rate limiters and the partner keyset snapshot are per-process; multiple gateway replicas do not share limits or snapshots. Circuit breaker state is also per process.
- **No CORS, no retries, no load balancing, no tracing/OTel, no access logs, no gateway authorization by role, no request-body validation**.
- **Header-stripping gap on non-partner routes**: `X-Partner-*`, `X-Internal-Api-Token`, `X-Internal-Token` are stripped only on partner paths (`partner.go:72-82`); ordinary JWT routes only strip `X-User-*`/`X-Campus-Id`/`X-Session-Id` (`auth.go:52-55`). Services must still be unreachable directly; gateway does not re-inject an internal token to services.
- **Partner key propagation**: revocation and newly issued keys take effect only on the next poll (`PARTNER_KEYSET_REFRESH`, default 10 s); cold start / stale snapshot returns `503` until poll succeeds. Empty keyset replacement needs two consecutive empty polls.
- **Unmatched-path auth semantics**: non-public unknown paths are authenticated before route matching, so unauthenticated requests to a nonexistent path return `401` rather than `404`; partner unknown paths require a valid key first.
- **Public route config limits**: validator allows only `GET`/`POST` public methods and treats duplicate path across methods as duplicate `Path` (`config/routes.go:52-58`), so two public methods on the same path cannot both be configured.
- **Error handler caveat**: all proxy/transport errors except `CircuitOpenError` and unmatched route map to `502 bad_gateway`, including some context/deadline errors where the client may have disconnected; `no circuit breaker found` is treated like a normal error (`proxy/error.go:12-45`, `circuit_breaker_Transport.go:76-87`).

## 12. Discrepancies

1. **`/healthz` claimed as local alias** — `api-gateway/cmd/server/health.go:5-6` says `// ... /healthz remains an alias for /livez.` but lines `7-13` register only `mux.Handle("GET /livez", livez)`. `api-gateway/config/routes.yaml:12-15` routes `/healthz` to `http://identity:8080`, and `api-gateway/config/public_routes.yaml:18-20` lists it as public. `docs/Healthcheck-Backup-Status-pages.md:27-32` says "The gateway has local `/livez` and `/healthz` endpoints ... local health handlers are registered on the HTTP mux ahead of the proxy catch-all"; false for `/healthz`. Compose uses `/livez` (`compose:20-25`) while Dockerfile uses `/healthz` (`Dockerfile:24-25`).
2. **Internal token precedence comment** — `api-gateway/.env.example:19-20` says "Must be >= 32 bytes; the file form wins over the value." Code `platform/go/config/config.go:70-82` (`GetenvSecret`) returns `os.Getenv(key)` value first and only reads `key+"_PATH"` when the value is empty — the value form wins over the file form.
3. **Route config defaults / missing env var in examples** — `api-gateway/.env.example:24` says "Optional. Route table (default: config/routes.yaml)." `api-gateway/internal/config/config.go:59` default is `/config/routes.yaml`, and `PUBLIC_ROUTES_CONFIG_PATH` default `/config/public_routes.yaml` (`config.go:65-66`) is absent from both `api-gateway/.env.example` and `api-gateway/.env.docker.example`. `api-gateway/.env.docker.example:1-3` says "Config is identical to .env.example except that paths ... are injected by docker-compose.yml", but the tracked docker example also omits `ROUTES_CONFIG_PATH` and `PUBLIC_ROUTES_CONFIG_PATH`, while `Dockerfile:19-21` copies config to `/app/config`, not `/config`. The ignored local `api-gateway/.env.docker` does contain `ROUTES_CONFIG_PATH=config/routes.yaml` and `PUBLIC_ROUTES_CONFIG_PATH=config/public_routes.yaml`.
4. **Makefile env check requires a removed variable** — `Makefile:140` requires `HOUSING_URL` in `api-gateway/.env`; the tracked `api-gateway/.env.example` no longer contains `HOUSING_URL` (removed in commit `dd4c032`), and `api-gateway` Go code does not read `HOUSING_URL` (route upstreams come from `config/routes.yaml`). Local ignored `.env`/`.env.docker` still contain it (and `TRANSPORT_URL` in `.env.docker`).
5. **Three routes documented, five exist** — `docs/nginxAndApiGateway/ApiGateway/dynamicrouting.md:25-33` says "Currently, the configuration contains three routes" and lists Identity/Housing/Health; `docs/nginxAndApiGateway/ApiGateway/apiGateway.md:151-157` has the same three-row table. `api-gateway/config/routes.yaml:1-25` has five routes (adds `partner-shifts` to Housing and `partner` to Identity).
6. **Hot reload claimed, not implemented** — `docs/nginxAndApiGateway/ApiGateway/apiGateway0.md:68` says "Route configuration reload capabilities without requiring a complete application restart" (also line 245). Code loads routes once at startup (`cmd/server/main.go:34`, `config.go:59-70`); there is no watcher/reload mechanism in `api-gateway`.
7. **Per-campus limiter documented, code keys per user** — `docs/nginxAndApiGateway/ApiGateway/ratelimit.md:9` says "separate bucket for each campus"; lines `99-109,350-352` say the key is `X-Campus-Id`; `docs/nginxAndApiGateway/ApiGateway/apiGateway.md:123,200` says authenticated campus ID/separate bucket per campus; `docs/adr/0001-partner-api-split.md:251-260` says "ordinary authenticated traffic is limited per campus" and calls it "campus limiter". Code `api-gateway/internal/middleware/ratelimit.go:131-142` reads `X-User-Id` and keys buckets by `userID`; `auth.go:101-108` sets `X-User-Id` from `claims.UserID`. (Commit `5ec53c4` explicitly changed this.)
8. **Middleware composition/order docs omit PartnerAuth and old signature** — `docs/nginxAndApiGateway/ApiGateway/apiGateway.md:105-123` shows `Metrics(JwtAuth(publicKey, rateLimitedProxy))` and order `Metrics -> JWT -> Rate Limit -> Reverse Proxy`. Code `cmd/server/main.go:61-64` is `Metrics(PartnerAuth(JwtAuth(RateLimiter.Middleware(gatewayProxy, cfg.Proutes))))`; `ratelimit.md:21` shows `rateLimiter.Middleware(gatewayProxy)` without the public routes argument.
9. **Per-request partner introspection documented, code uses snapshot poller** — `docs/nginxAndApiGateway/ApiGateway/apiGateway0.md:104-105` says "Partner key introspection through the Identity service. Internal API token authentication for the introspection request."; `docs/partner-public-api-testing.md:769,781` says `503` from Identity introspection unreachable/timed out and "SHA-256(key) -> Identity introspect (2s timeout...)"; `docs/adr/0001-partner-api-split.md:107-108` shows cache + `POST /identity/internal/partner-keys/introspect` (though its top update line 7 and plan line 7-10 say snapshot poller removed introspection); `docs/partner-api-implementation-walkthrough.md:320-321` and `docs/structure.md:121-122` reference `internal/partnerintrospect/client.go` and `internal/partnercache/partner_cache.go`, neither of which exists. Code uses `internal/partnerkeys/client.go` (`GET /identity/internal/partner-keys/keyset`, `client.go:16,64-111`) and `poller.go:55-92`, with lookup in `Snapshot` (`keyset.go:53-60`) from `PartnerAuth` (`partner.go:112`). `partner-public-api-testing.md:764` correctly mentions 10s snapshot refresh, but lines 769/781 remain stale.
10. **Automated tests claimed, none exist** — `docs/nginxAndApiGateway/ApiGateway/apiGateway0.md:213-235` says "The gateway includes automated tests..." and shows `go test -race -count=1 ./...`; `docs/partner-api-gateway-plan.md:44` lists `api-gateway/cmd/server/main_test.go`, `internal/config/routes_test.go`, `internal/middleware/ratelimit_test.go`, `internal/proxy/director_test.go` as covering routing/auth/limits. Current tree has no `api-gateway/**/*_test.go`; `make test target=gateway` outputs `[no test files]` for every package. Commit `427c4ed` removed old tests and `9b5784e` removed the last remaining gateway test files.
11. **Localhost gateway/identity ports and Make target documented, not present** — `docs/partner-public-api-testing.md:23` uses `make up-identity` (no such Make target; Makefile has `up`/`build`/`down` etc. at `Makefile:198-220`), and lines `44-45` say gateway is `http://localhost:8080` and Identity direct is `http://localhost:4040`. Compose `api-gateway` has no `ports:` (`compose:2-28`) and Identity only `expose: 8080, 9090` (`compose:35-37`); only Nginx publishes `80:80`/`443:443` (`compose:252-269`). Gateway/Identity are reachable through network/nginx, not those host ports.
12. **`X-Request-Id: unknown` test report stale** — `docs/public-api-gateway-ratelimit-test-report.md` (untracked per `git status`) lines `135-145` says gateway-generated 401/429 responses have `X-Request-Id: unknown` and no UUID is generated when absent. Code `api-gateway/internal/problem/problem.go:28-35` validates incoming UUID or calls `uuid.NewString()`, and `Write` sets `X-Request-Id` (`problem.go:56-62`). The report also calls the 10s mechanism a "key-cache TTL"; current code has a 10s default keyset poll snapshot (`config.go:16`, `poller.go:55-69`).
13. **ADR/path references stale in later sections** — `docs/adr/0001-partner-api-split.md:248-250` says "The Gateway derives the Identity base URL from the configured `/api/v1/identity` route. `IDENTITY_URL` and `HOUSING_URL` are no longer the routing source of truth." Code now reads `IDENTITY_URL` directly for keyset polling (`config.go:45`, `main.go:47`) and never derives it from the route table; `HOUSING_URL` is not read at all. Header update line `7` is consistent with snapshot polling, but lower diagram/rules at `107-135` still describe introspection cache.
14. **Nginx doc health check example points at a route that is not public/registered** — `docs/nginxAndApiGateway/nginx/nginx.md:718-722` suggests `curl -k -i https://localhost/api/v1/identity/healthz`. Gateway rewrites `/api/v1/identity/healthz` → Identity `/identity/healthz` (`routes.yaml:2-5`); public routes contain `GET /healthz` and `GET /api/v1/housing/healthz`, not `/api/v1/identity/healthz` (`public_routes.yaml`). Without a JWT the gateway returns `401`; Identity registers `/livez`, `/healthz`, `/readyz` (`services/identity/api/cmd/server/health.go:11-14`), not `/identity/healthz`.
15. **Circuit breaker thresholds documented as configurable, code uses constants** — `docs/nginxAndApiGateway/ApiGateway/apiGateway0.md:146` lists "Configurable failure thresholds"; in code `failureThreshold = 5` and `openStateTimeout = 30 * time.Second` are package constants (`api-gateway/internal/proxy/circuit_breaker.go:17-20`), with no env/config override.
16. **Nginx doc/structure mention `transport` service routes/metrics** — `infra/compose/docker-compose.yml` has no `transport` service and `api-gateway/config/routes.yaml` has no `/transport` route; `api-gateway/internal/middleware/metrics.go:127` still includes `/api/v1/transport` as a normalized label, and `docs/structure.md` describes a transport service/route. No gateway route exists for transport today.
17. **`edits.md` (untracked audit) health path** — `edits.md:70-75` says `api-gateway/config/public_routes.yaml:18-20` has `path: healthz` without a leading slash; current `api-gateway/config/public_routes.yaml:18-20` has `path: /healthz` (fixed in `9b5784e`). Other items in `edits.md` may also be stale relative to current commit; treat as untracked.

## 13. Contributions

From `git log --format='%an' -- api-gateway | sort | uniq -c` at current HEAD (38 commits touch `api-gateway/`):

| Git author | Commits touching `api-gateway` | Areas visible in `git show --name-only` |
|---|---:|---|
| `abafahmi` | 13 | Initial gateway/auth/proxy work (`a1f7259`, `a59e1db`), rate limiting, metrics, public routes, circuit breaker/fault isolation, partner auth/config fixes, public route fix; latest commit `9b5784e` removed remaining gateway tests |
| `Salah Eddine Laissami` | 11 | Dockerfile/.dockerignore/env templates, health endpoints, public-route work, partner API gateway config/client/cache refactor (`dc2ef15`, `8bc09c5`, `427c4ed`), env/director fixes (`dd4c032`) |
| `zeos` | 10 | Early gateway entrypoint/auth, contract wiring, Go module/dependency updates, review fixes, health/email verification touches, cache cleanup (`8965cb6`) |
| `_hippo` | 3 | Monorepo scaffold, gateway module scaffold, initial `.env.example` |
| `a-bousfiha` | 1 | `api-gateway/go.mod` change in contract PR (`7cd5195`); no other gateway-area commit visible |

These counts are commit-author counts, not line ownership; several commits are large squash merges containing multiple contributors' work (for example `427c4ed` and `8bc09c5` by Salah Eddine Laissami and `9b5784e` by abafahmi). Exact per-feature ownership beyond what commit metadata shows is not verifiable from git alone: `TODO: confirm with abafahmi`, `TODO: confirm with Salah Eddine Laissami`, `TODO: confirm with zeos` for feature-level attribution (especially circuit breaker, partner snapshot poller, public routes, and tests removal). `.github/CODEOWNERS:24-25` assigns `/api-gateway/` to `@codewithhippo17` and `@slaissam`; whether `zeos`, `_hippo`, and those GitHub handles map one-to-one cannot be confirmed from the repo (`TODO: confirm with members`).
