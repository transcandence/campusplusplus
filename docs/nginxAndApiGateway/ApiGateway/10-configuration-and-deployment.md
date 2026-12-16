# 10. Configuration and deployment

## 10.1 Where configuration comes from

```mermaid
flowchart LR
    subgraph FILES["Files in the image (/app/config)"]
        R["routes.yaml"]
        PR["public_routes.yaml"]
    end
    subgraph ENV["Environment (.env.docker + compose)"]
        E["PORT · IDENTITY_URL<br/>ROUTES_CONFIG_PATH · PUBLIC_ROUTES_CONFIG_PATH<br/>PARTNER_*"]
    end
    subgraph SEC["Docker secrets (/run/secrets)"]
        S1["jwt_public_key"]
        S2["internal_api_token"]
    end
    R --> L["config.Load()"]
    PR --> L
    E --> L
    S1 -->|"JWT_PUBLIC_KEY_PATH"| L
    S2 -->|"INTERNAL_API_TOKEN_PATH"| L
    L --> CFG["*Config"]
```

`config.Load()` first tries `godotenv.Load("../../.env")` (for local runs, errors ignored), then reads the environment.

## 10.2 Environment variables

| Variable | Default | Required | Meaning |
|---|---|---|---|
| `PORT` | `:8080` | | Listen address; a missing `:` is added |
| `IDENTITY_URL` | | ✅ | Base URL for the partner keyset call (`http://identity:8080/`) |
| `JWT_PUBLIC_KEY_PATH` | | ✅ | PEM file with Identity's RSA public key |
| `INTERNAL_API_TOKEN` or `INTERNAL_API_TOKEN_PATH` | | ✅ | Token for internal calls to Identity, at least 32 bytes |
| `ROUTES_CONFIG_PATH` | `/config/routes.yaml` | | Route table |
| `PUBLIC_ROUTES_CONFIG_PATH` | `/config/public_routes.yaml` | | Routes without JWT |
| `PARTNER_RATE_LIMIT_PER_MIN` | `60` | | Per-key limit |
| `PARTNER_KEY_MAX_LEN` | `128` | | Must be > 0 |
| `PARTNER_KEYSET_REFRESH` | `10s` | | Must be > 0 |
| `PARTNER_KEYSET_TIMEOUT` | `2s` | | |
| `PARTNER_KEYSET_MAX_STALENESS` | `5m` | | Must be ≥ refresh |

For secrets, `platform/go/config.GetenvSecret` reads `NAME` first, and only if it's empty reads the file at `NAME_PATH`.

In compose (`.env.docker` + `docker-compose.yml`):

```yaml
api-gateway:
  env_file: ../../api-gateway/.env.docker
  environment:
    JWT_PUBLIC_KEY_PATH: /run/secrets/jwt_public_key
    INTERNAL_API_TOKEN_PATH: /run/secrets/internal_api_token
  secrets: [jwt_public_key, internal_api_token]
```

`.env.docker` sets `ROUTES_CONFIG_PATH=/app/config/routes.yaml` and `PUBLIC_ROUTES_CONFIG_PATH=/app/config/public_routes.yaml`, matching where the Dockerfile copies them.

## 10.3 Startup

```mermaid
flowchart TD
    S(["main()"]) --> C["config.Load()"]
    C -->|"error"| F["log.Fatalf · exit 1"]
    C --> K["auth.LoadPublicKey"]
    K -->|"error"| F
    K --> P["proxy.NewProxy(routes)<br/>parse upstreams · sort · breakers"]
    P -->|"error"| F
    P --> CTX["appCtx, appCancel"]
    CTX --> KS["Snapshot + Poller<br/>go poller.Run(appCtx)"]
    KS --> MW["build middleware chain"]
    MW --> MUX["ServeMux: /livez · /metrics · /"]
    MUX --> SRV["http.Server{timeouts}"]
    SRV --> L["go ListenAndServe()"]
    L --> W["wait for SIGINT / SIGTERM"]
```

Any configuration problem stops the gateway **before** it accepts traffic. A half-configured gateway never serves requests.

Note: the server starts listening right away, while the poller's first fetch is still running. Partner requests in that window get `503 upstream_unavailable` ("starting up"), not a wrong answer.

## 10.4 Graceful shutdown

```mermaid
sequenceDiagram
    participant D as Docker
    participant M as main
    participant P as Poller
    participant S as http.Server

    D->>M: SIGTERM
    M->>M: log "Shutting down API Gateway..."
    M->>P: appCancel()
    P-->>M: Run returns
    M->>S: Shutdown(ctx, 15 s)
    S->>S: stop accepting, finish in-flight requests
    alt finished in time
        S-->>M: nil
    else 15 s passed
        S-->>M: error
        M->>S: Close() (force)
    end
    M->>M: log "API Gateway stopped"
```

In-flight requests get up to 15 seconds to finish. Docker's default stop timeout is 10 seconds, so a request still running after 10 s would be killed by Docker first.

## 10.5 Docker image

`api-gateway/Dockerfile`, built from the repo root because it needs `platform/go`:

```mermaid
flowchart LR
    subgraph B["builder · golang:1.26.12-alpine"]
        B1["copy go.mod files<br/>go mod download (cached layer)"]
        B2["copy platform/go + api-gateway"]
        B3["go build -trimpath -ldflags='-s -w'<br/>CGO_ENABLED=0"]
        B1 --> B2 --> B3
    end
    subgraph R["runtime · alpine:3.22"]
        R1["user app (non-root)"]
        R2["/app/api_gateway"]
        R3["/app/config/*.yaml"]
    end
    B3 -->|"binary"| R2
    B2 -->|"config/"| R3
```

| Choice | Why |
|---|---|
| Multi-stage | The final image has no Go toolchain or source code |
| `go.mod` copied first | Dependency download is cached until `go.mod` changes |
| `CGO_ENABLED=0` | Static binary, runs on plain Alpine |
| `-trimpath -ldflags="-s -w"` | Smaller binary, no local paths inside |
| `GOWORK=off`, `GOTOOLCHAIN=local` | Reproducible build, no surprise toolchain download |
| `USER app` | Not running as root |

Because `routes.yaml` and `public_routes.yaml` are **copied into the image**, changing a route needs a rebuild:

```bash
docker compose -f infra/compose/docker-compose.yml up -d --build api-gateway
```

## 10.6 In docker compose

```mermaid
flowchart TD
    ID["identity · healthy"] --> GW["api-gateway"]
    HS["housing · healthy"] --> GW
    GW -->|"healthy"| NG["nginx"]
```

| Setting | Value |
|---|---|
| Profiles | `gateway`, `identity`, `all` |
| `depends_on` | identity and housing must be **healthy** first |
| Healthcheck | `wget http://127.0.0.1:8080/livez` every 10 s, 5 retries, 10 s start period |
| Port | not published; reachable only through nginx on `app_net` |
| Restart | `unless-stopped` |

nginx waits for the gateway to be healthy, so the whole chain starts in order: database → services → gateway → nginx.

## 10.7 Running locally (outside Docker)

The gateway is meant to run in compose, where `identity:8080` and `housing:8080` resolve. To run it on your machine:

```bash
cd api-gateway
cp .env.example .env              # then edit IDENTITY_URL, JWT_PUBLIC_KEY_PATH, token
go run ./cmd/server
```

The upstream hostnames in `config/routes.yaml` won't resolve outside Docker unless you point them at `localhost` ports in a local copy of the file.
