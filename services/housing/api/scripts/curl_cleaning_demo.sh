#!/usr/bin/env bash
#
# End-to-end curl demo for the 7 cleaning/assignment endpoints.
#
# It resets the operational housing fixtures with dev_seed.sh, logs in as the
# seeded users, and calls each endpoint through the API gateway.
#
# WARNING: dev_seed.sh truncates stays/requests/shifts/tasks/assignments.
# Never run this against a database you care about.
#
# Usage:
#   bash services/housing/api/scripts/curl_cleaning_demo.sh
#   GATEWAY_URL=http://localhost:8080 bash services/housing/api/scripts/curl_cleaning_demo.sh

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/../../../.." && pwd)"
COMPOSE=(docker compose -f "$ROOT/infra/compose/docker-compose.yml")
GATEWAY_URL="${GATEWAY_URL:-http://localhost:8080}"

psql_identity() {
  "${COMPOSE[@]}" exec -T postgres psql -U campus -d campus_identity -tAc "$1"
}

psql_housing() {
  "${COMPOSE[@]}" exec -T postgres psql -U campus -d campus_housing -tAc "$1"
}

login() {
  curl -s -X POST "$GATEWAY_URL/api/v1/identity/auth/login" \
    -H 'Content-Type: application/json' \
    -d "{\"email\":\"$1\",\"password\":\"$2\"}" \
    | python3 -c 'import sys,json; print(json.load(sys.stdin).get("accessToken",""))'
}

call() {
  local expected="$1" method="$2" path="$3" token="$4" body="${5:-}"
  local tmp code
  tmp="$(mktemp)"

  if [[ -n "$body" ]]; then
    code="$(curl -s -o "$tmp" -w '%{http_code}' -X "$method" "$GATEWAY_URL$path" \
      -H "Authorization: Bearer $token" \
      -H 'Content-Type: application/json' \
      -d "$body")"
  else
    code="$(curl -s -o "$tmp" -w '%{http_code}' -X "$method" "$GATEWAY_URL$path" \
      -H "Authorization: Bearer $token")"
  fi

  printf '%-6s %-55s -> HTTP %s\n' "$method" "$path" "$code"
  if [[ "$code" != "$expected" ]]; then
    echo "expected HTTP $expected, got $code"
    cat "$tmp"
    rm -f "$tmp"
    exit 1
  fi

  cat "$tmp"
  echo
  rm -f "$tmp"
}

# Reset operational fixtures (inventory is preserved).
bash "$SCRIPT_DIR/dev_seed.sh" >/dev/null

WORKER_ID="$(psql_identity "select id from users where email='worker@campus.ma'")"
RESIDENCE_ID="$(psql_housing "select id from residences where code='2'")"
TASK_ID="$(psql_housing "
  select t.id
  from cleaning_tasks t
  join cleaning_shifts s on s.id = t.shift_id
  where s.operator_id = $WORKER_ID
    and t.task_order = 1
    and t.status = 'pending'
  order by t.id
  limit 1")"

STUDENT_TOKEN="$(login sara.benali@campus.ma 'Sara@benali1234')"
WORKER_TOKEN="$(login worker@campus.ma 'Worker@123456')"
MANAGER_TOKEN="$(login manager@campus.ma 'Manager@123456')"
SUPERVISOR_TOKEN="$(login supervisor@campus.ma 'Supervisor@123456')"

if [[ -z "$STUDENT_TOKEN" || -z "$WORKER_TOKEN" || -z "$MANAGER_TOKEN" || -z "$SUPERVISOR_TOKEN" ]]; then
  echo "login failed; is the identity service up and seeded?" >&2
  exit 1
fi

TOMORROW="$(date -d '+1 day' +%F)"
TODAY="$(date +%F)"

echo "worker_id=$WORKER_ID residence_id=$RESIDENCE_ID task_id=$TASK_ID"
echo

call 201 POST "/api/v1/housing/cleaning-requests" "$STUDENT_TOKEN" \
  "{\"slot\":\"morning\",\"scheduledDate\":\"$TOMORROW\"}"

call 200 GET "/api/v1/housing/me/cleaning-requests" "$STUDENT_TOKEN"

call 200 GET "/api/v1/housing/me/shifts?date=$TODAY" "$WORKER_TOKEN"

call 200 GET "/api/v1/housing/cleaning-tasks" "$WORKER_TOKEN"

call 200 GET "/api/v1/housing/cleaning-tasks" "$SUPERVISOR_TOKEN"

call 200 POST "/api/v1/housing/cleaning-tasks/$TASK_ID/start" "$WORKER_TOKEN"

call 200 POST "/api/v1/housing/cleaning-tasks/$TASK_ID/complete" "$WORKER_TOKEN"

call 201 POST "/api/v1/housing/housekeeper-assignments" "$MANAGER_TOKEN" \
  "{\"userId\":$WORKER_ID,\"residenceId\":$RESIDENCE_ID}"

echo "OK: the 7 endpoints responded as expected."
