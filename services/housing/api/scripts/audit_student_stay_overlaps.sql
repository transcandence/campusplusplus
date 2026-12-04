-- Pre-flight audit before applying migration 0006_student_stay_overlap.
--
-- Run against the housing database:
--
--   docker compose -f infra/compose/docker-compose.yml exec -T postgres \
--     psql -U campus -d campus_housing -f - \
--     < services/housing/api/scripts/audit_student_stay_overlaps.sql
--
-- Expected: 0 rows. Any row is a pair of planned/active stays for the same
-- student whose half-open [start_date, end_date) ranges overlap. Resolve the
-- pair (cancel, shorten, or re-date one stay) before running the migration;
-- otherwise migration 0006 aborts with a conflict count.
--
-- The same predicate is used by the exclusion constraint:
--   a.start_date < b.end_date AND b.start_date < a.end_date

SELECT
    a.id              AS stay_a,
    b.id              AS stay_b,
    a.student_id,
    a.status          AS status_a,
    b.status          AS status_b,
    a.dorm_unit_id    AS unit_a,
    b.dorm_unit_id    AS unit_b,
    a.start_date      AS start_a,
    a.end_date        AS end_a,
    b.start_date      AS start_b,
    b.end_date        AS end_b
FROM stays a
JOIN stays b
  ON a.student_id = b.student_id
 AND a.id < b.id
WHERE a.status IN ('planned', 'active')
  AND b.status IN ('planned', 'active')
  AND a.start_date < b.end_date
  AND b.start_date < a.end_date
ORDER BY a.student_id, a.start_date, a.id;

-- Quick count for CI/ops scripts.
SELECT count(*) AS overlapping_stay_pairs
FROM stays a
JOIN stays b
  ON a.student_id = b.student_id
 AND a.id < b.id
WHERE a.status IN ('planned', 'active')
  AND b.status IN ('planned', 'active')
  AND a.start_date < b.end_date
  AND b.start_date < a.end_date;
