#!/usr/bin/env bash
#
# Demo data for a live defence.
#
# Modes:
#   seed      seed N pending requests for today, run the real scheduler, then
#             assign one shift to worker@campus.ma;
#   reset     remove today's plan and the synthetic demo rows;
#   student   prepare student1@campus.ma with an eligible active stay, then
#             print the instructions for the clickable student flow;
#   schedule  rebuild today's plan from the current pending requests (used
#             after the student submits a request).
#
# Usage:
#   tools/demo/demo.sh seed
#   tools/demo/demo.sh reset
#   tools/demo/demo.sh student
#   tools/demo/demo.sh schedule
#
# Variables:
#   N=1000            number of requests; 0 means "all eligible living units"
#   DISTRIBUTION=spread  spread (round-robin per residence) or concentrated
#   CAMPUS=rabat      campus code
#   DEMO_DATE=today   Africa/Casablanca date
#   DEMO_STUDENT_EMAIL=student1@campus.ma
#   DEMO_API_URL      housing base URL (default http://localhost:4041)
#   DEMO_IDENTITY_URL identity base URL (default http://localhost:4040)
#
# This script owns today's plan on the selected campus.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
COMPOSE_FILE="${COMPOSE_FILE:-$ROOT/infra/compose/docker-compose.yml}"
COMPOSE=(docker compose -f "$COMPOSE_FILE")

PG_USER="${POSTGRES_USER:-campus}"
HOUSING_DB="${HOUSING_DB:-campus_housing}"
IDENTITY_DB="${IDENTITY_DB:-campus_identity}"
HOUSING_API="${DEMO_API_URL:-http://localhost:4041}"
IDENTITY_API="${DEMO_IDENTITY_URL:-http://localhost:4040}"

CAMPUS="${CAMPUS:-rabat}"
N="${N:-0}"
DISTRIBUTION="${DISTRIBUTION:-spread}"
SLOT_RATIO="${SLOT_RATIO:-50/50}"
# PLAN_DATE="${DEMO_DATE:-$(TZ=Africa/Casablanca date +%F)}"
PLAN_DATE="${DEMO_DATE:-$(
  cd "$ROOT/services/housing/api" &&
  ZONEINFO="$(go env GOROOT)/lib/time/zoneinfo.zip" \
    go run "$ROOT/tools/demo/today.go"
)}"

# Synthetic students live in a range that cannot collide with identity ids.
DEMO_BASE=900000000
DEMO_RANGE=1000000

SUPERVISOR_EMAIL="supervisor@campus.ma"
SUPERVISOR_PASSWORD="Supervisor@123456"
WORKER_EMAIL="worker@campus.ma"
STUDENT_EMAIL="${DEMO_STUDENT_EMAIL:-student1@campus.ma}"
STUDENT_PASSWORD="${DEMO_STUDENT_PASSWORD:-Student@123456}"

MODE="${1:-seed}"

log() { printf '\n\033[1;34m==> %s\033[0m\n' "$*"; }
ok() { printf '\033[1;32m✓ %s\033[0m\n' "$*"; }
warn() { printf '\033[1;33m! %s\033[0m\n' "$*"; }
fail() {
  printf '\033[1;31m✗ %s\033[0m\n' "$*" >&2
  exit 1
}

psql_housing() {
  "${COMPOSE[@]}" exec -T postgres psql -U "$PG_USER" -d "$HOUSING_DB" -qAt "$@"
}

psql_identity() {
  "${COMPOSE[@]}" exec -T postgres psql -U "$PG_USER" -d "$IDENTITY_DB" -qAt "$@"
}

json() {
  jq -r "$1"
}

resolve_ids() {
  CAMPUS_ID="$(psql_housing -c "SELECT id FROM campuses WHERE code = '$CAMPUS';")"
  [[ -n "$CAMPUS_ID" ]] || fail "unknown campus '$CAMPUS'"

  SUPERVISOR_ID="$(psql_identity -c "SELECT id FROM users WHERE email = '$SUPERVISOR_EMAIL' AND status = 'active' LIMIT 1;")"
  WORKER_ID="$(psql_identity -c "SELECT id FROM users WHERE email = '$WORKER_EMAIL' AND status = 'active' LIMIT 1;")"
  STUDENT_ID="$(psql_identity -c "SELECT id FROM users WHERE email = '$STUDENT_EMAIL' AND status = 'active' LIMIT 1;")"
  [[ -n "$SUPERVISOR_ID" ]] || fail "missing seed supervisor $SUPERVISOR_EMAIL"
  [[ -n "$WORKER_ID" ]] || fail "missing seed operator $WORKER_EMAIL"
  [[ -n "$STUDENT_ID" ]] || fail "missing seed student $STUDENT_EMAIL"
}

delete_today_plan() {
  psql_housing <<SQL
BEGIN;
DELETE FROM cleaning_tasks
 WHERE shift_id IN (
   SELECT id FROM cleaning_shifts
    WHERE shift_date = '$PLAN_DATE'::date
      AND campus_id = $CAMPUS_ID
 );
DELETE FROM cleaning_shifts
 WHERE shift_date = '$PLAN_DATE'::date
   AND campus_id = $CAMPUS_ID;
COMMIT;
SQL
}

reset_demo() {
  log "Removing today's plan and previous demo rows ($PLAN_DATE, campus $CAMPUS)"
  delete_today_plan
  psql_housing <<SQL
BEGIN;
DELETE FROM cleaning_tasks
 WHERE cleaning_request_id IN (
   SELECT id FROM cleaning_requests
    WHERE student_id >= $DEMO_BASE
      AND student_id < $DEMO_BASE + $DEMO_RANGE
 );
DELETE FROM cleaning_requests
 WHERE student_id >= $DEMO_BASE
   AND student_id < $DEMO_BASE + $DEMO_RANGE;
DELETE FROM stays
 WHERE student_id >= $DEMO_BASE
   AND student_id < $DEMO_BASE + $DEMO_RANGE;
COMMIT;
SQL
  ok "demo rows removed"
}

eligible_units_sql() {
  cat <<SQL
SELECT count(*)
FROM dorm_units du
WHERE du.unit_type IN ('room', 'apart')
  AND NOT EXISTS (
    SELECT 1 FROM stays s
     WHERE s.dorm_unit_id = du.id
       AND s.status IN ('planned', 'active')
  )
  AND NOT EXISTS (
    SELECT 1 FROM cleaning_requests cr
     WHERE cr.dorm_unit_id = du.id
       AND cr.year = extract(isoyear from '$PLAN_DATE'::date)::int
       AND cr.iso_week = extract(week from '$PLAN_DATE'::date)::int
       AND cr.status <> 'cancelled'
  );
SQL
}

# candidates_sql returns the unit-selection query for the requested
# distribution. "spread" round-robins one unit per residence at a time so the
# demo demand follows the campus layout; "concentrated" keeps the historical
# ORDER BY id LIMIT N behaviour (all requests land in the first residences).
candidates_sql() {
  case "$DISTRIBUTION" in
    concentrated)
      cat <<SQL
SELECT du.id
FROM dorm_units du
WHERE du.unit_type IN ('room', 'apart')
  AND NOT EXISTS (
    SELECT 1 FROM stays s
     WHERE s.dorm_unit_id = du.id
       AND s.status IN ('planned', 'active')
  )
  AND NOT EXISTS (
    SELECT 1 FROM cleaning_requests cr
     WHERE cr.dorm_unit_id = du.id
       AND cr.year = extract(isoyear from '$PLAN_DATE'::date)::int
       AND cr.iso_week = extract(week from '$PLAN_DATE'::date)::int
       AND cr.status <> 'cancelled'
  )
ORDER BY du.id
LIMIT $N
SQL
      ;;
    spread)
      cat <<SQL
SELECT id
FROM (
  SELECT du.id,
         b.residence_id,
         row_number() OVER (
           PARTITION BY b.residence_id
           ORDER BY du.id
         ) AS rank_in_residence
  FROM dorm_units du
  JOIN floors f ON f.id = du.floor_id
  JOIN buildings b ON b.id = f.building_id
  WHERE du.unit_type IN ('room', 'apart')
    AND NOT EXISTS (
      SELECT 1 FROM stays s
       WHERE s.dorm_unit_id = du.id
         AND s.status IN ('planned', 'active')
    )
    AND NOT EXISTS (
      SELECT 1 FROM cleaning_requests cr
       WHERE cr.dorm_unit_id = du.id
         AND cr.year = extract(isoyear from '$PLAN_DATE'::date)::int
         AND cr.iso_week = extract(week from '$PLAN_DATE'::date)::int
         AND cr.status <> 'cancelled'
    )
) eligible
ORDER BY rank_in_residence, residence_id
LIMIT $N
SQL
      ;;
    *)
      fail "unknown DISTRIBUTION '$DISTRIBUTION' (allowed: spread|concentrated)"
      ;;
  esac
}

seed_demo() {
  local available
  available="$(psql_housing -c "$(eligible_units_sql)")"
  [[ "$available" =~ ^[0-9]+$ ]] || fail "could not count eligible units: $available"

  if [[ "$N" -eq 0 ]]; then
    N="$available"
  fi
  if [[ "$N" -gt "$available" ]]; then
    warn "N=$N exceeds $available eligible units; using $available"
    N="$available"
  fi
  [[ "$N" -gt 0 ]] || fail "no eligible living unit (active stays / live requests everywhere)"

  local candidates created
  candidates="$(candidates_sql)"
  log "Seeding $N pending requests for $PLAN_DATE (${available} eligible units, distribution=$DISTRIBUTION, slot_ratio=$SLOT_RATIO)"

  created="$(
    psql_housing <<SQL
BEGIN;
WITH candidates AS (
$candidates
),
reset_units AS (
  UPDATE dorm_units du
     SET last_cleaned_at = NULL
   WHERE du.id IN (SELECT id FROM candidates)
  RETURNING du.id
),
numbered AS (
  SELECT id, row_number() OVER (ORDER BY id) AS rn
  FROM candidates
),
inserted_stays AS (
  INSERT INTO stays (student_id, dorm_unit_id, start_date, end_date, status, assigned_by)
  SELECT ($DEMO_BASE + rn)::int, id,
         '$PLAN_DATE'::date, '$PLAN_DATE'::date + 30,
         'active', $SUPERVISOR_ID
  FROM numbered
  RETURNING id, student_id, dorm_unit_id
),
inserted_requests AS (
  INSERT INTO cleaning_requests
      (dorm_unit_id, student_id, stay_id, scheduled_date, slot, status, year, iso_week)
  SELECT dorm_unit_id, student_id, id,
         '$PLAN_DATE'::date,
         CASE WHEN (student_id % 100) < $MORNING_PERCENT
              THEN 'morning'::cleaning_slot
              ELSE 'afternoon'::cleaning_slot
         END,
         'pending',
         extract(isoyear from '$PLAN_DATE'::date)::int,
         extract(week from '$PLAN_DATE'::date)::int
  FROM inserted_stays
  RETURNING id
)
SELECT count(*) FROM inserted_requests;
COMMIT;
SQL
  )"
  ok "${created:-0} pending requests created"
}

run_scheduler() {
  log "Running the real scheduler for $PLAN_DATE"
  (
    cd "$ROOT/services/housing/api"
    set -a
    . ./.env
    set +a
    DEMO_ALLOW_SUNDAY="${DEMO_ALLOW_SUNDAY:-true}" \
      go run ./cmd/scheduler \
        --campus "$CAMPUS" \
        --date "$PLAN_DATE" \
        --write --supervisor "$SUPERVISOR_ID" \
        --plan-file "$ROOT/plan.txt"
  )
}

supervisor_token() {
  curl -sk -X POST "$IDENTITY_API/identity/auth/login" \
    -H 'Content-Type: application/json' \
    -d "{\"email\":\"$SUPERVISOR_EMAIL\",\"password\":\"$SUPERVISOR_PASSWORD\"}" |
    json '.accessToken'
}

assign_shift_to_worker() {
  local shift_id="$1"
  [[ -n "$shift_id" ]] || return 0

  local token http_code
  token="$(supervisor_token)"
  http_code="$(
    curl -sk -o /tmp/campus-demo-assign.json -w '%{http_code}' \
      -X POST "$HOUSING_API/housing/shifts/$shift_id/assign" \
      -H "Authorization: Bearer $token" \
      -H 'Content-Type: application/json' \
      -d "{\"operatorId\":$WORKER_ID}"
  )"
  if [[ "$http_code" == "200" ]]; then
    ok "$WORKER_EMAIL assigned to shift $shift_id"
  else
    warn "assign shift $shift_id returned $http_code: $(cat /tmp/campus-demo-assign.json 2>/dev/null)"
  fi
}

assign_busiest_shift_to_worker() {
  log "Assigning one shift per block to $WORKER_EMAIL so the demo account has both queues"
  local block shift_id existing
  for block in morning afternoon; do
    existing="$(
      psql_housing -c "
        SELECT id FROM cleaning_shifts
        WHERE operator_id = $WORKER_ID
          AND shift_date = '$PLAN_DATE'::date
          AND block = '$block'
        LIMIT 1;"
    )"
    if [[ -n "$existing" ]]; then
      ok "$WORKER_EMAIL already has a $block shift ($existing)"
      continue
    fi

    shift_id="$(
      psql_housing -c "
        SELECT s.id
        FROM cleaning_shifts s
        JOIN cleaning_tasks t ON t.shift_id = s.id
        WHERE s.shift_date = '$PLAN_DATE'::date
          AND s.campus_id = $CAMPUS_ID
          AND s.status = 'planned'
          AND s.block = '$block'
          AND NOT EXISTS (
            SELECT 1 FROM cleaning_shifts w
             WHERE w.operator_id = $WORKER_ID
               AND w.shift_date = s.shift_date
               AND w.block = s.block
          )
        GROUP BY s.id
        ORDER BY count(t.id) DESC, s.id
        LIMIT 1;"
    )"
    if [[ -n "$shift_id" ]]; then
      assign_shift_to_worker "$shift_id"
    else
      warn "no planned $block shift available for $WORKER_EMAIL"
    fi
  done
}

assign_student_shift_to_worker() {
  local shift_id
  shift_id="$(
    psql_housing -c "
      SELECT s.id
      FROM cleaning_shifts s
      JOIN cleaning_tasks t ON t.shift_id = s.id
      JOIN cleaning_requests cr ON cr.id = t.cleaning_request_id
      WHERE s.shift_date = '$PLAN_DATE'::date
        AND s.campus_id = $CAMPUS_ID
        AND cr.student_id = $STUDENT_ID
        AND cr.scheduled_date = '$PLAN_DATE'::date
        AND cr.status = 'scheduled'
      LIMIT 1;"
  )"
  if [[ -n "$shift_id" ]]; then
    log "Assigning the shift containing $STUDENT_EMAIL's task to $WORKER_EMAIL"
    assign_shift_to_worker "$shift_id"
  fi
}

prepare_student() {
  log "Preparing $STUDENT_EMAIL for the clickable student flow"
  reset_demo

  # Release any live request from a previous run, then make the unit eligible
  # for the current ISO week and the 7-day rule.
  psql_housing -c "
    UPDATE cleaning_requests
       SET status = 'cancelled'
     WHERE student_id = $STUDENT_ID
       AND status IN ('pending', 'scheduled');" >/dev/null

  local unit_id stay_id
  unit_id="$(
    psql_housing -c "
      SELECT dorm_unit_id
      FROM stays
      WHERE student_id = $STUDENT_ID
        AND status = 'active'
      ORDER BY id DESC
      LIMIT 1;"
  )"

  if [[ -z "$unit_id" ]]; then
    unit_id="$(
      psql_housing -c "
        SELECT du.id
        FROM dorm_units du
        WHERE du.unit_type IN ('room', 'apart')
          AND NOT EXISTS (
            SELECT 1 FROM stays s
             WHERE s.dorm_unit_id = du.id
               AND s.status IN ('planned', 'active')
          )
        ORDER BY du.id
        LIMIT 1;"
    )"
    [[ -n "$unit_id" ]] || fail "no free living unit for $STUDENT_EMAIL"
    stay_id="$(
      psql_housing -c "
        INSERT INTO stays (student_id, dorm_unit_id, start_date, end_date, status, assigned_by)
        VALUES ($STUDENT_ID, $unit_id, '$PLAN_DATE'::date, '$PLAN_DATE'::date + 30, 'active', $SUPERVISOR_ID)
        RETURNING id;"
    )"
    ok "created active stay $stay_id on unit $unit_id"
  fi

  # The weekly quota and the 7-day rule must not block the demo request.
  psql_housing -c "
    UPDATE cleaning_requests
       SET status = 'cancelled'
     WHERE dorm_unit_id = $unit_id
       AND year = extract(isoyear from '$PLAN_DATE'::date)::int
       AND iso_week = extract(week from '$PLAN_DATE'::date)::int
       AND status <> 'cancelled';" >/dev/null
  psql_housing -c "
    UPDATE dorm_units SET last_cleaned_at = NULL WHERE id = $unit_id;" >/dev/null

  ok "student unit=$unit_id is eligible"
  echo ""
  echo "Next steps:"
  echo "  1. make demo-up                      # demo calendar rules (book today)"
  echo "  2. log in as $STUDENT_EMAIL / $STUDENT_PASSWORD"
  echo "  3. open /cleaning/request and submit"
  echo "  4. make demo-schedule                # write today's plan"
  echo "  5. log in as $WORKER_EMAIL / Worker@123456 and complete the task"
  echo "  6. retry the student request: the 7-day rule returns 409"
  echo ""
}

schedule_demo() {
  local scheduled
  scheduled="$(psql_housing -c "SELECT count(*) FROM cleaning_requests WHERE scheduled_date = '$PLAN_DATE'::date AND status = 'scheduled';")"
  if [[ "${scheduled:-0}" -gt 0 ]]; then
    fail "$scheduled requests are already scheduled for $PLAN_DATE; run make demo-reset first (rewriting the plan would orphan their tasks)"
  fi

  log "Rebuilding today's plan from the current pending requests"
  delete_today_plan
  run_scheduler
  assign_student_shift_to_worker
  assign_busiest_shift_to_worker
}

print_summary() {
  log "Summary"

  echo "Requests:"
  psql_housing -c "
    SELECT status, count(*)
    FROM cleaning_requests
    WHERE student_id >= $DEMO_BASE
      AND student_id < $DEMO_BASE + $DEMO_RANGE
    GROUP BY status
    ORDER BY status;" |
    while IFS='|' read -r status count; do
      printf '  %-12s %s\n' "$status" "$count"
    done

  echo "Slot ratio:"
  echo "  requested : $SLOT_RATIO (morning/afternoon)"
  local m_acc=0 m_tot=0 a_acc=0 a_tot=0
  while IFS='|' read -r slot accepted total; do
    case "$slot" in
      morning) m_acc="$accepted"; m_tot="$total" ;;
      afternoon) a_acc="$accepted"; a_tot="$total" ;;
    esac
  done < <(psql_housing -c "
    SELECT slot,
           count(*) FILTER (WHERE status = 'scheduled') AS accepted,
           count(*) AS total
    FROM cleaning_requests
    WHERE student_id >= $DEMO_BASE
      AND student_id < $DEMO_BASE + $DEMO_RANGE
      AND scheduled_date = '$PLAN_DATE'::date
    GROUP BY slot
    ORDER BY slot;")
  local m_pct a_pct
  m_pct="$(LC_ALL=C awk -v a="$m_acc" -v t="$m_tot" 'BEGIN { if (t > 0) printf "%.1f", a/t*100; else printf "0.0" }')"
  a_pct="$(LC_ALL=C awk -v a="$a_acc" -v t="$a_tot" 'BEGIN { if (t > 0) printf "%.1f", a/t*100; else printf "0.0" }')"
  printf '  accepted  : morning %s/%s (%s%%) | afternoon %s/%s (%s%%)\n' \
    "$m_acc" "$m_tot" "$m_pct" "$a_acc" "$a_tot" "$a_pct"

  echo "Plan:"
  psql_housing -c "
    SELECT
      (SELECT count(*) FROM cleaning_shifts
        WHERE shift_date = '$PLAN_DATE'::date AND campus_id = $CAMPUS_ID) AS shifts,
      (SELECT count(*) FROM cleaning_tasks t
        JOIN cleaning_shifts s ON s.id = t.shift_id
        WHERE s.shift_date = '$PLAN_DATE'::date AND s.campus_id = $CAMPUS_ID) AS tasks;" |
    while IFS='|' read -r shifts tasks; do
      printf '  %s half-day shifts, %s tasks (distribution=%s)\n' "$shifts" "$tasks" "$DISTRIBUTION"
    done

  echo "Top operators:"
  psql_housing -c "
    SELECT s.operator_id, count(t.id) AS tasks
    FROM cleaning_shifts s
    JOIN cleaning_tasks t ON t.shift_id = s.id
    WHERE s.shift_date = '$PLAN_DATE'::date
      AND s.campus_id = $CAMPUS_ID
    GROUP BY s.operator_id
    ORDER BY tasks DESC, s.operator_id
    LIMIT 5;" |
    while IFS='|' read -r operator_id tasks; do
      email="$(psql_identity -c "SELECT email FROM users WHERE id = $operator_id;" < /dev/null)"
      printf '  %-30s %s tasks\n' "${email:-operator $operator_id}" "$tasks"
    done

  echo ""
  echo "Demo worker:"
  psql_housing -c "
    SELECT count(DISTINCT s.id), count(t.id)
    FROM cleaning_shifts s
    LEFT JOIN cleaning_tasks t ON t.shift_id = s.id
    WHERE s.shift_date = '$PLAN_DATE'::date
      AND s.operator_id = $WORKER_ID;" |
    while IFS='|' read -r shifts tasks; do
      printf '  %s: %s shifts, %s tasks\n' "$WORKER_EMAIL" "$shifts" "$tasks"
    done

  echo ""
  echo "Demo accounts:"
  echo "  Student      $STUDENT_EMAIL       $STUDENT_PASSWORD   /cleaning/request"
  echo "  Operator     worker@campus.ma         Worker@123456    /housekeeper"
  echo "  Supervisor   supervisor@campus.ma     Supervisor@123456 /housekeepersupervisor"
  echo ""
  echo "Verbose plan: $ROOT/plan.txt"
  echo "Student UI demo mode: make demo-up   (housing restarts with demo calendar rules)"
  echo "Reset:                make demo-reset"
}

main() {
  cd "$ROOT"

  case "$DISTRIBUTION" in
    spread|concentrated) ;;
    *) fail "unknown DISTRIBUTION '$DISTRIBUTION' (allowed: spread|concentrated)" ;;
  esac

  [[ "$SLOT_RATIO" == *"/"* ]] || fail "SLOT_RATIO must look like 50/50 (morning/afternoon)"
  MORNING_PERCENT="${SLOT_RATIO%%/*}"
  AFTERNOON_PERCENT="${SLOT_RATIO##*/}"
  [[ "$MORNING_PERCENT" =~ ^[0-9]+$ ]] || fail "SLOT_RATIO morning part is not an integer: '$MORNING_PERCENT'"
  [[ "$AFTERNOON_PERCENT" =~ ^[0-9]+$ ]] || fail "SLOT_RATIO afternoon part is not an integer: '$AFTERNOON_PERCENT'"
  if (( MORNING_PERCENT + AFTERNOON_PERCENT != 100 )); then
    fail "SLOT_RATIO must sum to 100 (got $MORNING_PERCENT/$AFTERNOON_PERCENT)"
  fi

  resolve_ids

  case "$MODE" in
    reset)
      reset_demo
      ;;
    seed)
      reset_demo
      seed_demo
      run_scheduler
      assign_busiest_shift_to_worker
      print_summary
      ;;
    student)
      prepare_student
      ;;
    schedule)
      schedule_demo
      ;;
    *)
      fail "unknown mode '$MODE' (seed|reset|student|schedule)"
      ;;
  esac
}

main "$@"
