# Identity Service

Go + Gin service that owns authentication, accounts, sessions and the Partner
API. The only service with access to the `campus_identity` database.

- **Stack:** Go, Gin, pgx, golang-migrate, RS256 JWT, bcrypt, gRPC, oapi-codegen
- **Ports:** HTTP `:8080` · gRPC `:9090`

## Endpoints (through the gateway, prefix `/api/v1`)

  | Method + path                                                                  | Purpose                                                  |
  | ------------------------------------------------------------------------------ | -------------------------------------------------------- |
  | `POST /identity/auth/register`                                                 | Create account (pending until verified)                  |
  | `POST /identity/auth/verify-email` · `POST /identity/auth/resend-verification` | Activate account · resend code (60s cooldown, 5/day cap) |
  | `POST /identity/auth/login`                                                    | Access token + refresh cookie                            |
  | `POST /identity/auth/refresh`                                                  | Rotate refresh cookie                                    |
  | `POST /identity/auth/logout` · `POST /identity/auth/logout-all`                | Revoke current · all sessions                            |
  | `GET`/`PUT /identity/me`                                                       | Profile                                                  |
  | `GET /identity/sessions` · `DELETE /identity/sessions/{id}`                    | Session management                                       |
  | `GET`/`POST /identity/users` · `GET`/`PATCH`/`DELETE /identity/users/{id}`     | Admin user management                                    |
  | `GET`/`POST /partner/operators` · `PUT`/`DELETE /partner/operators/{id}`       | Partner roster (`X-API-Key`)                             |
  | `GET /identity/internal/partner-keys/keyset`                                   | Gateway-only snapshot of active partner keys             |
  | `/healthz` `/livez` `/readyz` `/metrics`                                       | Ops                                                      |

## Auth model

- **Access:** RS256 JWT, 10 min TTL (claims: `user_id`, `worker_role`,
  `campus_id`)
- **Refresh:** `HttpOnly` cookie, rotated on every use; max 10 active sessions
  per user
- **Passwords:** bcrypt · **Email verification required before login** (Mailpit
  in dev)
- **Rate limits** (per IP, fixed windows): login 10/min · register 5/min ·
  verify 10/min · resend 5/min
- **Roles:** `student`, `housing_manager`, `housing_operator`,
  `housekeeper_supervisor`, `housekeeper_operator`, `admin`

## Internal surfaces

- **gRPC (housing calls these):** `GetUser`, `LookupUserByEmail`,
  `CountHousekeeperOperators`, `ListHousekeeperSupervisors`
- **Gateway-only HTTP:** `GET /identity/internal/partner-keys/keyset` (guarded
  by `INTERNAL_API_TOKEN`, ≥32 bytes)
- Secrets by path (`make secrets`): JWT keypair, `internal_api_token`,
  `internal_token`

## Config

`services/identity/api/.env.example` (copy with `make env`). Database
credentials must match `infra/compose/.env`
(`POSTGRES_IDENTITY_USER`/`PASSWORD`/`PORT`).
