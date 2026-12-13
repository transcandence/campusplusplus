#!/usr/bin/env bash
#
# End-to-end HTTP test for the cleaning flow.
#
# It creates an isolated campus/residence in the housing database, registers a
# student through Identity over HTTP, books (or seeds) cleaning requests, runs
# the real scheduler CLI, then executes the operator task through the HTTP API.
#
# Requirements:
#   - postgres + identity + housing + api-gateway are running
#   - housing migrations are applied
#   - identity is seeded (worker@campus.ma, supervisor@campus.ma)
#
# Usage:
#   tools/e2e/cleaning.sh
#   E2E_API_URL=http://localhost:8080/api/v1 tools/e2e/cleaning.sh
#
# The script cleans up its own campus and assignment on exit. Set E2E_KEEP=1 to
# keep the rows for debugging.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
COMPOSE_FILE="${COMPOSE_FILE:-$ROOT/infra/compose/docker-compose.yml}"
# Default to the service ports so the test does not depend on the gateway
# (whose 8080 port may already be taken locally). Set E2E_API_URL to run the
# same scenario through the gateway instead.
IDENTITY_API="${E2E_IDENTITY_URL:-${E2E_API_URL:-http://localhost:4040}}"
HOUSING_API="${E2E_HOUSING_URL:-${E2E_API_URL:-http://localhost:4041}}"
PG_USER="${POSTGRES_USER:-campus}"
HOUSING_DB="${HOUSING_DB:-campus_housing}"
IDENTITY_DB="${IDENTITY_DB:-campus_identity}"
PLAN_DATE="${E2E_PLAN_DATE:-$(TZ=Africa/Casablanca date -d '+1 day' +%F)}"
# Sunday plans are common-only by design, so a living request can never be
# scheduled on a Sunday. The scenario asserts one scheduled request; when the
# default plan day is Sunday, move it to Monday. An explicit E2E_PLAN_DATE is
# always honoured so the Sunday rule can still be tested on purpose.
if [[ -z "${E2E_PLAN_DATE:-}" && "$(TZ=Africa/Casablanca date -d "$PLAN_DATE" +%u)" == "7" ]]; then
  PLAN_DATE="$(TZ=Africa/Casablanca date -d "$PLAN_DATE +1 day" +%F)"
fi
STAMP="$(date +%s)"
CAMPUS_CODE="e2e${STAMP}"
STUDENT_EMAIL="e2e.cleaning.${STAMP}@campus.ma"
STUDENT_PASSWORD="E2ePass123!"
OPERATOR_EMAIL="${E2E_OPERATOR_EMAIL:-worker@campus.ma}"
OPERATOR_PASSWORD="${E2E_OPERATOR_PASSWORD:-Worker@123456}"
SUPERVISOR_EMAIL="supervisor@campus.ma"

COMPOSE=(docker compose -f "$COMPOSE_FILE")
TMP_DIR="$(mktemp -d)"
trap 'cleanup' EXIT

CAMPUS_ID=""
RESIDENCE_ID=""
OPERATOR_ID=""
SUPERVISOR_ID=""
ORIGINAL_ASSIGNMENT=""
CREATED_USER_ID=""
REQUEST_ID=""
SHIFT_ID=""
TASK_ID=""
HTTP_CODE=""
HTTP_BODY=""

log()  { printf '\n\033[1;34m==> %s\033[0m\n' "$*"; }
ok()   { printf '\033[1;32m✓ %s\033[0m\n' "$*"; }
fail() { printf '\033[1;31m✗ %s\033[0m\n' "$*" >&2; exit 1; }

psql_housing() {
  "${COMPOSE[@]}" exec -T postgres psql -U "$PG_USER" -d "$HOUSING_DB" -qAtc "$1"
}

psql_identity() {
  "${COMPOSE[@]}" exec -T postgres psql -U "$PG_USER" -d "$IDENTITY_DB" -qAtc "$1"
}

# call_api BASE METHOD PATH TOKEN [JSON_BODY]
# Sets HTTP_CODE and HTTP_BODY.
call_api() {
  local base="$1" method="$2" path="$3" token="${4:-}" body="${5:-}"
  local response="$TMP_DIR/http.json"
  local args=(-k -sS -X "$method" "$base$path" -o "$response" -w '%{http_code}')
  if [[ -n "$token" ]]; then
    args+=(-H "Authorization: Bearer $token")
  fi
  if [[ -n "$body" ]]; then
    args+=(-H 'Content-Type: application/json' -d "$body")
  fi
  HTTP_CODE="$(curl "${args[@]}")" || fail "HTTP call failed: $method $path"
  HTTP_BODY="$(cat "$response" 2>/dev/null || true)"
}

json() { jq -r "$1" <<<"$HTTP_BODY"; }

cleanup() {
  if [[ "${E2E_KEEP:-0}" == "1" ]]; then
    printf '\nE2E_KEEP=1: leaving campus %s and test data in place.\n' "$CAMPUS_CODE"
    return
  fi
  [[ -n "$CAMPUS_ID" ]] || return 0

  {
    # Remove tasks/shifts first (RESTRICT from shifts -> residence).
    psql_housing "DELETE FROM cleaning_tasks WHERE shift_id IN
      (SELECT id FROM cleaning_shifts WHERE campus_id = $CAMPUS_ID);" >/dev/null 2>&1 || true
    psql_housing "DELETE FROM cleaning_shifts WHERE campus_id = $CAMPUS_ID;" >/dev/null 2>&1 || true
    psql_housing "DELETE FROM cleaning_requests WHERE dorm_unit_id IN
      (SELECT du.id FROM dorm_units du
       JOIN floors f ON f.id = du.floor_id
       JOIN buildings b ON b.id = f.building_id
       JOIN residences r ON r.id = b.residence_id
       WHERE r.campus_id = $CAMPUS_ID);" >/dev/null 2>&1 || true
    psql_housing "DELETE FROM stays WHERE dorm_unit_id IN
      (SELECT du.id FROM dorm_units du
       JOIN floors f ON f.id = du.floor_id
       JOIN buildings b ON b.id = f.building_id
       JOIN residences r ON r.id = b.residence_id
       WHERE r.campus_id = $CAMPUS_ID);" >/dev/null 2>&1 || true
    psql_housing "DELETE FROM housekeeper_assignments WHERE residence_id IN
      (SELECT id FROM residences WHERE campus_id = $CAMPUS_ID);" >/dev/null 2>&1 || true
    # Residence cascades buildings/floors/units.
    psql_housing "DELETE FROM residences WHERE campus_id = $CAMPUS_ID;" >/dev/null 2>&1 || true
    psql_housing "DELETE FROM campuses WHERE id = $CAMPUS_ID;" >/dev/null 2>&1 || true

    if [[ -n "$OPERATOR_ID" ]]; then
      if [[ -n "$ORIGINAL_ASSIGNMENT" ]]; then
        psql_housing "UPDATE housekeeper_assignments SET residence_id = $ORIGINAL_ASSIGNMENT WHERE user_id = $OPERATOR_ID;" >/dev/null 2>&1 || true
      else
        psql_housing "DELETE FROM housekeeper_assignments WHERE user_id = $OPERATOR_ID;" >/dev/null 2>&1 || true
      fi
    fi
    if [[ -n "$STUDENT_EMAIL" ]]; then
      psql_identity "DELETE FROM users WHERE email = '$STUDENT_EMAIL';" >/dev/null 2>&1 || true
    fi
  } || true
  rm -rf "$TMP_DIR"
  printf '\nCleanup done (campus %s removed).\n' "$CAMPUS_CODE"
}

log "Checking stack"
"${COMPOSE[@]}" ps postgres identity housing >/dev/null 2>&1 || \
  fail "stack is not running; run: make up svc=identity (and housing)"
psql_housing "SELECT 1" >/dev/null 2>&1 || fail "cannot reach $HOUSING_DB; run migrations"
psql_identity "SELECT 1" >/dev/null 2>&1 || fail "cannot reach $IDENTITY_DB"
[[ "$(psql_identity "SELECT count(*) FROM users WHERE email = '$SUPERVISOR_EMAIL' AND status = 'active';")" == "1" ]] || \
  fail "missing seed supervisor; run make seed-identity"
[[ "$(psql_identity "SELECT count(*) FROM users WHERE email = '$OPERATOR_EMAIL' AND status = 'active';")" == "1" ]] || \
  fail "missing seed operator; run make seed-identity"
SUPERVISOR_ID="$(psql_identity "SELECT id FROM users WHERE email = '$SUPERVISOR_EMAIL' AND status = 'active' LIMIT 1;")"
OPERATOR_ID="$(psql_identity "SELECT id FROM users WHERE email = '$OPERATOR_EMAIL' AND status = 'active' LIMIT 1;")"
[[ -n "$SUPERVISOR_ID" && -n "$OPERATOR_ID" ]] || fail "could not resolve supervisor/operator ids"
ok "stack, seed users, supervisor=$SUPERVISOR_ID operator=$OPERATOR_ID"

log "Creating isolated campus $CAMPUS_CODE"
CAMPUS_ID="$(psql_housing "INSERT INTO campuses (code, name) VALUES ('$CAMPUS_CODE', 'E2E Cleaning') RETURNING id;")"
RESIDENCE_ID="$(psql_housing "INSERT INTO residences (campus_id, code, name, gender_policy)
  VALUES ($CAMPUS_ID, '1', 'E2E Residence', 'male_only') RETURNING id;")"
BUILDING_ID="$(psql_housing "INSERT INTO buildings (residence_id, code, name)
  VALUES ($RESIDENCE_ID, 'A', 'Building A') RETURNING id;")"
FLOOR_ID="$(psql_housing "INSERT INTO floors (building_id, floor_number)
  VALUES ($BUILDING_ID, 0) RETURNING id;")"

# 8 rooms give a full 240-minute morning shift; common areas fill the afternoon.
mapfile -t ROOM_IDS < <(psql_housing "INSERT INTO dorm_units
  (floor_id, unit_number, unit_type, capacity)
  SELECT $FLOOR_ID, g::text, 'room', 1 FROM generate_series(1, 8) g RETURNING id;")
psql_housing "INSERT INTO dorm_units (floor_id, unit_number, unit_type, capacity) VALUES
  ($FLOOR_ID, 'CORR', 'corridor', 0),
  ($FLOOR_ID, 'KITCH', 'kitchen', 0),
  ($FLOOR_ID, 'LAUND', 'laundry', 0);" >/dev/null
[[ "${#ROOM_IDS[@]}" -eq 8 ]] || fail "expected 8 rooms, got ${#ROOM_IDS[@]}"
ok "campus=$CAMPUS_ID residence=$RESIDENCE_ID rooms=${#ROOM_IDS[@]}"

log "Registering a student over HTTP"
call_api "$IDENTITY_API" POST "/identity/auth/register" "" \
  "{\"fullName\":\"E2E Student\",\"email\":\"$STUDENT_EMAIL\",\"password\":\"$STUDENT_PASSWORD\",\"userType\":\"student\"}"
[[ "$HTTP_CODE" == "201" ]] || fail "register returned $HTTP_CODE: $HTTP_BODY"
CREATED_USER_ID="$(json '.id')"
[[ -n "$CREATED_USER_ID" && "$CREATED_USER_ID" != "null" ]] || fail "register response has no id: $HTTP_BODY"
ok "student user id=$CREATED_USER_ID"

log "Logging in student and operator over HTTP"
call_api "$IDENTITY_API" POST "/identity/auth/login" "" \
  "{\"email\":\"$STUDENT_EMAIL\",\"password\":\"$STUDENT_PASSWORD\"}"
[[ "$HTTP_CODE" == "200" ]] || fail "student login returned $HTTP_CODE: $HTTP_BODY"
STUDENT_TOKEN="$(json '.accessToken')"
[[ -n "$STUDENT_TOKEN" && "$STUDENT_TOKEN" != "null" ]] || fail "student login has no accessToken"

call_api "$IDENTITY_API" POST "/identity/auth/login" "" \
  "{\"email\":\"$OPERATOR_EMAIL\",\"password\":\"$OPERATOR_PASSWORD\"}"
[[ "$HTTP_CODE" == "200" ]] || fail "operator login returned $HTTP_CODE: $HTTP_BODY"
OPERATOR_TOKEN="$(json '.accessToken')"
[[ -n "$OPERATOR_TOKEN" && "$OPERATOR_TOKEN" != "null" ]] || fail "operator login has no accessToken"
ok "student and operator tokens acquired"

log "Creating active stays and pending requests"
# The registered student gets the first room; other rooms use synthetic ids
# because the scheduler only needs the housing rows.
for i in "${!ROOM_IDS[@]}"; do
  room="${ROOM_IDS[$i]}"
  if [[ "$i" -eq 0 ]]; then
    student="$CREATED_USER_ID"
  else
    student=$((100000000 + (STAMP % 1000000) + i))
  fi
  stay="$(psql_housing "INSERT INTO stays
    (student_id, dorm_unit_id, start_date, end_date, status, assigned_by)
    VALUES ($student, $room, current_date, '$PLAN_DATE'::date, 'active', 1)
    RETURNING id;")"
  STAY_IDS[$i]="$stay"
  STUDENT_IDS[$i]="$student"
done

HOUR="$(TZ=Africa/Casablanca date +%H)"
HOUR=$((10#$HOUR))
HTTP_REQUEST_CREATED=0
if (( HOUR >= 20 )); then
  log "Inside booking window: creating the first request through HTTP"
  call_api "$HOUSING_API" POST "/housing/cleaning-requests" "$STUDENT_TOKEN" \
    "{\"slot\":\"morning\",\"scheduledDate\":\"$PLAN_DATE\"}"
  [[ "$HTTP_CODE" == "201" ]] || fail "create cleaning request returned $HTTP_CODE: $HTTP_BODY"
  REQUEST_ID="$(json '.id')"
  [[ -n "$REQUEST_ID" && "$REQUEST_ID" != "null" ]] || fail "create response has no id"
  HTTP_REQUEST_CREATED=1
  ok "HTTP request created id=$REQUEST_ID"
else
  log "Outside booking window: POST must return 422, then requests are seeded for the scheduler"
  call_api "$HOUSING_API" POST "/housing/cleaning-requests" "$STUDENT_TOKEN" \
    "{\"slot\":\"morning\",\"scheduledDate\":\"$PLAN_DATE\"}"
  [[ "$HTTP_CODE" == "422" ]] || fail "outside-window create returned $HTTP_CODE, want 422: $HTTP_BODY"
  [[ "$(json '.errors[0].code')" == "outside_booking_window" ]] || fail "expected outside_booking_window: $HTTP_BODY"
  ok "outside window correctly rejected with 422 outside_booking_window"
fi

for i in "${!ROOM_IDS[@]}"; do
  if [[ "$HTTP_REQUEST_CREATED" == "1" && "$i" -eq 0 ]]; then
    continue
  fi
  room="${ROOM_IDS[$i]}"
  stay="${STAY_IDS[$i]}"
  student="${STUDENT_IDS[$i]}"
  req="$(psql_housing "INSERT INTO cleaning_requests
    (dorm_unit_id, student_id, stay_id, scheduled_date, slot, status, year, iso_week)
    VALUES ($room, $student, $stay, '$PLAN_DATE'::date, 'morning', 'pending',
            extract(isoyear from '$PLAN_DATE'::date)::int,
            extract(week from '$PLAN_DATE'::date)::int)
    RETURNING id;")"
  if [[ "$i" -eq 0 ]]; then
    REQUEST_ID="$req"
  fi
done
[[ -n "$REQUEST_ID" ]] || fail "no request id available"
ok "8 pending requests ready (first request id=$REQUEST_ID)"

log "Assigning operator $OPERATOR_ID to the E2E residence"
ORIGINAL_ASSIGNMENT="$(psql_housing "SELECT residence_id FROM housekeeper_assignments WHERE user_id = $OPERATOR_ID;")"
psql_housing "INSERT INTO housekeeper_assignments (user_id, residence_id)
  VALUES ($OPERATOR_ID, $RESIDENCE_ID)
  ON CONFLICT (user_id) DO UPDATE SET residence_id = EXCLUDED.residence_id;" >/dev/null
ok "operator assigned (original assignment: ${ORIGINAL_ASSIGNMENT:-none})"

log "Running the real scheduler CLI for $PLAN_DATE"
(
  cd "$ROOT/services/housing/api"
  set -a
  . ./.env
  set +a
  DATABASE_URL="postgres://$PG_USER:${POSTGRES_PASSWORD:-123456}@localhost:5432/$HOUSING_DB?sslmode=disable" \
    go run ./cmd/scheduler --campus "$CAMPUS_CODE" --date "$PLAN_DATE" \
      --nmax 1 --write --supervisor "$SUPERVISOR_ID" --tz Africa/Casablanca
) || fail "scheduler CLI failed"
ok "scheduler wrote the plan"

log "Reading the student request over HTTP"
call_api "$HOUSING_API" GET "/housing/me/cleaning-requests" "$STUDENT_TOKEN"
[[ "$HTTP_CODE" == "200" ]] || fail "list my requests returned $HTTP_CODE: $HTTP_BODY"
STATUS="$(jq -r --argjson id "$REQUEST_ID" '.[] | select(.id == $id) | .status' <<<"$HTTP_BODY")"
[[ "$STATUS" == "scheduled" || "$STATUS" == "completed" ]] || \
  fail "request $REQUEST_ID status=$STATUS, want scheduled/completed: $HTTP_BODY"
ok "student sees request $REQUEST_ID status=$STATUS"

log "Reading operator shifts and tasks over HTTP"
call_api "$HOUSING_API" GET "/housing/me/shifts?date=$PLAN_DATE" "$OPERATOR_TOKEN"
[[ "$HTTP_CODE" == "200" ]] || fail "list my shifts returned $HTTP_CODE: $HTTP_BODY"
SHIFT_ID="$(jq -r --argjson res "$RESIDENCE_ID" '.[] | select(.residenceId == $res) | .id' <<<"$HTTP_BODY" | head -n1)"
[[ -n "$SHIFT_ID" && "$SHIFT_ID" != "null" ]] || fail "no shift for residence $RESIDENCE_ID: $HTTP_BODY"

call_api "$HOUSING_API" GET "/housing/cleaning-tasks?shiftId=$SHIFT_ID" "$OPERATOR_TOKEN"
[[ "$HTTP_CODE" == "200" ]] || fail "list tasks returned $HTTP_CODE: $HTTP_BODY"
TASK_ID="$(jq -r --argjson req "$REQUEST_ID" '.[] | select(.cleaningRequestId == $req) | .id' <<<"$HTTP_BODY" | head -n1)"
[[ -n "$TASK_ID" && "$TASK_ID" != "null" ]] || fail "no task for request $REQUEST_ID: $HTTP_BODY"
ok "operator shift=$SHIFT_ID task=$TASK_ID"

# The task must carry its own location so the operator UI never needs to read
# the (forbidden) inventory endpoint just to know where to go.
UNIT_CODE="$(jq -r --argjson id "$TASK_ID" '.[] | select(.id == $id) | .dormUnitCode' <<<"$HTTP_BODY")"
RESIDENCE_NAME="$(jq -r --argjson id "$TASK_ID" '.[] | select(.id == $id) | .residenceName' <<<"$HTTP_BODY")"
BUILDING_CODE="$(jq -r --argjson id "$TASK_ID" '.[] | select(.id == $id) | .buildingCode' <<<"$HTTP_BODY")"
[[ -n "$UNIT_CODE" && "$UNIT_CODE" != "null" ]] || fail "task $TASK_ID has no dormUnitCode: $HTTP_BODY"
[[ -n "$RESIDENCE_NAME" && "$RESIDENCE_NAME" != "null" ]] || fail "task $TASK_ID has no residenceName: $HTTP_BODY"
[[ -n "$BUILDING_CODE" && "$BUILDING_CODE" != "null" ]] || fail "task $TASK_ID has no buildingCode: $HTTP_BODY"
ok "task location code=$UNIT_CODE residence=$RESIDENCE_NAME building=$BUILDING_CODE"

log "Starting and completing the task over HTTP"
call_api "$HOUSING_API" POST "/housing/cleaning-tasks/$TASK_ID/start" "$OPERATOR_TOKEN"
[[ "$HTTP_CODE" == "200" ]] || fail "start task returned $HTTP_CODE: $HTTP_BODY"
[[ "$(json '.status')" == "in_progress" ]] || fail "task not in_progress: $HTTP_BODY"

call_api "$HOUSING_API" POST "/housing/cleaning-tasks/$TASK_ID/complete" "$OPERATOR_TOKEN"
[[ "$HTTP_CODE" == "200" ]] || fail "complete task returned $HTTP_CODE: $HTTP_BODY"
[[ "$(json '.status')" == "done" ]] || fail "task not done: $HTTP_BODY"
ok "task completed"

log "Verifying request completion and last_cleaned_at"
call_api "$HOUSING_API" GET "/housing/me/cleaning-requests" "$STUDENT_TOKEN"
[[ "$HTTP_CODE" == "200" ]] || fail "final request list returned $HTTP_CODE: $HTTP_BODY"
STATUS="$(jq -r --argjson id "$REQUEST_ID" '.[] | select(.id == $id) | .status' <<<"$HTTP_BODY")"
[[ "$STATUS" == "completed" ]] || fail "request $REQUEST_ID status=$STATUS, want completed: $HTTP_BODY"
LAST_CLEANED="$(psql_housing "SELECT last_cleaned_at IS NOT NULL FROM dorm_units WHERE id = ${ROOM_IDS[0]};")"
[[ "$LAST_CLEANED" == "t" ]] || fail "last_cleaned_at was not stamped for room ${ROOM_IDS[0]}"
ok "request completed and unit last_cleaned_at is stamped"

printf '\n\033[1;32mE2E cleaning flow passed.\033[0m\n'
