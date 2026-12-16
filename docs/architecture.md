![[./attachements/architecture.png]]

# System design: Campus++ housing platform

One Docker Compose deployment on one private network (`app_net`). Only Nginx is reachable from outside.

> [!info] Checked against the code. Picture errors are noted at the end of each part.

## Programs

### Nginx

The front door.

- Secure HTTPS on `443`; `80` redirects to it
- Sends pages to the frontend and `/api/...` calls to the gateway
- Limits partner calls per computer
- Reports website numbers for monitoring internally

### Frontend

Next.js 16 / React 19. Serves the pages.

- Compose runs the development server (`pnpm dev`), not a production build
- Holds the login token in page memory
- Refreshes it from the cookie on `401`

### API gateway

Go. Every back-end call passes here.

- Routes by config
- Checks login tokens and partner keys
- Removes caller-sent identity headers and writes its own
- Limits calls
- Stops calling a service for 30 seconds after 5 failures
- Keeps a saved copy of partner keys

### Identity

Go/Gin + direct-call server.

- Owns accounts, roles, campuses, sessions, email confirmation, and partner companies/keys/operators
- Alone holds the token-signing secret key
- Sends confirmation email (SMTP)

### Housing

Go/Gin.

- Owns rooms, stays, cleaning requests/shifts/tasks and assignments
- Runs the daily cleaning plan (background task in-process)
- Checks tokens with the public key
- Asks identity directly for user data

### PostgreSQL 17

- One container, two databases: `campus_identity` and `campus_housing`
- Each has its own login that opens only its own database
- Each service owns its tables and migrations

### Monitoring

- **Prometheus** scrapes all services and helpers every 15 s, and alerts on down targets, postgres down, and gateway errors/latency
- **Grafana** only charts Prometheus data
- **Gatus** checks health every 60 s
- **A backup program** saves both databases

### Shared code and contracts

- `platform/go/` does token/password work, web checks, error format and health checks
- Addresses are written first in OpenAPI files (`services/*/contracts/`); server code and TypeScript types are generated

## Ports

**Outside**

- Nginx: `80` / `443`
- Postgres: `${POSTGRES_PORT}` (`5432` in the example)

**This machine only**

- Prometheus: `9090`
- Grafana: `3001`
- Gatus: `3002`
- Mailpit (dev): `1025` / `8025`

**Private network only**

- Gateway, identity, housing: `8080`
- Direct calls: `9090`
- Frontend: `3000`

## Data

**Identity tables:** users, campuses, sessions, email confirmations, partner companies/keys/operators, outbox.

**Housing tables:** residences, buildings, floors, rooms, stays, cleaning requests/shifts/tasks, assignments.

Housing stores user numbers only. User facts come from identity by direct call.

Only hashes are stored for secrets:

- Passwords: bcrypt
- Refresh tokens: SHA-256 (`sessions.token_hash`), grouped in families
- Partner keys: SHA-256

## Addresses

- The gateway removes `/api/v1` for identity/housing addresses (inside: `/identity/...`, `/housing/...`)
- Partner addresses keep the full path
- Addresses containing `internal` are refused at the gateway (`404`)
- All errors use one format: status, title, code, detail

### No login token

Defined in `config/public_routes.yaml`.

- `POST /api/v1/identity/auth/register`
- `POST /api/v1/identity/auth/login`
- `POST /api/v1/identity/auth/refresh` (still needs the cookie)
- `POST /api/v1/identity/auth/logout` (still needs the cookie)
- `POST /api/v1/identity/auth/verify-email`
- `POST /api/v1/identity/auth/resend-verification`
- `GET /api/v1/housing/healthz`

> [!note] Gateway `GET /healthz` goes to identity, but via Nginx it reaches the frontend instead.

### Login token required

- **Identity**
    - `logout-all`
    - `GET` / `PUT .../me`
    - `GET .../sessions`
    - `DELETE .../sessions/{id}`
    - Admin `.../users` CRUD
- **Housing**
    - Stays: `.../stays`, `check-in/out`, `cancel`, `me/stay`, `users/lookup`
    - Cleaning: `cleaning-requests`, `me/shifts`, `shifts`, `assign/unassign`, `cleaning-tasks`, `start/complete/skip`
    - Rooms: `residences`, `dorm-units`
    - Dev only: `POST .../dev/run-scheduler`

### Partner key only

- **Identity**
    - `GET` / `POST /api/v1/partner/operators`
    - `PUT` / `DELETE .../operators/{id}`
- **Housing**
    - `GET /api/v1/partner/shifts`

### Private network only

- Key-list download
- Direct calls on `identity:9090`
- `/livez` (no database check), `/readyz` (checks the database) and `/metrics`, per service

## Security

### Login tokens (checked twice)

1. Identity signs tokens (RS256, private key, 10 min default) containing user/session/campus/role.
2. The gateway checks the signature, deletes caller `X-User-...` headers, writes its own, and forwards the token.
3. The service checks the token again, ignores those headers, and refuses suspended/deleted accounts.

Role rules live in services.

### Refresh cookie

- Long-lived random token in an HttpOnly cookie; only the hash is stored
- Each use settles the old session and writes a new one in the same family
- Reusing a settled token cancels the family
- Login caps sessions per user
- Background tasks delete expired sessions/accounts

### Partner keys

1. The gateway downloads active key hashes from identity every 10 s (default), by direct call with a private header (`X-Internal-Api-Token`, 32+ chars) and a version marker (`304` if unchanged).
2. On a partner call, it strips the key and caller `X-Partner-...` / `X-Internal-...` headers.
3. It checks the hash locally and adds company/campus/key headers.
4. Services trust those headers (`401` if absent), scope queries to that company, and never see the key.

> [!warning] Until the first download, or when the copy is over 5 min old, partner calls get `503`.

### Direct calls

- Housing sends a shared secret in metadata; identity compares it in constant time
- Not encrypted; private network only

### Rate limits

- **Nginx:** per computer, on partner paths
- **Gateway:** per user (100, refill 10/s, public exempt) and per partner key (60/min default)
- **Identity:** per computer, on login addresses

## Flows

### User call

1. Browser hits Nginx: pages go to the frontend, `/api/...` to the gateway.
2. Gateway runs measuring, partner check (skipped here), token check (skipped if public) and per-user limit (skipped if public), then forwards.
3. Service re-checks token/status.
4. Handler, then service, then database.

### Partner call

Same as a user call, except the key is checked locally and the call is forwarded to identity or housing, scoped to the company in the added headers.

An empty key download is ignored once before acceptance.

### Housing to identity

Defined in `services/identity/contracts/proto/identity/v1/internal.proto`:

- `GetUser`
- `LookupUserByEmail`
- `CountActiveHousekeeperOperators`
- `ListActiveHousekeeperSupervisors`

Details:

- 2 s timeout by default
- Codes are mapped to housing errors
- Token interceptor on the client; recover/request-id/auth on the server
- The request number is passed through, so one call logs in both programs

## Operations

### When parts break

- **A service keeps failing:** the gateway pauses it for 30 s after 5 failures, then probes with one call
- **Identity is down:** housing status checks fail with `503`; partner calls fail at the key check
- **Startup:** migrations run before services start
- **Data loss:** backups, with restore steps in `docs/disaster-recovery.md`
- **Health:** `/livez` = program up, `/readyz` = program plus database up

### Watching

- **Prometheus** scrapes every 15 s: services, nginx/postgres exporters, cAdvisor
- **Alerts:** target down 2 min, postgres down, gateway errors over 5%, p95 latency over 1 s
- **Grafana:** one provisioned dashboard, no anonymous login
- **Gatus:** status page
- **Logs:** JSON lines keyed by the request number

### Size limits today

- One container per program, on one machine
- One PostgreSQL
- Limits and the key copy live in gateway memory, so a second gateway would have its own
- All settings/secrets come from env files and Docker secrets

## Choices made

- **REST outside, direct typed calls inside:** simple for browsers, checked for programs
- **One database per service on one server:** no cross-reads, simple backups
- **Token checked twice:** no trust in headers
- **Partner keys checked from a local copy:** fast under attack, but a cancelled key works until the next download, and a stale copy blocks all
- **Short access token + rotating refresh cookie:** leaks expire fast, reuse kills the family
- **Cleaning plan inside housing:** simple, shares housing's restart cycle

## Picture vs code

- There is no `POST partner-keys/introspect`; the gateway downloads the key list by direct `GET`
- `GetStudent` is really `GetUser`
- Two counting calls are missing from the picture
- The gateway limit is per user/key, not per campus
- Not drawn: migrations, `seed` / `partner-company` programs, email/Mailpit, Gatus, backups

> [!todo]
> 
> - Real frontend build (`NEXT_PUBLIC_API_URL` is unset in Compose; the fallback `http://localhost:8080` bypasses Nginx)
> - External `/healthz`
> - Unencrypted internal calls outside local dev

---

![[./attachements/service_pipeline.png]]

# Inside one service

Both services have the same shape. `cmd/server` loads config, opens the database, builds readers, services and handlers, then serves. `migrate` and `seed` are separate programs in the same image.

## Layers

### 1. Before-handler checks (middleware)

- **Identity:** crash recovery, access log, request number, allowed websites (CORS), 1 MiB body limit, measuring, per-computer login limits
- **Housing:** crash recovery, log, request number (passed to identity calls), CORS, measuring. No body or login limits

### 2. Generated routing + per-address checks

Generated code marks login-required calls. Only marked calls run these checks; unmarked calls skip all of them.

- **Token check:** uses the public key; saves user/session/campus/role/worker role
- **Status check:** refuses suspended/deleted accounts. Identity reads its own DB, housing asks identity
- **Internal-token check:** for the key-list address only

### 3. Handler

- Reads and checks input
- Calls the service
- Returns errors in the standard format (Problem Details)
- Sets cookies/headers

### 4. Service

- Business rules: who may do what, status, sessions/tokens, cleaning
- Uses repository interfaces only

### 5. Repository

- All SQL, for that service's database only
- Multi-table writes happen in one transaction
- Database errors become named errors

### 6. Database

- **Identity:** users, sessions, campuses, confirmations, partner tables, outbox
- **Housing:** residences/rooms, stays, cleaning requests/shifts/tasks, assignments

## Health and metrics

Added by `cmd/server` before the generated routes:

- `/livez` (alias `/healthz`): no DB check
- `/readyz`: DB check
- `/metrics`

Housing also answers `GET /housing/healthz` with no login check.

## Same and different

- **Same in both:** the layers above, `platform/go/` helpers, errors
- **Identity only:** signs tokens (10 min default), refresh families, email, key-list endpoint, answers direct calls
- **Housing only:** client for direct calls (services + status check), cleaning plan background task, partner shifts handler with no per-address checks (reads company headers itself)

## Login, step by step

`POST /api/v1/identity/auth/login`

1. **Gateway.** The request comes in through Nginx. The route is public, so token/limit checks are skipped. `/api/v1` is removed and the request is forwarded to identity.
2. **Middleware.** Before-handler checks run (login limit 10/min default). Per-address checks do nothing, since login needs no token.
3. **Handler.** Binds JSON, requires email/password, applies the per-email failure limit (10 in 15 min, then `429`) and records caller IP/browser.
4. **Service.**
    - Finds the user by email (dummy bcrypt check if unknown, so timing hides account existence)
    - Checks the bcrypt password
    - Refuses suspended/unconfirmed accounts (`403`)
    - Creates a random refresh token and stores only its SHA-256 hash, as a session in a new family
    - Caps sessions (`CreateWithLimit`)
5. **Response.** The service signs an RS256 token (private key). The handler sets the raw refresh token as an HttpOnly cookie (path `/api/v1/identity/auth`, `SameSite=Lax`) and returns the access-token JSON. The raw token is never stored.

## Refresh, step by step

1. Hash the cookie and find the session.
2. If the token is already settled (reuse), cancel the family.
3. Otherwise, settle the old row and write a new row in the same family, in one transaction.
4. Issue a new token and cookie.

## Picture vs code

- The drawn order is wrong
- The token check is per-address, not always-on
- `/healthz` is in `cmd/server`, not the login handlers
- The internal address is `/identity/auth/login`
- The methods shown are subsets: `CreateWithLimit`, `Rotate` / `RevokeFamily`, `GetAuthState`, `GenerateOpaqueRefreshToken`

> [!todo]
> 
> - `outbox_events` is written but never read (email is sent directly by the dispatcher). Is a reader planned?
> - Housing status failures other than unavailable/misconfigured become `500`. What is the correct answer?