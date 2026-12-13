# Campus Identity + Housing — Postman collection

End-to-end collection for the **Identity** and **Housing** services, called through the API gateway.
It covers every route both services register (31 service routes + 2 health probes), including the admin
user-management surface (`/identity/users`), and it is repeatable: every run creates its own users,
stays, cleaning requests and sessions, then cleans up after itself.

---

## 1. Prerequisites

* The local stack is running (`infra/compose/docker-compose.yml`, profiles `all` or `identity,housing`).
* The gateway is reachable at **https://localhost/api/v1** with the self-signed certificate.
* Mailtrap sandbox is configured for identity SMTP and you have a Mailtrap API token/account/inbox for the Email Verification folder.
* The identity image exposes the admin user API (`/identity/users`). That code lives on the **`dev`**
  branch (`c618a81` plus the filter-validation fix `b7bb9b1`); the collection was verified against
  `campus_identity:local` built from that branch. If your checkout is on another
  branch (the repository was switched to `feat/SCRUM-149-housing-occupancy-api` during this work),
  rebuild identity from `dev` first or the five `/identity/users*` requests will 404.
* Seed accounts exist (`docker compose --profile seed run --rm identity-seed`). The seed prints the
  development passwords; the collection never stores them.

## 2. Import

**Postman**: *Import* → both files

* `postman/campus.postman_collection.json`
* `postman/campus.local.postman_environment.json`

Select the **Campus Local** environment.

**newman** (what was used to verify):

```bash
cd /home/_hippo/dev/campus

# The environment is pre-filled with the documented dev seed passwords.
npx newman run postman/campus.postman_collection.json \
  -e postman/campus.local.postman_environment.json \
  --insecure

# If your seed uses different passwords, override them instead of editing the file:
#   --env-var adminPassword="$CAMPUS_ADMIN_PASSWORD" ... (one per role)
```

`--insecure` is required because the local nginx uses a self-signed certificate. Do **not** use it
against any other environment.

## 3. What is already filled in

The environment ships with the **documented development seed passwords** for the five seeded accounts,
so it runs as imported. If your seed uses different passwords, either edit the five `*Password` values
or override them per run with `--env-var` (see §2).

Everything else is either static (`baseUrl`, `rootUrl`) or written by the run itself.

| Variable | Meaning | Fill in? |
|---|---|---|
| `baseUrl` | `https://localhost/api/v1` — the gateway prefix that is stripped before proxying | no |
| `rootUrl` | `http://localhost:8080` — used only for the gateway `/healthz` probe (nginx forwards only `/api/` to the gateway) | no |
| `adminEmail`, `studentEmail`, `managerEmail`, `supervisorEmail`, `operatorEmail` | seeded accounts | no |
| `adminPassword`, `studentPassword`, `managerPassword`, `supervisorPassword`, `operatorPassword` | seed passwords, pre-filled with the documented dev values (`identity-seed` prints the authoritative ones) | only if your seed differs |
| `mailtrapApiBaseUrl` | `https://mailtrap.io/api` | no |
| `mailtrapAccountId`, `mailtrapInboxId`, `mailtrapApiToken` | Mailtrap sandbox credentials used to fetch verification emails | set locally; pass token via `--env-var` |
| `*VerificationToken` | extracted at runtime from Mailtrap | no — leave empty |
| `campusId` | seeded Rabat campus id; overwritten by the run from `GET /housing/residences` | no |
| `*AccessToken`, `*RefreshToken` | written by the login/refresh scripts | no — leave empty |
| `*Id`, `*Email`, dates, `runSuffix` | written by the run | no — leave empty |
| `tomorrowOverride` | optional `YYYY-MM-DD`. Only needed if you run during Morocco's Ramadan clock change; the helper assumes standard UTC+1 | no |

Tokens (and the per-run password for the generated test users) stay **empty in the file**: they are
written by the *Setup*/login scripts at runtime. The five seeded passwords are the documented local
development values — replace them if your seed differs, and never commit real credentials.

## 4. Run order

Run the folders in order; newman runs the whole collection top-to-bottom.

| Folder | What happens |
|---|---|
| **Setup** | Creates a unique run suffix (e-mails, phones, password, calendar dates) and registers four students: main (female, Rabat), peer (female, Rabat), male (Rabat), remote (female, Benguerir). Also checks both health probes. |
| **Email Verification** | Fetches each run-scoped student's verification email from Mailtrap, extracts the token, and verifies the account (token + password). Required before those students can log in. |
| **Auth** | One login per role (admin, housing manager, supervisor, operator, seeded student) + the run's students. Rotates the main refresh token, opens a second session for revocation, and proves refresh-reuse detection on a throw-away session. |
| **Identity** | `/me`, profile update (all editable fields), duplicate/invalid input, e-mail change, session list + revoke, worker profiles, and the **admin user API** (list/filter/paginate, create, get, suspend, demote, promote, reactivate). |
| **Housing** | Residences/units, stay creation and all transitions, cleaning request + weekly quota, operator shifts/tasks, housekeeper assignment. |
| **Negative tests** | 401 / 403 / 400 / 404 / 409 / 422 matrices, user enumeration, idempotent logout, admin self-protection, invalid pagination/sort. |
| **Cleanup** | Logs out every session, proves no planned/active stay remains, soft-deletes every account the run created (admin-created operator + the four students) and proves they can no longer log in. |

### Repeatability rules

* E-mails and phones use a per-run suffix (`Date.now()` + random), so re-running never collides.
* All mutations target rows the run created: registered students, their stays, their sessions, and an
  operator created through the admin API. Read-only inventory ids (`residenceId`, `dormUnitId`) are
  discovered from the API at run time.
* The cleaning request picks a room in a female-only room residence chosen from the run index, because
  the weekly quota is per unit per ISO week. A failed/aborted run can leave a quota on a unit; the next
  run usually picks another unit.
* The collection does **not** delete housing rows (there is no DELETE endpoint for stays, cleaning
  requests, tasks or assignments). Stays are left `ended`/`cancelled`, which releases dates and capacity.

## 5. Endpoint map (code is the truth)

All paths below are relative to `{{baseUrl}}` (= `/api/v1` through the gateway). Handler references are
from the `dev` branch. Authorization is enforced by each service's JWT middleware and by the service
layer (`services/housing/api/internal/model/account.go:13-39`); the gateway additionally rejects any
request without a valid bearer token except the public routes listed in
`api-gateway/internal/middleware/auth.go:28-45`.

### Identity

| # | Method & path | Who | Handler |
|---|---|---|---|
| S2 | `POST /identity/auth/register` | anonymous | `handler/auth.go:70` |
| EV | `POST /identity/auth/verify-email` | anonymous (token + password) | `handler/auth.go` |
| EV | `POST /identity/auth/resend-verification` | anonymous | `handler/auth.go` |
| A | `POST /identity/auth/login` | anonymous | `handler/auth.go:28` |
| A | `POST /identity/auth/refresh` | anonymous (refresh token) | `handler/auth.go:157` |
| A | `POST /identity/auth/logout` | anonymous (refresh token) | `handler/auth.go:189` |
| N | `POST /identity/auth/logout-all` | any authenticated | `handler/auth.go:216` |
| I | `GET /identity/me` | any authenticated | `handler/auth.go:234` |
| I | `PUT /identity/me` | any authenticated | `handler/auth.go:322` |
| I | `GET /identity/sessions` | any authenticated | `handler/auth.go:259` |
| I | `DELETE /identity/sessions/{sessionId}` | owner only | `handler/auth.go:296` |
| I | `GET /identity/users` | `role=admin` | `handler/user_admin.go:71` |
| I | `POST /identity/users` | `role=admin` | `handler/user_admin.go:142` |
| I | `GET /identity/users/{userId}` | `role=admin` | `handler/user_admin.go:222` |
| I | `PATCH /identity/users/{userId}` | `role=admin` | `handler/user_admin.go:234` |
| I | `DELETE /identity/users/{userId}` | `role=admin` | `handler/user_admin.go:267` |
| S0 | `GET {{rootUrl}}/healthz` | anonymous | `cmd/server/main.go:106` (gateway route `routes.yaml:12-15`) |

Routes: `handler/generated.go:905-918`. The gateway mounts identity under `/api/v1/identity`
(`api-gateway/config/routes.yaml:2-5`) and strips `/api/v1`; the access token is verified twice
(gateway and service).

### Housing

| # | Method & path | Who | Handler |
|---|---|---|---|
| S1 | `GET /housing/healthz` | anonymous | `handler/handler.go:60` |
| H1 | `GET /housing/residences` | housing manager \| supervisor | `handler/handler_inventory.go:11` |
| H2 | `GET /housing/dorm-units` | housing manager \| supervisor | `handler/handler_inventory.go:31` |
| H3 | `GET /housing/stays` | housing manager \| supervisor (campus-scoped) | `handler/handler_stay.go:15` |
| H4 | `POST /housing/stays` | housing manager | `handler/handler_stay.go:34` |
| H5 | `GET /housing/stays/{stayId}` | student (own) \| manager \| supervisor (campus) | `handler/handler_stay.go:54` |
| H6 | `POST /housing/stays/{stayId}/check-in` | housing manager | `handler/handler_stay.go:63` |
| H7 | `POST /housing/stays/{stayId}/check-out` | housing manager | `handler/handler_stay.go:72` |
| H8 | `POST /housing/stays/{stayId}/cancel` | housing manager | `handler/handler_stay.go:81` |
| H9 | `GET /housing/me/stay` | student | `handler/handler_stay.go:96` |
| H10 | `POST /housing/cleaning-requests` | student (active stay) | `handler/handler_cleaning.go:14` |
| H11 | `GET /housing/me/cleaning-requests` | student | `handler/handler_cleaning.go:95` |
| H12 | `GET /housing/me/shifts` | housekeeper operator | `handler/handler_cleaning.go:119` |
| H13 | `GET /housing/cleaning-tasks` | operator (own) \| supervisor (campus) | `handler/handler_cleaning.go:149` |
| H14 | `POST /housing/cleaning-tasks/{taskId}/start` | housekeeper operator | `handler/handler_cleaning.go:208` |
| H15 | `POST /housing/cleaning-tasks/{taskId}/complete` | housekeeper operator | `handler/handler_cleaning.go:227` |
| H16 | `POST /housing/housekeeper-assignments` | housing manager, own campus | `handler/handler_cleaning.go:246` |

Routes: `handler/generated.go:885-901`. The gateway mounts housing under `/api/v1/housing`
(`routes.yaml:7-10`). `role=admin` has **no** housing privileges because authorization reads
`worker_role`, which administrators do not carry.

### Request index

Run requests are numbered per folder; the table above maps to them:

* Setup: 00 health, 01 housing health, 02–05 registrations.
* Email Verification: 01a–04c Mailtrap fetch + verify for the four run-scoped students.
* Auth: 01–09 logins (admin, manager, supervisor, operator, seeded student, main, refresh, second
  session, peer), 10–14 refresh rotation/reuse/failure.
* Identity: 01–08 current user + profile, 09–15 sessions, 16–28 admin user API.
* Housing: 01–05 inventory, 06–09 stays read/create, 10–18 validation/conflicts, 19–33 stay state
  machine, 34–39 cleaning shifts/tasks, 40–45 assignments, 46 shifts date filter.
* Negative tests: 01–50 generic/auth/validation, 51–70 admin authorization and validation.
* Cleanup: 01–13 logout + residual checks, 14–22 admin soft-delete of run-owned users.

## 6. Verification

Command used (two consecutive runs, same environment):

```bash
npx newman run postman/campus.postman_collection.json \
  -e postman/campus.local.postman_environment.json --insecure
```

| Run | Requests | Assertions | Failed |
|---|---|---|---|
| 1 (after the fix + stack rebuild) | 187 | 416 | 0 |
| 2 (immediately after) | 187 | 416 | 0 |

One real bug was found by this collection and **fixed in the service** (you asked for the fix):

> `GET /identity/users?role=bogus` used to return **500 `internal_error`**. `ListUsers` passed the raw
> `role`/`status` strings to SQL (`repository/user_admin.go`); Postgres rejected the enum literal
> (`22P02 invalid_text_representation`) and the generic error handler turned it into a 500.
> The handler now validates both filters at the edge and returns `422 validation_failed`
> (`internal/handler/user_admin.go`, `internal/model/user.go`), committed on `dev` as **b7bb9b1**.
> *Negative tests / 70* is kept as the regression test and now passes.

The housing task-list scan bug below is still open (it cannot be triggered on this database).

## 7. Known gaps (endpoints that could not be exercised end-to-end)

| Endpoint | Why |
|---|---|
| `POST /housing/cleaning-tasks/{id}/start` (positive) | Shifts and tasks are created by the cleaning scheduler, not by the HTTP API. The dev database has no `cleaning_shifts`/`cleaning_tasks` rows, and the collection is not allowed to insert them. The request is still covered for 404 (unknown task) and 403 (wrong role). If a task is ever scheduled, the same request will exercise the positive path. |
| `POST /housing/cleaning-tasks/{id}/complete` (positive) | Same reason. |
| `POST /identity/auth/login` with a `pending_verification` account (403) | Covered by Negative test 72 (register pending student, login before verification). |
| Admin `last_admin` rule | Unreachable through the API: an admin cannot demote/suspend/delete themselves (`cannot_modify_self`), and any *other* admin actor counts as another active admin. The guard exists in `service/user_admin.go` but no request can trigger it. |

Residual data the API cannot remove: housekeeper assignments (no DELETE endpoint) for the run-owned
operator (the operator itself is soft-deleted in Cleanup), and terminal stays / pending or completed
cleaning requests. Those are rows created by the run, never pre-existing data.

## 8. Spec vs. code differences found

Identity (`services/identity/contracts/openapi.yaml`):

1. **Server URL**: the spec says `http://localhost:8080/v1`; the gateway actually exposes
   `/api/v1/identity/*` (`routes.yaml`). Housing's spec correctly says `/api/v1`.
2. **JWT algorithm**: the spec says **HS256**; the code signs **RS256**
   (`platform/go/auth/jwt.go`). The housing spec correctly documents RS256.
3. **Claims**: the token carries `user_id` and `worker_role` in addition to the documented `sub`,
   `sid`, `campus_id`, `role`; `campus_id` is numeric, not the campus code claimed by the spec.
4. **429 Rate limiting**: documented on every operation, but no rate limiter is installed; the
   `RATE_LIMIT_LOGIN_PER_MIN` config value is parsed and never used.
5. **Malformed JSON**: the spec documents `400`; identity returns `422 validation_failed` for
   login/refresh/register. Housing returns `400` for malformed bodies.
6. **Validation errors**: the spec says 422 bodies are `ValidationProblem` with an `errors[]` array;
   identity returns a plain `Problem` (no `errors[]`). Housing does return field errors.
7. **Problem `type`**: services return `about:blank`; the spec advertises
   `https://api.campus.ma/errors/...`. The gateway's own 401 uses the documented URI but takes the
   request id from the incoming `$request_id` (32 hex chars), which is not a UUID as the spec's
   `format: uuid` requires.
8. **Registration attributes**: `subtypeAttributes` is documented as type-specific attributes
   (e.g. affiliation); only `campus_code` is read. `affiliation` is always stored as `um6p`.
9. **`additionalProperties: false`** is not enforced on identity request bodies (unknown fields are
   ignored). Housing *does* enforce it for `POST /housing/stays` (strict decoder → 400).
10. **Duplicate contact code**: the spec example says `duplicate_contact`; the service returns
    `user_already_exists`.
11. **Refresh with `{}`**: the spec implies 422 for a missing `refreshToken`; the service hashes the
    empty string and returns `401 invalid_refresh`.
12. **`UserMe.workerRole`** is documented as `null` for non-workers; `omitempty` makes it absent.

Housing (`services/housing/contracts/openapi.yaml`):

13. **Ignored `campusId` filter**: `GET /housing/stays` and `GET /housing/residences` accept
    `campusId`, but the services overwrite it with the caller's campus
    (`service/stay.go:36-37`, `service/inventory.go:26-28`). The parameter is documented as a filter
    and has no effect.
14. **Undocumented 422s**: list endpoints return 422 for invalid `status` / `unitType` / task
    `status` filters; those responses are not in the spec for the GET operations.
15. **Cleaning task list is broken for non-empty results**: `repository/cleaning.go` selects 12
    columns but scans 10 destinations (missing `started_at` and `actual_duration_seconds`). With any
    task row, `GET /housing/cleaning-tasks` returns 500. It cannot be triggered here because the dev
    database has no tasks. This is a real bug, not a spec difference.
16. **Partner APIs are spec-only**: `identity/contracts/openapi.public.yaml` (operator CRUD) and
    `housing/contracts/openapi.public.yaml` (partner shifts) are not implemented and not routed by the
    gateway.

## 9. Files

| File | Purpose |
|---|---|
| `campus.postman_collection.json` | 187 requests in 6 folders (Setup, Auth, Identity, Housing, Negative tests, Cleanup) |
| `campus.local.postman_environment.json` | `baseUrl`, `rootUrl`, seeded account e-mails, empty passwords/tokens, all ids written at run time |
| `README.md` | this file |
