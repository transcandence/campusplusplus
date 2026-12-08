# Health Checks and Status Page Work So Far

I used this branch to make the app's health signals clearer and to connect them
to the existing Compose setup. This note is a record of what is implemented in
the branch so far; it is not the overall module plan.

## Health endpoints

I put the common HTTP probe behavior in `platform/go/health`. It uses Go's
standard library, so the shared package does not depend on Gin or pgx. Both
identity and housing pass their existing database pool into the shared
readiness handler.

- **`/livez`** is process-only. It returns `200` with `{"status":"ok"}` and
  does not call Postgres.
- **`/readyz`** pings Postgres with a 1.5-second request timeout. It returns
  `200` when the database responds, or `503` with a minimal
  `{"status":"degraded","database":"unavailable"}` response when it does
  not. The database error itself is not exposed.
- **`/healthz`** remains an alias for `/livez` on identity and housing. Housing's
  existing contract endpoint, `/housing/healthz`, is still registered as before.

The health routes are registered separately from the generated business API
routes. That keeps the probes independent of the user-status middleware added
to the authenticated API routes when I merged `dev`.

## Gateway behavior

The gateway has local `/livez` and `/healthz` endpoints. I deliberately did not
add a gateway `/readyz`: the status page can check identity and housing
readiness directly, and a gateway aggregate would duplicate that information.
The local health handlers are registered on the HTTP mux ahead of the proxy
catch-all, so they don't depend on a working upstream or gateway JWT. After the
merge, the proxy routes are declarative in `api-gateway/config/routes.yaml` and
the rate limiter wraps the proxy; the local health handlers stay outside both.

## Circuit-breaker coordination

A peer is implementing the gateway circuit breaker. We agreed that its
upstream health checks should call identity and housing directly, using the
Compose service names—not route through the gateway or through the breaker
itself.

- If a service's `/livez` cannot be reached, its process is stopped or
  unreachable.
- If `/livez` returns `200` but `/readyz` returns `503`, the process is alive
  but its database is unavailable.
- Successful direct probes can be used by the breaker to test recovery. These
  health probes should not be counted as ordinary failed API requests.

I chose Uptime Kuma as the separate status-page monitor: it can show each
service directly, while the breaker protects requests passing through the
gateway. The Uptime Kuma service has not been added to Compose in the changes
recorded here. The gateway itself has no aggregate readiness endpoint.

## Compose health behavior

I restored and merged the Compose health changes with the additions from `dev`:

- Gateway and housing use `/livez` healthchecks and `restart: unless-stopped`.
- Frontend checks its existing `/` page; its 60-second `start_period` gives the
  Next.js development server time to compile. It also restarts unless stopped.
- Gateway waits for identity and housing to report healthy. Housing waits for
  its migration and identity. Nginx waits for the gateway to be healthy.
- I kept the merged `housing-seed` service and the `frontend`/`all` profiles.
- I restored the original cAdvisor mount at `/var/lib/docker/`.

These Compose healthchecks and dependency conditions describe container health
and initial startup order. They do not automatically stop gateway traffic if a
dependency fails later; that's the circuit breaker's job. Uptime Kuma is kept
as a separate service-status view and is not part of these Compose changes yet.

## Validation and an integration note

The Go test suites for `platform/go`, identity, housing, and the gateway passed.
`docker compose config -q` also passed for the Compose configuration. I have not
recorded a live outage-and-recovery run here.

One issue remains in the merged Postgres initialization SQL:
`infra/compose/initdb/01-databases.sql` contains
`'${POSTGRES_EXPORTER_PASSWORD}'`. PostgreSQL runs that file through `psql`; it
does not expand the shell variable inside the SQL string. So this line should
not be taken as proof that the exporter password is correctly provisioned.
