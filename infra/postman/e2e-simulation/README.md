# Campus E2E Simulation — Postman collections

End-to-end simulation of the whole platform in run order:

```
01 auth → 02 housing-manager → 03 housing-operator → 04 public-api
→ 05 requests → 06 scheduler → 07 housekeeper-supervisor → 08 get-shifts
```

Each collection reads/writes the shared environment
(`campus.e2e.postman_environment.json`): collections 01–04 build a dataset
(staff, students, stays, partner operators), 05 books cleaning requests,
06 plans them, 07 assigns operators, 08 reads shifts back via the partner API.
Student logins are just-in-time (05) — tokens expire after 10 minutes, so
the environment stores credentials + ids, not long-lived student tokens.

## Prerequisites (once per demo run)

1. **Fresh database, migrations only** — no seed commands. Migration 0011
   provides the bootstrap admin; housing migration 0015 provides R1–R20.
2. **Stack:** `make dev-up` (Mailpit on :8025; bulk verification reads
   tokens from `http://localhost:8025/api/v1/messages`).
3. **Identity rate limits raised locally** in
   `services/identity/api/.env.docker` (local file, gitignored):
   `RATE_LIMIT_REGISTER_PER_MIN`, `RATE_LIMIT_VERIFY_PER_MIN`,
   `RATE_LIMIT_LOGIN_PER_MIN`.
4. **Housing demo values mirrored** in `services/housing/api/.env.docker`
   (local file) and recreated (`docker compose ... up -d --force-recreate housing`):
   - `BOOKING_WINDOW_START` / `BOOKING_WINDOW_END` — same values you pass to
     Newman as `cfgBookingWindowStart` / `cfgBookingWindowEnd`.
   - `BOOKING_DATE_OFFSET_DAYS` — same value as `cfgBookingDateOffsetDays`
     (`0` = demo same-day bookings, `1` = production tomorrow; `0` is
     refused when `ENV=prod`, and the scheduler collection needs `ENV=dev`).
5. **Partner company:** create one company's API key yourself and pass it
   as `partnerApiKey` (plus its numeric id as `cfgPartnerCompanyId`).
   The gateway picks up new keys within ~10s. After `07-*` the runner
   executes `bridge-partner-assignments.py`, which upserts the
   `housekeeper_assignments` rows (with `partner_company_id`) that
   `GET /partner/shifts` joins on — no HTTP endpoint writes that column
   (disable with `E2E_BRIDGE_PARTNER_ASSIGNMENTS=0`).

## Run

All run-shaping values and secrets are passed to Newman at run time —
nothing secret is stored in the tracked environment file:

```bash
./infra/postman/e2e-simulation/run-e2e.sh -- \
  --env-var adminEmail='you@campus.ma' \
  --env-var adminPassword='...' \
  --env-var partnerApiKey='...' \
  --env-var cfgPartnerCompanyId=1 \
  --env-var cfgNumPartnerOperators=50 \
  --env-var cfgNmax=400 \
  --env-var cfgBookingWindowStart=00:00 \
  --env-var cfgBookingWindowEnd=23:59 \
  --env-var cfgBookingDateOffsetDays=0
```

Subset: `./run-e2e.sh 01-auth 02-housing-manager -- --env-var ...` (the
runner exports the environment between collections, so earlier collections
feed later ones). In the Postman GUI, import the collection files + the
environment file and run collections in order with the same environment
selected; fill secrets into a *local copy*
(`campus.e2e.local.postman_environment.json`, gitignored) if needed.

## Re-runs

- A second scheduler run for the same campus/date returns
  `already_exists`; a full re-run needs a fresh/reset database.
- `cfgRunSuffix` is generated per run (when empty) so emails/phones don't
  collide on a non-reset DB.

## Variables

Defaults live in `campus.e2e.postman_environment.json` under `cfg*`;
override any of them with `--env-var cfgX=...` per run. Runtime-written
keys (leave empty): `*AccessToken`/`*RefreshToken`, staff ids/emails,
`e2eStudents`, `freeMaleUnits`/`freeFemaleUnits`, `e2eStayIds`,
`e2ePartnerOperators`, `e2ePlanDate`, scheduler/supervisor outputs.
