# Housing Service

Go + Gin service that owns student stays (occupancy), cleaning requests, shifts
and tasks, inventory reads, and the internal planning scheduler. It has no user
store of its own: every user is validated against the Identity service over
gRPC. The only service with access to the `campus_housing` database.

- **Stack:** Go, Gin, pgx, golang-migrate, oapi-codegen, RS256 JWT verification,
  gRPC client (Identity), internal scheduler
- **Ports:** HTTP `:8080` · gRPC outbound only (calls Identity's `:9090`)

## Endpoints (through the gateway, prefix `/api/v1`)

  | Method + path                                                     | Purpose                                                        |
  | ----------------------------------------------------------------- | -------------------------------------------------------------- |
  | `GET`/`POST /housing/stays`                                       | Occupancy board · assign a student to a unit (`planned`)       |
  | `POST /housing/stays/{id}/check-in` · `/check-out` · `/cancel`    | Stay lifecycle (manager checks in/out; cancel before check-in) |
  | `GET /housing/me/stay`                                            | The caller's active stay (student)                             |
  | `GET /housing/users/lookup`                                       | Identity account by email (manager/operator/supervisor)        |
  | `POST /housing/cleaning-requests`                                 | Student books a next-day unit cleaning (20:00–23:59 window)    |
  | `GET /housing/me/cleaning-requests` · `GET /housing/me/shifts`    | Student's requests · operator's shifts                         |
  | `GET /housing/shifts`                                             | Supervisor/manager shift board                                 |
  | `POST /housing/shifts/{id}/assign` · `/unassign`                  | Supervisor assigns/removes an operator                         |
  | `GET /housing/cleaning-tasks`                                     | Task list (operator/supervisor/manager)                        |
  | `POST /housing/cleaning-tasks/{id}/start` · `/complete` · `/skip` | Operator task execution                                        |
  | `GET /housing/residences` · `GET /housing/dorm-units`             | Read-only inventory                                            |
  | `GET /api/v1/partner/shifts`                                      | Partner surface — the company's shifts (`X-API-Key`)           |
  | `/healthz` `/livez` `/readyz` `/metrics`                          | Ops                                                            |

Dev only (`ENV=dev`): `POST /housing/dev/run-scheduler` runs the planner once.

## Auth model

- **Bearer:** RS256 JWT verified against Identity's public key; claims `role`,
  `worker_role`, `campus_id` decide authorization. Account suspension is
  re-checked against Identity (gRPC) on every request.
- **Campus scope:** list/read endpoints are always scoped to the campus in the
  token; a caller-supplied `campusId` filter is ignored.
- **Roles:** `student` (own stay, book cleanings), `housing_manager` (stays,
  check-in/out), `housing_operator` (check-in/out, lookups),
  `housekeeper_supervisor` (shifts, task monitor), `housekeeper_operator`
  (execute tasks).

## Cleaning window & scheduler

- Students can only book between **20:00 and 23:59** (`TIMEZONE`-local), for a
  target date set by `BOOKING_DATE_OFFSET_DAYS` (default `1` = tomorrow).
- The internal scheduler (enabled with `SCHEDULER_ENABLED=true`) plans at 07:00
  and cleans up just before the window opens. Each day is planned once; re-runs
  are safe.

## Internal surfaces

- **gRPC (calls Identity):** `GetUser`, `LookupUserByEmail`,
  `CountActiveHousekeeperOperators`, `ListActiveHousekeeperSupervisors`
  (authenticated with `INTERNAL_TOKEN`).
- **Partner shifts:** `GET /api/v1/partner/shifts` trusts the tenant headers the
  gateway injects (`X-Partner-Company-Id`, `X-Partner-Campus-Id`), never
  `X-API-Key` directly.
- Secrets by path (`make secrets`): `jwt_public_key.pem`, `internal_token`.

## Config

`services/housing/api/.env.example` (copy with `make env`). Database credentials
must match `infra/compose/.env` (`POSTGRES_HOUSING_USER`/`PASSWORD`/`PORT`).
