# Campus Observability Documentation
## Prometheus and Grafana

## 1. Introduction

Campus uses **Prometheus** and **Grafana** to monitor application services, infrastructure, and database performance.

- **Prometheus** collects, stores, and evaluates metrics.
- **Grafana** queries Prometheus and displays metrics through dashboards.
- **Exporters** expose metrics from infrastructure components such as PostgreSQL, Nginx, and Docker containers.
- **Application instrumentation** exposes metrics from the API Gateway, Identity, and Housing services.
- **Prometheus alerting rules** detect availability and performance problems.

The monitoring system provides visibility into:

1. API Gateway traffic and performance.
2. Identity and Housing service availability and Go runtime behavior.
3. PostgreSQL database activity.
4. Nginx exporter availability.
5. Container CPU, memory, and network usage.
6. Prometheus monitoring health.

---

## 2. Monitoring Architecture

### 2.1 Architecture overview

The monitoring data flow is:

```text
                    Campus Application
                            |
          +-----------------+-----------------+
          |                 |                 |
      API Gateway        Identity           Housing
          |                 |                 |
          +-----------------+-----------------+
                            |
                    /metrics endpoints
                            |
                            v
                    +---------------+
                    |  Prometheus   |
                    |  Port 9090    |
                    +---------------+
                            |
                 Scraping and storage
                            |
                 +----------+----------+
                 |                     |
           Alert Rules            PromQL queries
                 |                     |
                 v                     v
           Alert evaluation      +------------+
                                 |  Grafana   |
                                 |  Port 3001 |
                                 +------------+
                                       |
                                       v
                              Campus Overview
                                  Dashboard
```

Infrastructure metrics are collected through exporters:

```text
PostgreSQL  ---> postgres-exporter ----+
Nginx       ---> nginx-exporter -------+
Docker      ---> cAdvisor -------------+---> Prometheus
Prometheus  ---------------------------+
```

### 2.2 Responsibilities

| Component | Responsibility |
|---|---|
| API Gateway | Exposes application metrics |
| Identity | Exposes application and Go runtime metrics |
| Housing | Exposes application and Go runtime metrics |
| PostgreSQL Exporter | Exposes PostgreSQL database metrics |
| Nginx Exporter | Exposes Nginx metrics |
| cAdvisor | Exposes container resource metrics |
| Prometheus | Scrapes, stores, and evaluates metrics |
| Grafana | Visualizes metrics through dashboards |

Prometheus collects metrics from targets. Grafana does not scrape the application services directly; it queries Prometheus.

---

## 3. Prometheus Configuration

### 3.1 Main configuration

The Prometheus configuration defines global scraping behavior, alert rule files, and monitoring targets.

```yaml
global:
  scrape_interval: 15s
  evaluation_interval: 15s

rule_files:
  - /etc/prometheus/alerts.yml

scrape_configs:
  - job_name: 'prometheus'
    static_configs:
      - targets: ['localhost:9090']

  - job_name: 'api-gateway'
    static_configs:
      - targets: ['api-gateway:8080']

  - job_name: 'identity'
    static_configs:
      - targets: ['identity:8080']

  - job_name: 'housing'
    static_configs:
      - targets: ['housing:8080']

  - job_name: 'nginx'
    static_configs:
      - targets: ['nginx-exporter:9113']

  - job_name: 'postgres'
    static_configs:
      - targets: ['postgres-exporter:9187']

  - job_name: 'cadvisor'
    static_configs:
      - targets: ['cadvisor:8080']
```

### 3.2 Global configuration

**Scrape interval**

```yaml
scrape_interval: 15s
```

Prometheus attempts to collect metrics from each configured target every 15 seconds.

For example:

1. Prometheus contacts the API Gateway metrics endpoint.
2. The API Gateway returns its current metric values.
3. Prometheus stores the samples with timestamps and labels.
4. The process repeats according to the scrape interval.

**Evaluation interval**

```yaml
evaluation_interval: 15s
```

Prometheus evaluates its configured alerting and recording rules every 15 seconds.

The scrape interval and evaluation interval have different purposes:

| Setting | Purpose |
|---|---|
| `scrape_interval` | Collect metrics |
| `evaluation_interval` | Evaluate rules |

### 3.3 Scrape targets

The configuration contains seven scrape jobs.

| Job | Target | Purpose |
|---|---|---|
| prometheus | localhost:9090 | Monitor Prometheus itself |
| api-gateway | api-gateway:8080 | Gateway metrics |
| identity | identity:8080 | Identity metrics |
| housing | housing:8080 | Housing metrics |
| nginx | nginx-exporter:9113 | Nginx exporter metrics |
| postgres | postgres-exporter:9187 | PostgreSQL metrics |
| cadvisor | cadvisor:8080 | Container metrics |

**Important:** These targets use Docker service names. Prometheus must be able to resolve and reach them on the Docker network.

The `localhost:9090` target refers to Prometheus itself inside its own container, not the host machine.

### 3.4 Scrape status

Prometheus automatically exposes the `up` metric for each scrape target.

Examples:

```promql
up
```

```promql
up{job="api-gateway"}
```

```promql
up{job="identity"}
```

```promql
up{job="housing"}
```

Interpretation:

| Value | Meaning |
|---|---|
| `1` | Prometheus successfully scraped the target |
| `0` | The scrape failed |

A target with `up = 0` may have an unavailable service, an incorrect address, a network problem, or a metrics endpoint problem.

---

## 4. Application Metrics

The Campus backend services expose metrics that Prometheus can collect.

### 4.1 API Gateway

The API Gateway provides HTTP traffic and request performance metrics.

The dashboard uses the following metric families:

| Metric | Type | Purpose |
|---|---|---|
| `campus_gateway_http_requests_total` | Counter | Total HTTP requests |
| `campus_gateway_http_request_duration_seconds_bucket` | Histogram bucket | Request duration distribution |
| `campus_gateway_http_requests_in_flight` | Gauge | Requests currently being processed |

#### A. Total HTTP requests

```promql
sum(rate(campus_gateway_http_requests_total[5m]))
```

This calculates the average request rate per second over the last five minutes.

- `rate()` calculates the per-second increase of a counter.
- `sum()` aggregates the matching time series.

#### B. HTTP 5xx error rate

```promql
(
  sum(rate(campus_gateway_http_requests_total{status=~"5.."}[5m]))
  or vector(0)
)
/
clamp_min(
  sum(rate(campus_gateway_http_requests_total[5m])),
  1e-9
)
```

This calculates the proportion of requests returning HTTP 5xx responses.

The dashboard displays this as a percentage.

#### C. Request latency

The gateway uses a histogram to observe request durations.

p50:

```promql
histogram_quantile(
  0.50,
  sum by (le) (
    rate(campus_gateway_http_request_duration_seconds_bucket[$__rate_interval])
  )
)
```

p95:

```promql
histogram_quantile(
  0.95,
  sum by (le) (
    rate(campus_gateway_http_request_duration_seconds_bucket[$__rate_interval])
  )
)
```

p99:

```promql
histogram_quantile(
  0.99,
  sum by (le) (
    rate(campus_gateway_http_request_duration_seconds_bucket[$__rate_interval])
  )
)
```

These percentiles help understand the distribution of request latency:

| Percentile | Meaning |
|---|---|
| p50 | Half of requests completed within this duration |
| p95 | 95% of requests completed within this duration |
| p99 | 99% of requests completed within this duration |

For example, a p95 latency of 0.8 seconds means approximately 95% of observed requests completed within 0.8 seconds.

#### D. Requests in flight

```promql
sum(campus_gateway_http_requests_in_flight)
```

This displays the number of HTTP requests currently being processed by the gateway.

#### E. Requests by HTTP status

```promql
sum by (status) (
  rate(campus_gateway_http_requests_total[$__rate_interval])
)
```

This separates request rates by HTTP status code.

It helps distinguish successful responses from client errors and server errors.

### 4.2 Identity service

Identity is monitored through its Prometheus target health and Go runtime metrics.

The dashboard includes:

**Service availability**

```promql
min(up{job="identity"})
```

This indicates whether Prometheus can scrape the Identity metrics endpoint.

**Go goroutines**

```promql
sum by (job) (go_goroutines)
```

This measures the number of goroutines currently existing in the Go process.

**Go heap memory**

```promql
sum by (job) (go_memstats_heap_inuse_bytes)
```

This measures the amount of heap memory currently in use.

These runtime metrics help identify changes in process concurrency and memory usage.

### 4.3 Housing service

Housing is monitored in the same way through its Prometheus target and Go runtime metrics.

**Service availability**

```promql
min(up{job="housing"})
```

**Go goroutines**

```promql
sum by (job) (go_goroutines)
```

**Go heap memory**

```promql
sum by (job) (go_memstats_heap_inuse_bytes)
```

These metrics help monitor the availability and runtime behavior of the Housing service.

**Note:** The dashboard configuration confirms these availability and runtime queries. It does not establish that Identity or Housing has dedicated HTTP request counters, latency histograms, or business metrics. Those require separate instrumentation and dashboard queries.

---

## 5. PostgreSQL Monitoring

PostgreSQL metrics are collected through `postgres-exporter`.

Prometheus scrapes:

```yaml
- job_name: 'postgres'
  static_configs:
    - targets: ['postgres-exporter:9187']
```

### 5.1 PostgreSQL availability

```promql
min(pg_up)
```

The `pg_up` metric indicates whether the exporter can connect to PostgreSQL.

| Value | Meaning |
|---|---|
| `1` | PostgreSQL connection successful |
| `0` | Exporter cannot connect to PostgreSQL |

This differs from the Prometheus `up` metric:

- `up` checks whether Prometheus successfully scraped the exporter.
- `pg_up` checks whether the exporter successfully connected to PostgreSQL.

The exporter can be reachable while PostgreSQL itself is unavailable.

### 5.2 Active connections

```promql
sum by (datname) (
  pg_stat_database_numbackends{
    datname!~"template0|template1|postgres"
  }
)
```

This displays the number of active database backends for each application database.

The query excludes:

- `template0`
- `template1`
- `postgres`

### 5.3 Longest transaction

```promql
max by (datname) (
  pg_stat_activity_max_tx_duration{
    datname!~"template0|template1|postgres"
  }
)
```

This displays the maximum transaction duration per database, using the metric exposed by the exporter.

Long-running transactions may indicate slow queries, blocked operations, or application behavior that needs investigation.

### 5.4 Deadlocks per second

```promql
sum by (datname) (
  rate(
    pg_stat_database_deadlocks{
      datname!~"template0|template1|postgres"
    }[$__rate_interval]
  )
)
```

This measures the rate of database deadlocks per second for each application database.

A deadlock occurs when transactions wait on resources held by one another, preventing them from proceeding.

### 5.5 Database size

```promql
sum by (datname) (
  pg_database_size_bytes{
    datname!~"template0|template1|postgres"
  }
)
```

This displays database size in bytes.

It helps monitor database growth and storage consumption.

---

## 6. Container Monitoring with cAdvisor

cAdvisor collects resource usage information from Docker containers.

Prometheus scrapes:

```yaml
- job_name: 'cadvisor'
  static_configs:
    - targets: ['cadvisor:8080']
```

The dashboard filters out empty image and container-name labels:

```promql
{image!="",name!=""}
```

### 6.1 CPU usage

```promql
sum by (name) (
  rate(
    container_cpu_usage_seconds_total{
      image!="",
      name!=""
    }[$__rate_interval]
  )
)
```

The metric `container_cpu_usage_seconds_total` is a cumulative CPU-time counter.

Applying `rate()` calculates CPU consumption over time.

The resulting value represents CPU cores being consumed, approximately:

- `1` = one CPU core fully utilized.
- `0.5` = half of one CPU core.
- `2` = approximately two CPU cores.

### 6.2 Memory usage

```promql
sum by (name) (
  container_memory_working_set_bytes{
    image!="",
    name!=""
  }
)
```

This measures the container memory working set in bytes.

It is useful for identifying containers with increasing memory consumption.

### 6.3 Network received

```promql
sum by (name) (
  rate(
    container_network_receive_bytes_total{
      image!="",
      name!=""
    }[$__rate_interval]
  )
)
```

This calculates the incoming network traffic rate for each container.

### 6.4 Network transmitted

```promql
sum by (name) (
  rate(
    container_network_transmit_bytes_total{
      image!="",
      name!=""
    }[$__rate_interval]
  )
)
```

This calculates the outgoing network traffic rate for each container.

---

## 7. Nginx Monitoring

Nginx monitoring uses `nginx-prometheus-exporter`.

Prometheus scrapes the exporter:

```yaml
- job_name: 'nginx'
  static_configs:
    - targets: ['nginx-exporter:9113']
```

The dashboard includes an Nginx service health panel:

```promql
min(up{job="nginx"})
```

This checks whether Prometheus can scrape the Nginx exporter.

**Important:** This confirms exporter availability, not necessarily that every Nginx request is being served successfully. Detailed Nginx traffic panels require corresponding exporter metrics and dashboard queries.

---

## 8. Prometheus Self-Monitoring

Prometheus monitors itself through:

```yaml
- job_name: 'prometheus'
  static_configs:
    - targets: ['localhost:9090']
```

This allows Prometheus to expose its own metrics, including:

- Scrape and rule evaluation activity.
- Storage and time-series behavior.
- Process and Go runtime metrics.
- Prometheus service availability.

The dashboard's Go runtime queries aggregate by `job`, so other Go-based targets may also appear.

---

## 9. Alerting Rules

Prometheus loads alerting rules from:

```yaml
rule_files:
  - /etc/prometheus/alerts.yml
```

The alert configuration defines two rule groups:

- `campus-availability`
- `campus-performance`

Both groups evaluate every 15 seconds.

### 9.1 CampusServiceDown

```yaml
- alert: CampusServiceDown
  expr: up == 0
  for: 2m
  labels:
    severity: critical
  annotations:
    summary: "Campus monitoring target is down"
    description: "Prometheus cannot scrape {{ $labels.job }} at {{ $labels.instance }}."
```

This alert detects targets that Prometheus cannot scrape.

The alert becomes firing if the condition remains true for two minutes.

Severity: `critical`.

### 9.2 CampusPostgresDown

```yaml
- alert: CampusPostgresDown
  expr: pg_up == 0
  for: 2m
  labels:
    severity: critical
  annotations:
    summary: "Campus PostgreSQL is unavailable"
    description: "The PostgreSQL exporter cannot connect to the database."
```

This alert detects when the PostgreSQL exporter cannot connect to the database.

It remains pending for two minutes before firing.

Severity: `critical`.

### 9.3 CampusHighGateway5xxRate

The rule calculates the proportion of HTTP 5xx responses over the last five minutes.

```promql
(
  sum(rate(campus_gateway_http_requests_total{status=~"5.."}[5m]))
  /
  clamp_min(
    sum(rate(campus_gateway_http_requests_total[5m])),
    0.001
  )
) > 0.05
and
sum(rate(campus_gateway_http_requests_total[5m])) > 0.1
```

Conditions:

- The 5xx error rate must exceed 5%.
- Total request rate must exceed 0.1 requests per second.
- The condition must remain true for two minutes.

Severity: `warning`.

The minimum traffic condition helps avoid triggering an alert based on a very small amount of traffic.

### 9.4 CampusHighGatewayLatency

```promql
histogram_quantile(
  0.95,
  sum by (le) (
    rate(campus_gateway_http_request_duration_seconds_bucket[5m])
  )
) > 1
```

This alert detects when gateway p95 latency exceeds one second.

Conditions:

- p95 latency is greater than one second.
- The condition remains true for two minutes.

Severity: `warning`.

### 9.5 Alert summary

| Alert | Condition | Pending duration | Severity |
|---|---|---|---|
| CampusServiceDown | `up == 0` | 2 minutes | Critical |
| CampusPostgresDown | `pg_up == 0` | 2 minutes | Critical |
| CampusHighGateway5xxRate | 5xx rate above 5%, with sufficient traffic | 2 minutes | Warning |
| CampusHighGatewayLatency | p95 above 1 second | 2 minutes | Warning |

**Alerting distinction:** These files define Prometheus alerting rules. They do not, by themselves, configure notification delivery. Alertmanager configuration and notification receivers are separate.

---

## 10. Grafana Configuration

Grafana visualizes Prometheus metrics using dashboards and panels.

### 10.1 Prometheus datasource provisioning

The datasource configuration is:

```yaml
apiVersion: 1

datasources:
  - name: Prometheus
    uid: prometheus
    type: prometheus
    access: proxy
    url: http://prometheus:9090
    isDefault: true
    editable: true
```

Explanation:

| Property | Meaning |
|---|---|
| `apiVersion` | Datasource provisioning format version |
| `name` | Datasource display name |
| `uid` | Unique datasource identifier |
| `type` | Prometheus datasource |
| `access` | Grafana connects through its server |
| `url` | Prometheus service address |
| `isDefault` | Makes Prometheus the default datasource |
| `editable` | Allows editing in Grafana |

The datasource UID is especially important:

```yaml
uid: prometheus
```

The dashboard uses the same UID. If these values do not match, Grafana may report that the datasource cannot be found.

### 10.2 Dashboard provisioning

The dashboard provider configuration is:

```yaml
apiVersion: 1

providers:
  - name: Campus
    orgId: 1
    folder: Campus
    type: file
    disableDeletion: false
    editable: true
    options:
      path: /etc/grafana/dashboards
      foldersFromFilesStructure: false
```

Explanation:

| Property | Meaning |
|---|---|
| `name` | Dashboard provider name |
| `orgId` | Grafana organization |
| `folder` | Destination folder |
| `type` | File-based provisioning |
| `disableDeletion` | Allows provisioned dashboards to be deleted |
| `editable` | Allows dashboard editing |
| `path` | Directory containing dashboard JSON files |
| `foldersFromFilesStructure` | Does not create folders based on subdirectories |

Grafana reads dashboard JSON files from:

```text
/etc/grafana/dashboards
```

The Campus dashboard is loaded through this provisioning mechanism.

### 10.3 Docker Compose integration

The monitoring deployment uses Docker Compose to run the monitoring components.

The configuration provided identifies:

- Prometheus.
- Grafana.
- PostgreSQL exporter.
- Nginx exporter.
- cAdvisor.
- A monitoring profile.
- Persistent Prometheus and Grafana data volumes.
- A shared application network.

The Grafana provisioning directory and dashboard directory are mounted into their corresponding Grafana paths. Prometheus configuration and alert rules are also mounted into the Prometheus container.

The configured local access addresses are:

| Component | Address |
|---|---|
| Prometheus | `http://127.0.0.1:9090` |
| Grafana | `http://127.0.0.1:3001` |

The Prometheus data volume preserves stored monitoring data, while the Grafana data volume preserves Grafana's persistent data.

The Compose configuration also specifies 15-day Prometheus metric retention.

---

## 11. Campus Overview Dashboard

The dashboard is named:

**Campus - Observability Overview**

Its UID is:

```text
campus-overview
```

Dashboard settings:

| Setting | Value |
|---|---|
| Title | Campus - Observability Overview |
| UID | `campus-overview` |
| Refresh interval | 15 seconds |
| Default time range | Last 1 hour |
| Timezone | Browser |
| Datasource | Prometheus |

The dashboard contains 27 panels organized into six monitoring areas.

### 11.1 Service Health

This section contains six status panels:

| Panel | Metric |
|---|---|
| PostgreSQL | `min(pg_up)` |
| API Gateway | `min(up{job="api-gateway"})` |
| Identity | `min(up{job="identity"})` |
| Housing | `min(up{job="housing"})` |
| Nginx | `min(up{job="nginx"})` |
| cAdvisor | `min(up{job="cadvisor"})` |

The panels use status mappings:

- `1` = UP
- `0` = DOWN
- Null or NaN = NO DATA

### 11.2 Gateway Traffic

This section contains five panels:

| Panel | Purpose |
|---|---|
| Requests / sec | Current gateway request rate |
| 5xx Error Rate | Proportion of server errors |
| p95 Latency | 95th-percentile request latency |
| Requests In Flight | Number of active requests |
| Latency Percentiles | p50, p95, and p99 latency |
| Requests by Status Code | Request rate grouped by HTTP status |

### 11.3 PostgreSQL

This section contains four panels:

1. Active Connections
2. Longest Transaction
3. Deadlocks / sec
4. Database Size

The queries exclude system databases and templates where appropriate.

### 11.4 Containers

This section contains four panels:

1. CPU Usage (cores)
2. Memory Working Set
3. Network Received
4. Network Transmitted

These panels group measurements by container name.

### 11.5 Go Runtime

This section contains two panels:

1. Goroutines
2. Heap In Use

The queries group values by Prometheus job, allowing different Go-based processes to be compared.

### 11.6 Dashboard organization

| Section | Number of panels |
|---|---:|
| Service Health | 6 |
| Gateway Traffic | 6 |
| PostgreSQL | 4 |
| Containers | 4 |
| Go Runtime | 2 |
| Section headers | 5 |
| **Total** | **27** |

---

## 12. Useful PromQL Queries

These queries are useful when investigating the monitoring system directly in Prometheus or Grafana.

### Service availability

```promql
up
```

### PostgreSQL availability

```promql
pg_up
```

### API Gateway request rate

```promql
sum(rate(campus_gateway_http_requests_total[5m]))
```

### API Gateway 5xx rate

```promql
sum(rate(campus_gateway_http_requests_total{status=~"5.."}[5m]))
/
clamp_min(
  sum(rate(campus_gateway_http_requests_total[5m])),
  1e-9
)
```

### Go goroutines

```promql
sum by (job) (go_goroutines)
```

### Go heap memory

```promql
sum by (job) (go_memstats_heap_inuse_bytes)
```

### Container memory

```promql
sum by (name) (
  container_memory_working_set_bytes{
    image!="",
    name!=""
  }
)
```

### PostgreSQL active connections

```promql
sum by (datname) (
  pg_stat_database_numbackends{
    datname!~"template0|template1|postgres"
  }
)
```

---

## 13. How to Run the Monitoring Stack

The Compose configuration uses a monitoring profile.

To inspect available services:

```bash
docker compose -f infra/compose/docker-compose.yml --profile all config --services
```

To start the monitoring stack with the other required application services:

```bash
docker compose -f infra/compose/docker-compose.yml --profile all up -d
```

To inspect running containers:

```bash
docker compose -f infra/compose/docker-compose.yml --profile all ps
```

To inspect Prometheus logs:

```bash
docker compose -f infra/compose/docker-compose.yml logs -f prometheus
```

To inspect Grafana logs:

```bash
docker compose -f infra/compose/docker-compose.yml logs -f grafana
```

To restart Prometheus:

```bash
docker compose -f infra/compose/docker-compose.yml restart prometheus
```

To restart Grafana:

```bash
docker compose -f infra/compose/docker-compose.yml restart grafana
```

---

## 14. Troubleshooting

### 14.1 Prometheus target is DOWN

Open Prometheus:

```text
http://127.0.0.1:9090/targets
```

Check the target's state and last scrape error.

Possible causes:

- The service is not running.
- The target hostname is incorrect.
- Prometheus cannot reach the target over the Docker network.
- The metrics endpoint is unavailable.
- The container is listening on a different port.

### 14.2 Grafana cannot find the Prometheus datasource

Check the datasource provisioning file.

The datasource UID must be:

```yaml
uid: prometheus
```

The dashboard must reference the same UID.

Also verify the URL:

```yaml
url: http://prometheus:9090
```

The URL uses the Prometheus Docker service name, so Grafana must be able to resolve and reach that service.

### 14.3 Dashboard does not appear

Check the dashboard provider:

```yaml
path: /etc/grafana/dashboards
```

Verify that the dashboard JSON file is mounted in that directory.

Inspect Grafana logs for JSON parsing or provisioning errors.

### 14.4 PostgreSQL is DOWN

Check both metrics:

```promql
up{job="postgres"}
```

```promql
pg_up
```

Interpretation:

| `up` | `pg_up` | Interpretation |
|---:|---:|---|
| 1 | 1 | Exporter is reachable and PostgreSQL connection works |
| 1 | 0 | Exporter is reachable, but database connection fails |
| 0 | No sample | Prometheus cannot scrape the exporter |

### 14.5 Dashboard panel shows NO DATA

Possible causes:

- The service is not exposing the metric.
- The metric name is incorrect.
- The query filters out all available series.
- The selected time range contains no samples.
- Prometheus cannot scrape the service.
- The metric has not been generated yet.

Start by checking whether the metric exists in Prometheus before changing the Grafana panel.

---

## 15. Important Monitoring Concepts

### Counter

A counter increases over time and normally resets when the process restarts.

Example:

```text
campus_gateway_http_requests_total
```

Use `rate()` or `increase()` to analyze counters.

### Gauge

A gauge represents a value that can increase or decrease.

Examples:

```text
go_goroutines
container_memory_working_set_bytes
```

### Histogram

A histogram records observations in buckets, allowing latency distributions and percentiles to be calculated.

Example:

```text
campus_gateway_http_request_duration_seconds_bucket
```

### PromQL

PromQL is Prometheus's query language. Grafana uses PromQL to retrieve and transform metric data for dashboard panels.

### Exporter

An exporter makes metrics from an external system available in a format Prometheus can scrape.

Examples in Campus:

- PostgreSQL exporter.
- Nginx exporter.
- cAdvisor for container metrics.

---

## 16. Conclusion

The Campus observability setup combines Prometheus and Grafana to provide centralized monitoring.

Prometheus collects application, database, exporter, and container metrics every 15 seconds. It also evaluates availability and performance alerting rules.

Grafana uses a provisioned Prometheus datasource and file-based dashboard provisioning to display the Campus Overview dashboard.

The resulting monitoring setup provides visibility into:

- API Gateway traffic, error rates, and latency.
- Identity and Housing availability and Go runtime behavior.
- PostgreSQL connections, transactions, deadlocks, and database size.
- Container CPU, memory, and network usage.
- Nginx exporter and cAdvisor availability.
- Prometheus target health and alert conditions.

This gives the Campus project a centralized way to observe service health, investigate performance problems, and monitor infrastructure resources.