#!/usr/bin/env bash
#
# Dev-only operational fixtures on top of the real housing inventory:
#   - one active stay for sara in R2 (female_only, apartment 2A2-1);
#   - two operator shifts today;
#   - three cleaning tasks (including one for another operator).
#
# It does NOT truncate residences/buildings/floors/dorm_units, so it can be
# run after `make seed-housing` without destroying the inventory. It does
# truncate stays, cleaning requests, shifts, tasks and assignments.
#
# Prerequisites:
#   - compose postgres is up
#   - campus_housing exists and its migrations are applied
#   - identity has been seeded (sara, worker, supervisor, manager)
#
# Usage:
#   bash services/housing/api/scripts/dev_seed.sh

set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../../../.." && pwd)"
COMPOSE=(docker compose -f "$ROOT/infra/compose/docker-compose.yml")

psql_identity() {
  "${COMPOSE[@]}" exec -T postgres psql -U campus -d campus_identity -tAc "$1"
}

psql_housing() {
  "${COMPOSE[@]}" exec -T postgres psql -U campus -d campus_housing -v ON_ERROR_STOP=1 -tAc "$1"
}

STUDENT_ID="$(psql_identity "select id from users where email='sara.benali@campus.ma'")"
WORKER_ID="$(psql_identity "select id from users where email='worker@campus.ma'")"
SUPERVISOR_ID="$(psql_identity "select id from users where email='supervisor@campus.ma'")"
MANAGER_ID="$(psql_identity "select id from users where email='manager@campus.ma'")"
SHIFT_DATE="$(date +%F)"

if [[ -z "$STUDENT_ID" || -z "$WORKER_ID" || -z "$SUPERVISOR_ID" || -z "$MANAGER_ID" ]]; then
  echo "identity users missing; run: make seed-identity" >&2
  exit 1
fi

"${COMPOSE[@]}" exec -T postgres psql -U campus -d campus_housing -v ON_ERROR_STOP=1 >/dev/null <<SQL
-- Operational state only. Inventory is preserved.
TRUNCATE cleaning_tasks, cleaning_shifts, cleaning_requests, stays,
         housekeeper_assignments
RESTART IDENTITY CASCADE;

-- Make the script usable even if `make seed-housing` was not run.
INSERT INTO residences (campus_id, code, name, gender_policy)
SELECT id, '2', 'R2', 'female_only' FROM campuses WHERE code='rabat'
ON CONFLICT (campus_id, code) DO UPDATE
   SET name = EXCLUDED.name, gender_policy = EXCLUDED.gender_policy, updated_at = now();

INSERT INTO buildings (residence_id, code, name)
SELECT id, 'A', 'Building A' FROM residences WHERE code='2'
ON CONFLICT (residence_id, code) DO UPDATE
   SET name = EXCLUDED.name, updated_at = now();

INSERT INTO floors (building_id, floor_number)
SELECT id, 2 FROM buildings WHERE code='A' AND residence_id=(SELECT id FROM residences WHERE code='2')
ON CONFLICT (building_id, floor_number) DO UPDATE
   SET floor_number = EXCLUDED.floor_number;

INSERT INTO dorm_units (floor_id, unit_number, unit_type, capacity)
SELECT f.id, '1', 'apart', 4
FROM floors f
JOIN buildings b ON b.id=f.building_id
JOIN residences r ON r.id=b.residence_id
WHERE r.code='2' AND b.code='A' AND f.floor_number=2
ON CONFLICT (floor_id, unit_number) DO UPDATE
   SET unit_type = EXCLUDED.unit_type, capacity = EXCLUDED.capacity, updated_at = now();

INSERT INTO dorm_units (floor_id, unit_number, unit_type, capacity)
SELECT f.id, '2', 'apart', 4
FROM floors f
JOIN buildings b ON b.id=f.building_id
JOIN residences r ON r.id=b.residence_id
WHERE r.code='2' AND b.code='A' AND f.floor_number=2
ON CONFLICT (floor_id, unit_number) DO UPDATE
   SET unit_type = EXCLUDED.unit_type, capacity = EXCLUDED.capacity, updated_at = now();

INSERT INTO stays (student_id, dorm_unit_id, start_date, end_date, status, assigned_by)
SELECT $STUDENT_ID, id, CURRENT_DATE - 1, CURRENT_DATE + 30, 'active', $MANAGER_ID
FROM dorm_units WHERE code='2A2-1';

INSERT INTO cleaning_shifts (operator_id, supervisor_id, campus_id, shift_date)
SELECT $WORKER_ID, $SUPERVISOR_ID, (SELECT id FROM campuses WHERE code='rabat'), '$SHIFT_DATE'::date;

INSERT INTO cleaning_shifts (operator_id, supervisor_id, campus_id, shift_date)
SELECT 99, $SUPERVISOR_ID, (SELECT id FROM campuses WHERE code='rabat'), '$SHIFT_DATE'::date;

INSERT INTO cleaning_tasks (shift_id, dorm_unit_id, task_order, status)
SELECT s.id, u.id, 1, 'pending'
FROM cleaning_shifts s, dorm_units u
WHERE s.operator_id=$WORKER_ID AND s.shift_date='$SHIFT_DATE'::date AND u.code='2A2-1';

INSERT INTO cleaning_tasks (shift_id, dorm_unit_id, task_order, status)
SELECT s.id, u.id, 2, 'in_progress'
FROM cleaning_shifts s, dorm_units u
WHERE s.operator_id=$WORKER_ID AND s.shift_date='$SHIFT_DATE'::date AND u.code='2A2-2';

INSERT INTO cleaning_tasks (shift_id, dorm_unit_id, task_order, status)
SELECT s.id, u.id, 1, 'pending'
FROM cleaning_shifts s, dorm_units u
WHERE s.operator_id=99 AND s.shift_date='$SHIFT_DATE'::date AND u.code='2A2-2';
SQL

echo "housing fixtures ready (inventory preserved)"
echo "  student_id=$STUDENT_ID worker_id=$WORKER_ID supervisor_id=$SUPERVISOR_ID manager_id=$MANAGER_ID"
echo "  shift_date=$SHIFT_DATE"
psql_housing "select 'residence='||id from residences where code='2'"
psql_housing "select 'unit1='||id from dorm_units where code='2A2-1'"
psql_housing "select 'unit2='||id from dorm_units where code='2A2-2'"
psql_housing "select 'shift1='||id from cleaning_shifts where operator_id=$WORKER_ID and shift_date='$SHIFT_DATE'::date"
psql_housing "select 'shift2='||id from cleaning_shifts where operator_id=99 and shift_date='$SHIFT_DATE'::date"
psql_housing "select 'task1='||id from cleaning_tasks where shift_id=(select id from cleaning_shifts where operator_id=$WORKER_ID and shift_date='$SHIFT_DATE'::date) and task_order=1"
psql_housing "select 'task2='||id from cleaning_tasks where shift_id=(select id from cleaning_shifts where operator_id=$WORKER_ID and shift_date='$SHIFT_DATE'::date) and task_order=2"
psql_housing "select 'task3='||id from cleaning_tasks where shift_id=(select id from cleaning_shifts where operator_id=99 and shift_date='$SHIFT_DATE'::date) and task_order=1"
