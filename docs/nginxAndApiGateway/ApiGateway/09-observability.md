# 9. Observability

The gateway exposes three things to the outside world about its own health: **metrics** for Prometheus, **structured logs** on stdout, and a **liveness** endpoint.

```mermaid
flowchart LR
    GW["API Gateway"]
    GW -->|"GET /metrics"| PROM["Prometheus<br/>every 15s"]
    PROM --> GRAF["Grafana<br/>Campus overview"]
    PROM --> AL["alerts.yml<br/>5xx rate · p95 latency"]
    GW -->|"GET /livez"| GAT["Gatus · every 60s"]
    GW -->|"GET /livez"| DOCK["Docker healthcheck · every 10s"]
    GW -->|"JSON logs on stdout"| LOGS["docker logs"]
```

## 9.1 Endpoints

| Endpoint | Handler | Goes through middleware? |
|---|---|---|
| `GET /livez` | `cmd/server/health.go` → `200 {"status":"ok"}` | No |
| `GET /metrics` | `promhttp.Handler()` | No |

Both are registered on the `ServeMux` **before** the catch-all `/`, so they never hit auth, rate limiting or the proxy. They're also not counted in the HTTP metrics.

They're only reachable inside `app_net`. nginx forwards only `/api/...` to the gateway, so `https://localhost/metrics` goes to the frontend, not the gateway.

`/livez` only says "the process is running and serving HTTP". It doesn't check upstreams; that's what Gatus's `/readyz` checks on each service are for.

## 9.2 Metrics

All metrics use the prefix `campus_gateway_`.

### HTTP traffic (`internal/middleware/metrics.go`)

| Metric | Type | Labels |
|---|---|---|
| `campus_gateway_http_requests_total` | Counter | `method`, `route`, `status` |
| `campus_gateway_http_request_duration_seconds` | Histogram (default buckets) | `method`, `route` |
| `campus_gateway_http_requests_in_flight` | Gauge | none |

```mermaid
flowchart LR
    IN(["request"]) --> A["in_flight +1<br/>start = now<br/>route = normalizeRoute(path)"]
    A --> W["wrap writer in statusRecorder"]
    W --> N["next.ServeHTTP"]
    N --> S["status = recorded or 200"]
    S --> C["requests_total{method,route,status} +1"]
    C --> D["duration{method,route}.Observe(now - start)"]
    D --> F["in_flight -1"]
```

`statusRecorder` wraps the `ResponseWriter`:
- `WriteHeader(code)` saves the first status and ignores later calls.
- `Write` without `WriteHeader` counts as `200`.
- `Unwrap()` lets `http.ResponseController` reach the real writer (flush, deadlines).

### The `route` label

To keep the number of series small, `normalizeRoute` maps every path to a fixed set:

| Path starts with | `route` |
|---|---|
| `/api/v1/identity` | `/api/v1/identity` |
| `/api/v1/housing` | `/api/v1/housing` |
| `/api/v1/partner` | `/api/v1/partner` |
| `/api/v1/transport` | `/api/v1/transport` |
| exactly `/healthz` | `/healthz` |
| anything else | `other` |

Using the raw path would create one series per user id or room id, which is called a **cardinality explosion** and can take Prometheus down.

### Partner auth (`middleware/metrics.go`)

| Metric | Type | Labels |
|---|---|---|
| `campus_gateway_partner_auth_total` | Counter | `result`: `ok`, `missing`, `invalid`, `limited`, `unsynced`, `stale` |
| `campus_gateway_partner_limiter_rejections_total` | Counter | `scope`: `key` |

### Partner keyset (`internal/partnerkeys/metrics.go`)

| Metric | Type | Labels |
|---|---|---|
| `campus_gateway_partner_keyset_entries` | Gauge | none |
| `campus_gateway_partner_keyset_age_seconds` | Gauge | none |
| `campus_gateway_partner_keyset_refresh_total` | Counter | `result`: `ok`, `not_modified`, `error`, `rejected_empty` |

The keyset gauges are updated after every poll, so `age_seconds` moves in 10-second steps.

### Go runtime

`promhttp.Handler()` also serves the default `go_*` and `process_*` collectors: goroutines, heap, GC, CPU, open file descriptors.

### Useful queries

```promql
# requests per second, per service
sum by (route) (rate(campus_gateway_http_requests_total[5m]))

# share of 5xx
sum(rate(campus_gateway_http_requests_total{status=~"5.."}[5m]))
/ sum(rate(campus_gateway_http_requests_total[5m]))

# p95 latency per service
histogram_quantile(0.95,
  sum by (le, route) (rate(campus_gateway_http_request_duration_seconds_bucket[5m])))

# circuit breaker / upstream trouble (gateway-made 502 and 503)
sum by (route, status) (rate(campus_gateway_http_requests_total{status=~"502|503"}[5m]))

# partner auth outcomes
sum by (result) (rate(campus_gateway_partner_auth_total[5m]))

# keyset freshness (fails closed above 300)
campus_gateway_partner_keyset_age_seconds
```

### Alerts that use gateway metrics

From `infra/compose/prometheus/alerts.yml`:

| Alert | Condition | for |
|---|---|---|
| `CampusHighGateway5xxRate` | > 5 % of responses are 5xx and traffic > 0.1 req/s | 2 m |
| `CampusHighGatewayLatency` | p95 > 1 s | 2 m |
| `CampusServiceDown` | `up{job="api-gateway"} == 0` (and any other target) | 2 m |

## 9.3 Logs

The gateway logs JSON to stdout with `log/slog`:

```json
{"time":"2026-12-16T10:00:00Z","level":"WARN","msg":"unauthorized request: token verification failed","method":"GET","path":"/api/v1/housing/rooms","remote_addr":"172.18.0.5:41234","error":"parsing token: token has invalid claims: token is expired"}
```

| Source | Level | Message |
|---|---|---|
| JwtAuth | INFO | `request authenticated` (user_id, role, campus_id, session_id) |
| JwtAuth | INFO | `auth bypassed for public route` |
| JwtAuth | WARN | `internal path blocked at the edge` |
| JwtAuth | WARN | `unauthorized request: ...` |
| Circuit breaker | INFO / WARN / ERROR | created, blocked, failure, state changed |
| Poller | WARN / ERROR | keyset refresh failed, empty keyset |
| main | (log package) | starting, shutting down, stopped |

Read them with:

```bash
docker compose -f infra/compose/docker-compose.yml logs -f api-gateway
```

`remote_addr` is nginx's container address, not the real client. The real client IP is in `X-Forwarded-For` / `X-Real-IP`, which aren't logged yet.

API keys and JWTs are never logged.
