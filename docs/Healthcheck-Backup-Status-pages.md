# Health Checks and Status Page Work

This document records the health endpoint and status page implementation in this
branch.

## Health endpoints

The shared HTTP probe behavior lives in `platform/go/health`. It uses Go's
standard library, so the package does not depend on Gin or pgx. Identity and
housing pass their existing database pool into the shared readiness handler.

- **`/livez`** is process-only. It returns `200` with `{"status":"ok"}` and does
  not call Postgres.
- **`/readyz`** pings Postgres with a 1.5-second request timeout. It returns
  `200` when the database responds, or `503` with a minimal
  `{"status":"degraded","database":"unavailable"}` response when it does not.
  The database error itself is not exposed.
- **`/healthz`** remains an alias for `/livez` on identity and housing. Housing's
  existing contract endpoint, `/housing/healthz`, is unchanged.

The health routes are registered separately from the generated business API
routes. That keeps the probes independent of the user-status middleware on the
authenticated API routes.

## Gateway behavior

The gateway has local `/livez` and `/healthz` endpoints. It does not have a
`/readyz` endpoint; the status page checks identity and housing readiness
directly.

The local health handlers are registered on the HTTP mux ahead of the proxy
catch-all. They do not require a working upstream or a gateway JWT.

## Compose health behavior

- Gateway and housing use `/livez` healthchecks and `restart: unless-stopped`.
- Frontend checks its existing `/` page. Its 60-second `start_period` gives the
  Next.js development server time to compile. It also restarts unless stopped.
- Gateway waits for identity and housing to report healthy.
- Housing waits for its migration and identity.
- Nginx waits for the gateway to be healthy.

These healthchecks and dependency conditions describe container health and
initial startup order. They do not stop gateway traffic when a dependency fails
later.

## Gatus status page

The status page is Gatus, configured entirely from YAML. It needs no admin
account or provisioning container.

The Compose file has one `gatus` service:

- `ghcr.io/twin/gatus:v5.38.0` on `127.0.0.1:3002` (container port `8080`).
- `infra/compose/gatus/config.yaml` is mounted read-only at
  `/config/config.yaml`.
- History is stored in SQLite at `/data/data.db` inside the `gatus_data` volume.
- The dashboard is at `http://localhost:3002/`.

The config checks:

- Identity readiness: `http://identity:8080/readyz`
- Housing readiness: `http://housing:8080/readyz`
- API Gateway liveness: `http://api-gateway:8080/livez`
- Frontend: `http://frontend:3000/`

Readiness checks assert HTTP `200`, `[BODY].status == ok`,
`[BODY].database == ok`, and a response time under 1500 ms. Gatus also exposes
`/metrics` because `metrics: true` is set in the config.

To change the monitored services, edit `config.yaml` and restart Gatus.

To bring up the full stack, use the `all` profile:

```sh
docker compose -f infra/compose/docker-compose.yml --profile all up -d --build
```

## Verification

The direct endpoints return `200` on a running stack:

```text
identity /readyz  -> 200
housing /readyz   -> 200
gateway /livez    -> 200
frontend /        -> 200
```

Gatus reports all four checks as successful:

```text
Identity readiness: success=true status=200
Housing readiness: success=true status=200
API Gateway liveness: success=true status=200
Frontend: success=true status=200
```

The dashboard returns `200`, and the status API is available at
`http://localhost:3002/api/v1/endpoints/statuses`.
