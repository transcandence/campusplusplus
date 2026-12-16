# Campus++ Observability: Prometheus, Grafana and Gatus

This document describes how Campus++ is monitored: what is measured, where the numbers come from, how they reach Grafana, and which alerts watch them.

Everything here is taken from the files in the repository:

| Topic | Source file |
|---|---|
| Containers, ports, volumes | `infra/compose/docker-compose.yml` |
| Scrape jobs | `infra/compose/prometheus/prometheus.yml` |
| Alert rules | `infra/compose/prometheus/alerts.yml` |
| Grafana datasource | `infra/compose/grafana/provisioning/datasources/prometheus.yml` |
| Grafana dashboard loader | `infra/compose/grafana/provisioning/dashboards/dashboards.yml` |
| Dashboard | `infra/compose/grafana/dashboards/campus-overview.json` |
| Uptime checks | `infra/compose/gatus/config.yaml` |
| Gateway metrics | `api-gateway/internal/middleware/metrics.go`, `api-gateway/internal/partnerkeys/metrics.go` |
| Identity / Housing metrics | `services/{identity,housing}/api/internal/handler/metrics.go` |
| PostgreSQL monitoring role | `infra/compose/initdb/02-prometheus-user.sh` |

---

## 1. The big picture

```mermaid
flowchart LR
    subgraph APP["Application"]
        GW["api-gateway :8080<br/>/metrics"]
        ID["identity :8080<br/>/metrics"]
        HS["housing :8080<br/>/metrics"]
        NG["nginx :8081<br/>/stub_status"]
        PG[("postgres :5432")]
        FE["frontend :3000"]
    end

    subgraph EXP["Exporters"]
        NGX["nginx-exporter :9113"]
        PGX["postgres-exporter :9187"]
        CAD["cAdvisor :8080<br/>Docker containers"]
    end

    subgraph MON["Monitoring"]
        PROM["Prometheus :9090<br/>scrape every 15s<br/>keep 15 days"]
        RULES["alerts.yml<br/>4 rules"]
        GRAF["Grafana :3001<br/>Campus overview"]
        GATUS["Gatus :3002<br/>status page"]
    end

    NG --> NGX
    PG --> PGX

    PROM -->|"pull"| GW
    PROM -->|"pull"| ID
    PROM -->|"pull"| HS
    PROM -->|"pull"| NGX
    PROM -->|"pull"| PGX
    PROM -->|"pull"| CAD
    PROM -->|"pull itself"| PROM
    PROM --- RULES

    GRAF -->|"PromQL"| PROM

    GATUS -->|"HTTP check 60s"| ID
    GATUS -->|"HTTP check 60s"| HS
    GATUS -->|"HTTP check 60s"| GW
    GATUS -->|"HTTP check 60s"| FE
```

Three tools, three jobs:

| Tool | Question it answers | How |
|---|---|---|
| **Prometheus** | "What are the numbers, and are they bad?" | Pulls `/metrics` from every target every 15 s, stores them, evaluates alert rules |
| **Grafana** | "Show me the numbers." | Runs PromQL against Prometheus and draws the Campus overview dashboard |
| **Gatus** | "Is each service answering right now?" | Calls each service's health endpoint every 60 s and shows a status page |

Prometheus **pulls**: the services never push metrics. They only expose a `/metrics` page, and Prometheus comes to read it.

---

## 2. Containers and ports

All monitoring containers live in the `monitoring` and `all` compose profiles and share the `app_net` network with the application, so they reach services by their compose name (`identity`, `housing`, ...).

| Container | Image | Host address | Inside `app_net` |
|---|---|---|---|
| prometheus | `prom/prometheus` | `http://127.0.0.1:9090` | `prometheus:9090` |
| grafana | `grafana/grafana:10.0.1` | `http://127.0.0.1:3001` | `grafana:3000` |
| gatus | `ghcr.io/twin/gatus:v5.38.0` | `http://127.0.0.1:3002` | `gatus:8080` |
| nginx-exporter | `nginx/nginx-prometheus-exporter:1.4.2` | not published | `nginx-exporter:9113` |
| postgres-exporter | `prometheuscommunity/postgres-exporter:v0.18.1` | not published | `postgres-exporter:9187` |
| cadvisor | `ghcr.io/google/cadvisor:v0.61.1` | random host port | `cadvisor:8080` |

- Prometheus, Grafana and Gatus are bound to `127.0.0.1`, so they are only reachable from your own machine.
- Data that survives restarts: `prometheus_data` (metrics, kept **15 days** by `--storage.tsdb.retention.time=15d`), `grafana_data`, `gatus_data`.
- Config files are mounted **read-only**. Edit them in the repo, then restart the container.

---

## 3. What each target exposes

```mermaid
flowchart TB
    subgraph GO["Go services: own instrumentation"]
        G1["api-gateway<br/>campus_gateway_*"]
        G2["identity<br/>campus_identity_*"]
        G3["housing<br/>campus_housing_*"]
        GR["all three also expose<br/>go_* and process_* runtime metrics"]
    end

    subgraph EX["Exporters: translate other systems"]
        E1["nginx-exporter<br/>nginx_* from stub_status"]
        E2["postgres-exporter<br/>pg_* via role prometheus"]
        E3["cAdvisor<br/>container_* from Docker"]
    end

    subgraph AUTO["Added by Prometheus itself"]
        U["up · one per target<br/>1 = scrape ok, 0 = failed"]
    end
```

### 3.1 API Gateway: `campus_gateway_*`

Registered with `promauto`, served at `GET /metrics` on `api-gateway:8080`.

| Metric | Type | Labels | Meaning |
|---|---|---|---|
| `campus_gateway_http_requests_total` | Counter | `method`, `route`, `status` | Every response the gateway sends |
| `campus_gateway_http_request_duration_seconds` | Histogram | `method`, `route` | Time from request in to response out |
| `campus_gateway_http_requests_in_flight` | Gauge | none | Requests being handled right now |
| `campus_gateway_partner_auth_total` | Counter | `result` | Partner API key checks: `ok`, `missing`, `invalid`, `limited`, `unsynced`, `stale` |
| `campus_gateway_partner_limiter_rejections_total` | Counter | `scope` | Partner requests rejected by the per-key limiter |
| `campus_gateway_partner_keyset_entries` | Gauge | none | Number of partner keys in the current snapshot |
| `campus_gateway_partner_keyset_age_seconds` | Gauge | none | Time since Identity last confirmed the snapshot |
| `campus_gateway_partner_keyset_refresh_total` | Counter | `result` | Keyset polls: `ok`, `not_modified`, `error`, `rejected_empty` |

**Where the HTTP metrics are recorded.** The `Metrics` middleware is the outermost layer of the gateway, so it sees every response, including the 401, 404, 429, 502 and 503 that the gateway produces itself:

```mermaid
flowchart LR
    IN(["request"]) --> M["Metrics middleware<br/>in_flight +1 · start timer"]
    M --> CHAIN["PartnerAuth → JwtAuth<br/>→ RateLimiter → proxy"]
    CHAIN --> REC["statusRecorder<br/>keeps the status code"]
    REC --> OBS["requests_total{method, route, status} +1<br/>duration observed<br/>in_flight -1"]
    OBS --> OUT(["response"])
```

**The `route` label is normalized** to keep the number of time series small. `normalizeRoute` maps every path to one of:

| Path | `route` label |
|---|---|
| `/api/v1/identity/...` | `/api/v1/identity` |
| `/api/v1/housing/...` | `/api/v1/housing` |
| `/api/v1/partner/...` | `/api/v1/partner` |
| `/api/v1/transport/...` | `/api/v1/transport` |
| `/healthz` | `/healthz` |
| anything else | `other` |

Without this, every user ID or room ID in a URL would create a new time series.

### 3.2 Identity and Housing: `campus_identity_*`, `campus_housing_*`

Both services use the same Gin middleware (`handler.Metrics()`, added with `router.Use`) and serve `GET /metrics` on port `8080`.

| Metric | Type | Labels |
|---|---|---|
| `campus_<service>_http_requests_total` | Counter | `method`, `route`, `status` |
| `campus_<service>_http_request_duration_seconds` | Histogram (default buckets) | `method`, `route` |
| `campus_<service>_http_requests_in_flight` | Gauge | none |

- `route` is Gin's route template (`ctx.FullPath()`), for example `/identity/users/:id`, so IDs never become labels. Requests that match no route get `route="unmatched"`.
- Calls to `/metrics` itself are skipped, so Prometheus scrapes don't count as traffic.
- The gRPC server on identity `:9090` is **not** instrumented. Housing → Identity gRPC calls don't appear in these metrics.

These metrics are scraped and can be queried in Prometheus. **The dashboard doesn't show them yet**: its Identity and Housing panels only use `up` and Go runtime metrics. See [section 9](#9-gaps-and-ideas).

### 3.3 Go runtime metrics

Every Go process that uses `promhttp.Handler()` (gateway, identity, housing, and Prometheus itself) also exposes the default collectors:

| Metric | Meaning |
|---|---|
| `go_goroutines` | Goroutines alive right now. A steady climb usually means a leak |
| `go_memstats_heap_inuse_bytes` | Heap memory in use |
| `process_cpu_seconds_total`, `process_resident_memory_bytes` | Process CPU and memory |

### 3.4 PostgreSQL: `pg_*`

`postgres-exporter` connects to `postgres:5432` as the role **`prometheus`**. That role is created at first database start by `initdb/02-prometheus-user.sh`, with the password from `POSTGRES_EXPORTER_PASSWORD` in `infra/compose/.env`, and is granted `pg_monitor` (read access to statistics only, no table data).

| Metric | Meaning |
|---|---|
| `pg_up` | 1 if the exporter could connect to PostgreSQL |
| `pg_stat_database_numbackends` | Open connections per database |
| `pg_stat_activity_max_tx_duration` | Longest running transaction per database |
| `pg_stat_database_deadlocks` | Deadlock counter per database |
| `pg_database_size_bytes` | Size per database |

`up{job="postgres"}` and `pg_up` answer different questions:

```mermaid
flowchart LR
    PROM["Prometheus"] -->|"up{job=postgres}<br/>can I reach the exporter?"| PGX["postgres-exporter"]
    PGX -->|"pg_up<br/>can the exporter log in?"| PG[("PostgreSQL")]
```

| `up{job="postgres"}` | `pg_up` | Meaning |
|---|---|---|
| 1 | 1 | All good |
| 1 | 0 | Exporter runs, database is down or the `prometheus` role can't log in |
| 0 | no data | Exporter container is down or unreachable |

The `prometheus` role is only created when the database volume is **first initialized**. If you set `POSTGRES_EXPORTER_PASSWORD` after `postgres_data` already existed, the role doesn't exist and `pg_up` stays 0.

### 3.5 nginx: `nginx_*`

nginx exposes its counters through its third `server` block, on port `8081`, which is only reachable inside `app_net`:

```nginx
server {
    listen 8081;
    location = /stub_status { stub_status; }
    location / { return 404; }
}
```

`nginx-exporter` reads `http://nginx:8081/stub_status` and turns it into metrics such as `nginx_connections_active`, `nginx_http_requests_total` and `nginx_up`.

### 3.6 Containers: `container_*`

cAdvisor runs privileged and reads Docker's cgroups (`/sys`, `/var/lib/docker`, ...). It reports CPU, memory and network for **every** container on the host, labeled by container `name` and `image`.

| Metric | Meaning |
|---|---|
| `container_cpu_usage_seconds_total` | CPU time; `rate()` gives cores used |
| `container_memory_working_set_bytes` | Memory that can't be reclaimed (what the OOM killer looks at) |
| `container_network_receive_bytes_total` | Bytes received |
| `container_network_transmit_bytes_total` | Bytes sent |

The dashboard filters with `{image!="", name!=""}` to drop cgroup entries that aren't real containers.

---

## 4. Prometheus

### 4.1 Configuration

```yaml
global:
  scrape_interval: 15s       # read every target every 15 s
  evaluation_interval: 15s   # check alert rules every 15 s

rule_files:
  - /etc/prometheus/alerts.yml

scrape_configs:
  - job_name: 'prometheus'   # targets: ['localhost:9090']
  - job_name: 'api-gateway'  # targets: ['api-gateway:8080']
  - job_name: 'identity'     # targets: ['identity:8080']
  - job_name: 'housing'      # targets: ['housing:8080']
  - job_name: 'nginx'        # targets: ['nginx-exporter:9113']
  - job_name: 'postgres'     # targets: ['postgres-exporter:9187']
  - job_name: 'cadvisor'     # targets: ['cadvisor:8080']
```

No `metrics_path` is set, so Prometheus reads `/metrics` on each target. `localhost:9090` means Prometheus's own container, not your machine.

### 4.2 One scrape, step by step

```mermaid
sequenceDiagram
    autonumber
    participant P as Prometheus
    participant T as Target (e.g. api-gateway:8080)
    participant DB as TSDB (prometheus_data)

    loop every 15s, for each job
        P->>T: GET /metrics
        alt target answers
            T-->>P: text: name{labels} value
            P->>DB: store samples + timestamp<br/>add labels job, instance
            P->>DB: up{job, instance} = 1
        else timeout / refused / error
            P->>DB: up{job, instance} = 0
        end
    end
    Note over DB: samples older than 15 days are deleted
```

Every sample gets two extra labels: `job` (from `job_name`) and `instance` (the target address). The dashboard and alerts rely on `job`.

---

## 5. Alerts

Rules live in `prometheus/alerts.yml`, in two groups evaluated every 15 s.

### 5.1 The rules

| Group | Alert | Fires when | `for` | Severity |
|---|---|---|---|---|
| campus-availability | **CampusServiceDown** | `up == 0`: any target can't be scraped | 2m | critical |
| campus-availability | **CampusPostgresDown** | `pg_up == 0`: exporter can't log in to PostgreSQL | 2m | critical |
| campus-performance | **CampusHighGateway5xxRate** | more than 5% of gateway responses are 5xx **and** traffic is above 0.1 req/s | 2m | warning |
| campus-performance | **CampusHighGatewayLatency** | gateway p95 latency above 1 s | 2m | warning |

The 5xx rule:

```promql
(
  sum(rate(campus_gateway_http_requests_total{status=~"5.."}[5m]))
  /
  clamp_min(sum(rate(campus_gateway_http_requests_total[5m])), 0.001)
) > 0.05
and
sum(rate(campus_gateway_http_requests_total[5m])) > 0.1
```

- `clamp_min(..., 0.001)` avoids dividing by zero when there's no traffic.
- The `and ... > 0.1` part stops one failed request out of two from firing an alert at 3 a.m.

The latency rule:

```promql
histogram_quantile(0.95,
  sum by (le) (rate(campus_gateway_http_request_duration_seconds_bucket[5m]))
) > 1
```

Gateway-generated errors count too. A circuit breaker that is open returns 503, and an unreachable upstream returns 502, so both feed the 5xx alert.

### 5.2 Life of an alert

```mermaid
stateDiagram-v2
    [*] --> Inactive
    Inactive --> Pending: expression becomes true
    Pending --> Inactive: false again before 2 minutes
    Pending --> Firing: still true after 2 minutes
    Firing --> Inactive: expression false again
```

The `for: 2m` delay filters out short blips, like a service restarting.

### 5.3 Where alerts go

**Nowhere yet.** There is no Alertmanager in the compose file and no `alerting:` block in `prometheus.yml`. Alerts are evaluated and visible at `http://127.0.0.1:9090/alerts`, but nobody gets an email or a message. Sending notifications would need an `alertmanager` container plus an `alerting:` section in `prometheus.yml`.

---

## 6. Grafana

### 6.1 How Grafana gets set up automatically

Nothing is configured by hand in the UI. On start, Grafana reads its provisioning files:

```mermaid
flowchart LR
    subgraph REPO["infra/compose/grafana (mounted read-only)"]
        DS["provisioning/datasources/prometheus.yml"]
        DP["provisioning/dashboards/dashboards.yml"]
        DJ["dashboards/campus-overview.json"]
    end

    subgraph G["Grafana container"]
        D1["Datasource 'Prometheus'<br/>uid: prometheus<br/>url: http://prometheus:9090<br/>default"]
        D2["Provider 'Campus'<br/>reads /etc/grafana/dashboards<br/>into folder 'Campus'"]
        D3["Dashboard<br/>Campus - Observability Overview"]
    end

    DS --> D1
    DP --> D2
    DJ --> D2
    D2 --> D3
    D3 -->|"panels use datasource uid: prometheus"| D1
    D1 -->|"PromQL over app_net"| PROM["Prometheus"]
```

| Setting | Value | Why it matters |
|---|---|---|
| Datasource `uid` | `prometheus` | The dashboard JSON refers to this UID. If they differ, panels show "datasource not found" |
| Datasource `access` | `proxy` | The Grafana server queries Prometheus, not your browser |
| Datasource `url` | `http://prometheus:9090` | Compose service name, resolved on `app_net` |
| Dashboard path | `/etc/grafana/dashboards` | Mounted from `infra/compose/grafana/dashboards` |
| Folder | `Campus` | Where the dashboard appears in the UI |
| `editable: true` | | You can change panels in the UI, but **changes are not saved back to the repo**. Export the JSON and commit it |

Login uses `GRAFANA_ADMIN_USER` and `GRAFANA_ADMIN_PASSWORD` from `infra/compose/.env`. Anonymous access is disabled.

### 6.2 The Campus overview dashboard

| Setting | Value |
|---|---|
| Title | Campus - Observability Overview |
| UID | `campus-overview` |
| Refresh | every 15 s |
| Default range | last 1 hour |

29 panels in 5 rows:

```mermaid
flowchart TB
    D["Campus - Observability Overview"]
    D --> R1["Service Health · 6<br/>PostgreSQL · API Gateway · Identity<br/>Housing · nginx · cAdvisor"]
    D --> R2["Gateway Traffic · 8<br/>req/s · 5xx rate · p95 · in flight<br/>latency p50/p95/p99 · by status<br/>partner auth · partner limiter"]
    D --> R3["PostgreSQL · 4<br/>connections · longest tx<br/>deadlocks · size"]
    D --> R4["Containers · 4<br/>CPU · memory · net in · net out"]
    D --> R5["Go Runtime · 2<br/>goroutines · heap in use"]
```

#### Service Health (stat panels: UP / DOWN / NO DATA)

| Panel | Query |
|---|---|
| PostgreSQL | `min(pg_up)` |
| API Gateway | `min(up{job="api-gateway"})` |
| Identity | `min(up{job="identity"})` |
| Housing | `min(up{job="housing"})` |
| nginx | `min(up{job="nginx"})` |
| cAdvisor | `min(up{job="cadvisor"})` |

The nginx panel checks the **exporter**. It's UP as long as `nginx-exporter` can be scraped, and the exporter reports `nginx_up` separately for nginx itself.

#### Gateway Traffic

| Panel | Query | Unit |
|---|---|---|
| Requests / sec | `sum(rate(campus_gateway_http_requests_total[5m]))` | req/s |
| 5xx Error Rate | `(sum(rate(...{status=~"5.."}[5m])) or vector(0)) / clamp_min(sum(rate(...[5m])), 1e-9)` | % |
| p95 Latency | `histogram_quantile(0.95, sum by (le) (rate(..._duration_seconds_bucket[5m])))` | s |
| Requests In Flight | `sum(campus_gateway_http_requests_in_flight)` | count |
| Latency Percentiles | p50, p95, p99 with `[$__rate_interval]` | s |
| Requests by Status Code | `sum by (status) (rate(campus_gateway_http_requests_total[$__rate_interval]))` | req/s |
| Partner Auth Results | `sum by (result) (rate(campus_gateway_partner_auth_total[$__rate_interval]))` | req/s |
| Partner Rate Limiter Rejections | `sum by (scope) (rate(campus_gateway_partner_limiter_rejections_total[$__rate_interval]))` | req/s |

`or vector(0)` makes the 5xx panel show 0% instead of "No data" when there has never been a 5xx.

#### PostgreSQL

System databases are excluded with `datname!~"template0|template1|postgres"`, so you see the application databases (identity and housing).

| Panel | Query |
|---|---|
| Active Connections | `sum by (datname) (pg_stat_database_numbackends{...})` |
| Longest Transaction | `max by (datname) (pg_stat_activity_max_tx_duration{...})` |
| Deadlocks / sec | `sum by (datname) (rate(pg_stat_database_deadlocks{...}[$__rate_interval]))` |
| Database Size | `sum by (datname) (pg_database_size_bytes{...})` |

#### Containers

Grouped by container `name`.

| Panel | Query |
|---|---|
| CPU Usage (cores) | `sum by (name) (rate(container_cpu_usage_seconds_total{image!="",name!=""}[$__rate_interval]))` |
| Memory Working Set | `sum by (name) (container_memory_working_set_bytes{image!="",name!=""})` |
| Network Received | `sum by (name) (rate(container_network_receive_bytes_total{...}[$__rate_interval]))` |
| Network Transmitted | `sum by (name) (rate(container_network_transmit_bytes_total{...}[$__rate_interval]))` |

A CPU value of `1` means one full core, and `0.25` means a quarter of a core.

#### Go Runtime

| Panel | Query |
|---|---|
| Goroutines | `sum by (job) (go_goroutines)` |
| Heap In Use | `sum by (job) (go_memstats_heap_inuse_bytes)` |

One line per `job`: api-gateway, identity, housing and prometheus.

---

## 7. Gatus: the status page

Gatus is separate from Prometheus. It doesn't read metrics; it **calls the services like a client would** and checks the answer.

```mermaid
flowchart LR
    G["Gatus<br/>every 60s"] -->|"GET /readyz"| ID["identity:8080"]
    G -->|"GET /readyz"| HS["housing:8080"]
    G -->|"GET /livez"| GW["api-gateway:8080"]
    G -->|"GET /"| FE["frontend:3000"]
    G --> DB[("gatus_data<br/>SQLite history")]
    G --> UI["Status page<br/>127.0.0.1:3002"]
```

| Endpoint | Checks |
|---|---|
| Identity readiness | status 200, `status == ok`, `database == ok`, under 1500 ms |
| Housing readiness | status 200, `status == ok`, `database == ok`, under 1500 ms |
| API Gateway liveness | status 200, `status == ok`, under 1500 ms |
| Frontend | status 200 |

**Prometheus `up` vs Gatus.** `up = 1` only proves `/metrics` answered. Gatus's `/readyz` check also proves the service can reach its database. A service can be "up" in Prometheus and still fail in Gatus.

Gatus also has `metrics: true`, so it exposes its own `/metrics`. Prometheus does **not** scrape it yet.

---

## 8. Running and checking the stack

### 8.1 Start

```bash
# everything: app + monitoring
docker compose -f infra/compose/docker-compose.yml --profile all up -d

# check the containers
docker compose -f infra/compose/docker-compose.yml --profile all ps
```

### 8.2 Open

| What | URL |
|---|---|
| Prometheus targets | http://127.0.0.1:9090/targets |
| Prometheus alerts | http://127.0.0.1:9090/alerts |
| Prometheus query page | http://127.0.0.1:9090/graph |
| Grafana | http://127.0.0.1:3001 → Dashboards → Campus |
| Gatus | http://127.0.0.1:3002 |

### 8.3 After changing a config file

| You changed | Run |
|---|---|
| `prometheus.yml` or `alerts.yml` | `docker compose -f infra/compose/docker-compose.yml restart prometheus` |
| Grafana provisioning or dashboard JSON | `docker compose -f infra/compose/docker-compose.yml restart grafana` |
| `gatus/config.yaml` | `docker compose -f infra/compose/docker-compose.yml restart gatus` |
| Go metrics code | rebuild the service: `docker compose -f infra/compose/docker-compose.yml up -d --build <service>` |

### 8.4 Troubleshooting

```mermaid
flowchart TD
    START{"What's wrong?"}

    START -->|"panel says DOWN"| T1["Open :9090/targets<br/>read 'Last error'"]
    T1 --> T1a{"error type"}
    T1a -->|"no such host"| F1["Container not running<br/>or not on app_net"]
    T1a -->|"connection refused"| F2["Wrong port, or<br/>service still starting"]
    T1a -->|"404"| F3["Service has no /metrics route"]

    START -->|"panel says No data"| T2["Run the panel's query<br/>in :9090/graph"]
    T2 --> T2a{"result"}
    T2a -->|"empty"| F4["Metric never produced:<br/>no traffic yet, or wrong name"]
    T2a -->|"has data"| F5["Grafana side:<br/>datasource uid or time range"]

    START -->|"PostgreSQL DOWN"| T3{"up{job=postgres}"}
    T3 -->|"0"| F6["postgres-exporter container down"]
    T3 -->|"1, pg_up = 0"| F7["DB down, or role 'prometheus' missing:<br/>created only on first DB init"]

    START -->|"dashboard missing"| F8["Check grafana logs for<br/>JSON or provisioning errors"]
```

Useful logs:

```bash
docker compose -f infra/compose/docker-compose.yml logs -f prometheus
docker compose -f infra/compose/docker-compose.yml logs -f grafana
docker compose -f infra/compose/docker-compose.yml logs -f postgres-exporter
```

---

## 9. Gaps and ideas

What the current setup does **not** cover, in rough order of value:

| Gap | Effect | What it would take |
|---|---|---|
| No Alertmanager | Alerts fire but notify nobody | Add an `alertmanager` service and an `alerting:` block in `prometheus.yml` |
| Identity / Housing HTTP metrics not on the dashboard | They're collected but invisible | Add panels using `campus_identity_*` and `campus_housing_*` |
| Partner keyset metrics not on the dashboard or in alerts | A stale keyset (gateway returns 503 to partners) is only visible in raw Prometheus | Panel on `campus_gateway_partner_keyset_age_seconds`, alert when it nears 300 s |
| No circuit breaker metric | You can't see a breaker open, only the 503s it causes | A gauge for breaker state per upstream in the gateway |
| gRPC (housing → identity) not instrumented | Internal call errors and latency are invisible | gRPC interceptors from `go-grpc-middleware/providers/prometheus` |
| Gatus not scraped | Status history isn't in Prometheus | Add a `gatus` job pointing at `gatus:8080` |
| Only gateway alerts on 5xx / latency | Slow DB queries in a service only show up indirectly | Same two rules on the service metrics |

---

## 10. PromQL cheat sheet

### Metric types

```mermaid
flowchart LR
    C["Counter<br/>only goes up<br/>resets on restart"] -->|"use rate() / increase()"| CR["per-second rate"]
    G["Gauge<br/>up and down"] -->|"use as is<br/>or avg/max"| GV["current value"]
    H["Histogram<br/>_bucket · _sum · _count"] -->|"use histogram_quantile()"| HQ["p50 / p95 / p99"]
```

### Ready-to-use queries

```promql
# Which targets are down?
up == 0

# Gateway traffic per route
sum by (route) (rate(campus_gateway_http_requests_total[5m]))

# Gateway 4xx vs 5xx
sum by (status) (rate(campus_gateway_http_requests_total{status=~"4..|5.."}[5m]))

# Gateway p95 per route
histogram_quantile(0.95,
  sum by (le, route) (rate(campus_gateway_http_request_duration_seconds_bucket[5m])))

# Identity: slowest routes (p95)
histogram_quantile(0.95,
  sum by (le, route) (rate(campus_identity_http_request_duration_seconds_bucket[5m])))

# Housing: error rate per route
sum by (route) (rate(campus_housing_http_requests_total{status=~"5.."}[5m]))
/
sum by (route) (rate(campus_housing_http_requests_total[5m]))

# Partner keyset freshness (gateway returns 503 above 300 s)
campus_gateway_partner_keyset_age_seconds

# Partner keyset polls that failed in the last hour
increase(campus_gateway_partner_keyset_refresh_total{result="error"}[1h])

# Containers using the most memory
topk(5, container_memory_working_set_bytes{image!="", name!=""})

# PostgreSQL connections per database
sum by (datname) (pg_stat_database_numbackends{datname!~"template0|template1|postgres"})
```

### Two rules that avoid most mistakes

1. **Never graph a raw counter.** `campus_gateway_http_requests_total` only grows. Wrap it in `rate(...[5m])`.
2. **Keep `le` when aggregating histograms.** `sum by (le)` or `sum by (le, route)` before `histogram_quantile`. Dropping `le` breaks the percentile.
