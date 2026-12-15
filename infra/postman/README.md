# Campus++ — Postman: E2E Demo Simulation

The demo is seven numbered collections that walk the
whole platform — registration, stays, cleaning requests, the scheduler, shifts
and the Partner API — all reached through the API gateway at
`https://localhost/api/v1` (self-signed TLS in dev). They share one
environment, **Campus E2E Simulation**
(`campus.e2e.postman_environment.json`, pre-set with
`baseUrl=https://localhost/api/v1`, `campusId=1`, `campusCode=rabat`). Each
collection builds the dataset the next one consumes, so order matters.

Run the commands below from the repository root.

| # | Collection | What it does |
|---|---|---|
| 01 | `01-auth.collection.json` (31 req) | Clears the Mailpit inbox, logs in as admin, runs the full auth flow on a throwaway student (register → resend → Mailpit verify → login → refresh → sessions → logout), admin-provisions the staff accounts (`housing_manager`, `housing_operator`, `housekeeper_supervisor`), then bulk-registers `cfgNumStudents` students and verifies them via Mailpit. Student tokens are deliberately not stored (10-minute TTL) — later steps log students in just-in-time. |
| 02 | `02-housing-manager.collection.json` (5 req) | Discovers residences by gender policy and free living units (apartments packed first), then creates one planned stay per student (today → today + `cfgStayDays`) and records `stayId`/`dormUnitId`/`residenceId`. |
| 03 | `03-housing-operator.collection.json` (4 req) | Checks in every stay except the last `cfgCheckInEdgePerGender` male and female students (left planned as edge cases) and records active vs. planned-edge stays. |
| 04 | `04-public-api.collection.json` (2 req) | Creates `cfgNumPartnerOperators` housekeeper-operator accounts on the partner company's roster through the Partner API (`X-API-Key`). May run any time before 06. |
| 05 | `05-requests.collection.json` (3 req) | Computes `e2ePlanDate` (today + `cfgBookingDateOffsetDays`, `Africa/Casablanca`; Sunday and booking-window guards fail fast), then for each unit's first tenant with an active stay: just-in-time login and a cleaning request for that date (slot split by `cfgMorningPct`). |
| 06 | `06-scheduler.collection.json` (3 req) | Runs the real scheduler via `POST /housing/dev/run-scheduler?date=…&nmax=…` (route registered only when `ENV=dev`), writing unassigned shifts + tasks and moving bookings to scheduled/rejected. |
| 07 | `07-housekeeper-supervisor.collection.json` (3 req) | Assigns the planned unassigned shifts to the partner operators, round-robin per morning/afternoon block. |

Note: `GET /partner/shifts` only returns operators linked to a company via
`housekeeper_assignments.partner_company_id`; operators created through the
API (04) have no such link, so that read stays empty unless the rows are
created some other way.

## Prerequisites

1. **Stack with local Mailpit:** `make dev-up` (Mailpit on `http://localhost:8025`, self-signed TLS).
2. **Raised identity rate limits** in `services/identity/api/.env.docker` (gitignored dev file): 01 registers and verifies dozens of users — the local dev file sets the four `RATE_LIMIT_*_PER_MIN` to `1000`.
3. **Housing runs with `ENV=dev`** in `services/housing/api/.env.docker` — required by the dev scheduler endpoint used in 06. Recreate the container after changing it.
4. **Mirror housing's booking calendar into the run:** pass `cfgBookingWindowStart` / `cfgBookingWindowEnd` / `cfgBookingDateOffsetDays` equal to `BOOKING_WINDOW_START` / `BOOKING_WINDOW_END` / `BOOKING_DATE_OFFSET_DAYS` from housing's `.env.docker`. The environment-file defaults are the production calendar (20:00–23:59, offset 1), and 05 fails fast when run outside the window or on a Sunday.
5. **An admin account** to pass as `adminEmail` / `adminPassword`: a fresh database gets the bootstrap admin from identity migration `0011_bootstrap_admin` (`zeos@campusplusplus.ma` / `<admin-paasword>`); `make seed service=identity` additionally creates `admin@campus.ma` / `Admin@123456` (see `cmd/seed`).
6. **A partner company and API key on the simulation campus** (`rabat`):

   ```bash
   cd services/identity/api && set -a && . ./.env && set +a
   go run ./cmd/partner-company -- create --name "Your Cleaning Co" --campus rabat
   # prints: Company created (id=N, …) / API key (shown once): <key>
   ```

   Pass the key as `partnerApiKey`.

## Run (progressive)

Run the simulation progressively — each command re-runs the listed collections
in order, so the dataset is rebuilt as it grows. The runner
(`run-e2e.sh`) globs `[0-9][0-9]-*.collection.json`, copies the environment to
a temp file, re-exports it between collections with `--export-environment`,
and uses `--insecure` plus `--delay-request 250` (override with
`NEWMAN_DELAY`):

```bash
# 1. Auth only — bulk registration at scale:
./infra/postman/run-e2e.sh 01-auth -- \
  --env-var adminEmail='zeos@campusplusplus.ma' \
  --env-var adminPassword='<admin-paasword>' \
  --env-var cfgNumStudents=1000

# 2. Auth + housing manager (stays for 5 students):
./infra/postman/run-e2e.sh 01-auth 02-housing-manager -- \
  --env-var adminEmail='zeos@campusplusplus.ma' \
  --env-var adminPassword='<admin-paasword>' \
  --env-var cfgNumStudents=5

# 3. + housing operator (check-ins):
./infra/postman/run-e2e.sh 01-auth 02-housing-manager 03-housing-operator -- \
  --env-var adminEmail='zeos@campusplusplus.ma' \
  --env-var adminPassword='<admin-paasword>' \
  --env-var cfgNumStudents=5

# 4. + public API (partner operators):
./infra/postman/run-e2e.sh 01-auth 02-housing-manager 03-housing-operator 04-public-api -- \
  --env-var adminEmail='zeos@campusplusplus.ma' \
  --env-var adminPassword='<admin-paasword>' \
  --env-var partnerApiKey='campus_partner_T9XnXS9fzI60a5YcJ********rEcHoYtULFpFiEmHJI' \
  --env-var cfgNumStudents=5 \
  --env-var cfgNumPartnerOperators=3
```

From 05 onward, add the booking-window overrides (05 guards against the
default production calendar; they must mirror housing's `.env.docker`):

```bash
# 5. + requests (students book cleaning requests):
./infra/postman/run-e2e.sh 01-auth 02-housing-manager 03-housing-operator 04-public-api 05-requests -- \
  --env-var adminEmail='zeos@campusplusplus.ma' \
  --env-var adminPassword='<admin-paasword>' \
  --env-var partnerApiKey='campus_partner_T9XnXS9fzI60a5YcJ********rEcHoYtULFpFiEmHJI' \
  --env-var cfgNumStudents=5 \
  --env-var cfgNumPartnerOperators=3 \
  --env-var cfgBookingWindowStart=00:00 \
  --env-var cfgBookingWindowEnd=23:59 \
  --env-var cfgBookingDateOffsetDays=0
```

Continue the same way with `06-scheduler` (housing must run with `ENV=dev`)
and `07-housekeeper-supervisor`, or run the full e2e in one command (no
filter runs all collections in order):

```bash
# Full e2e:
./infra/postman/run-e2e.sh -- \
  --env-var adminEmail='zeos@campusplusplus.ma' \
  --env-var adminPassword='<admin-paasword>' \
  --env-var partnerApiKey='campus_partner_T9XnXS9fzI60a5YcJ********rEcHoYtULFpFiEmHJI' \
  --env-var cfgNumStudents=5 \
  --env-var cfgNumPartnerOperators=3 \
  --env-var cfgBookingWindowStart=00:00 \
  --env-var cfgBookingWindowEnd=23:59 \
  --env-var cfgBookingDateOffsetDays=0
```

The environment file ships defaults you can override the same way:
`cfgNumStudents=30`, `cfgFemalePct=50`, `cfgNumPartnerOperators=20`,
`cfgMorningPct=70`, `cfgStayDays=180`, `cfgNmax=113`.

## Postman GUI

Import the seven collection files and the environment file, select
**Campus E2E Simulation**, and run the collections in numeric order with the
same environment selected. Put secrets into a local copy
(`campus.e2e.local.postman_environment.json`, gitignored).

## Re-runs

A second scheduler run for the same campus/date returns `already_exists` —
reset the database for a full re-run. `runSuffix` is generated per run so
emails and phones do not collide on a non-reset database.
