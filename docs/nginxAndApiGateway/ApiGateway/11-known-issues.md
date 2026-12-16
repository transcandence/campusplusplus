# 11. Known issues and improvement ideas

Things noticed in the code while writing these docs. None of them breaks the normal flow today, but each is worth knowing.

```mermaid
quadrantChart
    title Effort vs value
    x-axis Low effort --> High effort
    y-axis Low value --> High value
    quadrant-1 Plan it
    quadrant-2 Do it first
    quadrant-3 Nice to have
    quadrant-4 Later
    Request id in logs: [0.15, 0.6]
    Dockerfile healthcheck: [0.1, 0.55]
    No tests: [0.75, 0.9]
    Breaker metric: [0.3, 0.7]
    Client IP in logs: [0.2, 0.45]
    Partner path nginx limit: [0.15, 0.4]
    Shutdown vs Docker timeout: [0.1, 0.35]
    Rate limit type URI: [0.05, 0.15]
    Secret precedence comment: [0.05, 0.2]
    Shared limiter state: [0.9, 0.3]
```

## 11.1 Request id is never logged by the gateway

nginx's 32-hex `$request_id` is accepted by `uuid.Parse`, so it travels unchanged to the services. But the gateway's own log lines (auth, circuit breaker) don't include `request_id`, except the circuit breaker's. Adding it to JwtAuth and PartnerAuth logs would let you follow one request across nginx, the gateway and a service.

## 11.2 No tests

`find api-gateway -name '*_test.go'` finds nothing. The circuit breaker (generations, permits), both rate limiters and the keyset poller have time-dependent logic that is easy to break. The code is already prepared for tests: `newCircuitBreakerWithClock`, `ratelimit.New(..., clock)`, `PartnerDeps.Now` and `Poller.now` all accept a fake clock.

## 11.3 Dockerfile healthcheck uses `/healthz`

```dockerfile
HEALTHCHECK ... CMD wget -qO- http://127.0.0.1:8080/healthz
```

The gateway doesn't serve `/healthz` itself. That path is **proxied to identity** (route `health`). So the image's built-in healthcheck reports the gateway unhealthy whenever identity is down. Compose overrides it with `/livez`, which is why it works today, but running the image elsewhere would behave differently. `/livez` is the right path.

## 11.4 No circuit breaker metric

Breaker state is only in logs. A gauge such as `campus_gateway_circuit_breaker_state{upstream}` (0 closed, 1 open, 2 half-open) would let Grafana show and alert on open breakers directly.

## 11.5 Real client IP not logged

Log lines use `r.RemoteAddr`, which is always nginx's container IP. nginx sends the real client in `X-Real-IP` / `X-Forwarded-For`. Logging that would make security logs (blocked internal paths, bad tokens) useful.

## 11.6 `/api/v1/partner` without a slash skips nginx's limit

nginx limits `location /api/v1/partner/`. A request to exactly `/api/v1/partner` matches `location /api/` instead and isn't IP-limited by nginx. The gateway's per-key limiter still applies, so partners stay limited, but invalid-key floods on that exact path aren't throttled by IP.

## 11.7 Shutdown timeout longer than Docker's

The gateway allows 15 s for in-flight requests, but Docker sends `SIGKILL` after 10 s by default. Either set `stop_grace_period: 20s` on the compose service or lower the shutdown timeout.

## 11.8 Small inconsistencies

| Where | What |
|---|---|
| `middleware/ratelimit.go` | 429 `type` is `https://api.user.ma/errors/rate-limit-exceeded`, while auth uses `https://api.campus.ma/errors/unauthorized` |
| `.env.example` | Comment says "the file form wins over the value", but `GetenvSecret` reads the plain variable first |
| `proxy/error.go` | Function name `newErrorHandeler` (typo) |
| `proxy/proxy.go` | Function name `parsTarget` (typo) |

## 11.9 Single-instance design

Rate-limit buckets, breakers and the keyset are per process. That's correct for one gateway container. Running several replicas would multiply rate limits and give each replica its own breaker view. That would need a shared store such as Redis, which isn't needed at the current scale.
