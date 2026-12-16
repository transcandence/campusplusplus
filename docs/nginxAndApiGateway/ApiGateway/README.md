# Campus++ API Gateway

The API Gateway is the single entry point for every API call in Campus++. nginx terminates TLS and hands every `/api/...` request to the gateway. The gateway decides **who** is calling, **whether** they may call, **where** the call goes, and **what to do** when the destination is unhealthy.

It is written in Go with the standard library (`net/http`, `httputil.ReverseProxy`), plus `golang-jwt`, `prometheus/client_golang`, `google/uuid` and `yaml`.

## Documents in this folder

| # | File | Topic |
|---|---|---|
| 1 | [01-request-lifecycle.md](01-request-lifecycle.md) | The full path of a request and its response, layer by layer |
| 2 | [02-routing.md](02-routing.md) | `routes.yaml`, longest-prefix matching, path rewriting, forwarded headers |
| 3 | [03-authentication.md](03-authentication.md) | JWT verification, public routes, identity headers, blocked internal paths |
| 4 | [04-partner-api.md](04-partner-api.md) | Partner API keys, the keyset poller and the in-memory snapshot |
| 5 | [05-rate-limiting.md](05-rate-limiting.md) | Per-user and per-partner-key token buckets |
| 6 | [06-reverse-proxy.md](06-reverse-proxy.md) | `httputil.ReverseProxy`, hop-by-hop headers, upstream transport and timeouts |
| 7 | [07-circuit-breaker.md](07-circuit-breaker.md) | Per-upstream circuit breaker: states, permits, what counts as failure |
| 8 | [08-error-handling.md](08-error-handling.md) | RFC 7807 `problem+json` and every error the gateway can return |
| 9 | [09-observability.md](09-observability.md) | Prometheus metrics, structured logs, health endpoint |
| 10 | [10-configuration-and-deployment.md](10-configuration-and-deployment.md) | Environment variables, YAML files, Docker image, startup and shutdown |
| 11 | [11-known-issues.md](11-known-issues.md) | Gaps and inconsistencies found while writing these docs |

## Where the gateway sits

```mermaid
flowchart LR
    C(["Browser / Partner"]) -->|"HTTPS :443"| N["nginx<br/>TLS · /api/ → gateway"]
    N -->|"HTTP :8080"| GW["API Gateway"]

    GW -->|"/api/v1/identity/*<br/>/api/v1/partner/*<br/>/healthz"| ID["identity :8080"]
    GW -->|"/api/v1/housing/*<br/>/api/v1/partner/shifts/*"| HS["housing :8080"]
    GW -.->|"keyset poll every 10s"| ID

    P["Prometheus"] -->|"GET /metrics"| GW
    G["Gatus"] -->|"GET /livez"| GW
```

## What it does, in one picture

```mermaid
flowchart LR
    IN(["request"]) --> M["Metrics"]
    M --> PA["PartnerAuth<br/>API key"]
    PA --> JA["JwtAuth<br/>Bearer token"]
    JA --> RL["RateLimiter<br/>per user"]
    RL --> D["Director<br/>route + rewrite"]
    D --> CB["Circuit breaker<br/>per upstream"]
    CB --> T["Transport<br/>timeouts · keepalive"]
    T --> UP(["identity / housing"])
```

| Responsibility | Where |
|---|---|
| Routing to the right service | `internal/config/routes.go`, `internal/proxy/director.go`, `config/routes.yaml` |
| User authentication (JWT RS256) | `internal/middleware/auth.go`, `platform/go/auth` |
| Partner authentication (API key) | `internal/middleware/partner.go`, `internal/partnerkeys/*` |
| Rate limiting | `internal/middleware/ratelimit.go`, `internal/ratelimit/partner_ratelimit.go` |
| Fault isolation | `internal/proxy/circuit_breaker*.go`, `internal/proxy/transport.go` |
| Consistent errors | `internal/problem/problem.go`, `internal/proxy/error.go` |
| Metrics and health | `internal/middleware/metrics.go`, `internal/partnerkeys/metrics.go`, `cmd/server/health.go` |
| Wiring, server, shutdown | `cmd/server/main.go` |

## Code layout

```text
api-gateway/
├── cmd/server/
│   ├── main.go              # wiring, http.Server, graceful shutdown
│   └── health.go            # GET /livez
├── config/
│   ├── routes.yaml          # prefix → upstream table
│   └── public_routes.yaml   # routes that need no JWT
├── internal/
│   ├── config/              # env + YAML loading and validation
│   ├── middleware/          # metrics, partner, auth, ratelimit
│   ├── partnerkeys/         # keyset client, poller, snapshot, metrics
│   ├── problem/             # RFC 7807 error writer
│   ├── proxy/               # director, transport, circuit breaker, error handler
│   └── ratelimit/           # partner per-key limiter
└── Dockerfile
```

## Design principles

- **Stateless and in-memory.** No database, no Redis. Rate-limit buckets, circuit breakers and the partner keyset all live in process memory. Restarting the gateway resets them.
- **Trust nothing from the client.** Identity headers (`X-User-*`, `X-Partner-*`, internal tokens) are deleted before the gateway sets its own, so services can trust them.
- **Fail fast, fail clearly.** Every error the gateway writes uses the same `application/problem+json` shape and carries an `X-Request-Id`.
- **Isolate failures per upstream.** One broken service can't drag down traffic to the others.
- **Configuration, not code.** Routes and public routes are YAML files validated at startup. The gateway refuses to start with a bad config.
