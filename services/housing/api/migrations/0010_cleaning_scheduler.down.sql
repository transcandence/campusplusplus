-- 0010_cleaning_scheduler.down.sql
--
-- Reverts 0010: removes the scheduler columns and restores the ISO-week quota.

BEGIN;

DROP INDEX IF EXISTS uq_unit_one_live_request;

CREATE UNIQUE INDEX uq_unit_weekly_cleaning_quota
    ON cleaning_requests (dorm_unit_id, year, iso_week)
    WHERE status NOT IN ('cancelled', 'rejected');

ALTER TABLE dorm_units
    DROP COLUMN IF EXISTS last_cleaned_at;

ALTER TABLE cleaning_tasks
    DROP COLUMN IF EXISTS travel_seconds,
    DROP COLUMN IF EXISTS planned_end_time,
    DROP COLUMN IF EXISTS planned_start_time,
    DROP COLUMN IF EXISTS block;

ALTER TABLE cleaning_shifts
    DROP COLUMN IF EXISTS residence_id;

COMMIT;
