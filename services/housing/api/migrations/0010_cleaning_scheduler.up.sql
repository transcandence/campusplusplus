-- 0010_cleaning_scheduler.up.sql
--
-- Prepares the housing schema for the cleaning scheduler (algo2).
--
-- 1. A cleaning shift belongs to one residence (the scheduler packs per
--    residence; campus alone is not enough).
-- 2. A cleaning task knows its half-day block and its planned timing, so the
--    plan is executable and the travel is auditable.
-- 3. A dorm unit remembers when it was last cleaned, which drives both the
--    7-day booking rule and the alpha backlog allocation.
-- 4. The ISO-week quota is replaced by two simpler, more faithful rules:
--      a. one live request per unit at a time (no double booking);
--      b. refuse a request when the unit was cleaned less than 7 days ago
--         (enforced in the service, from last_cleaned_at).

BEGIN;

-- 1. Shift -> residence.
ALTER TABLE cleaning_shifts
    ADD COLUMN residence_id INTEGER REFERENCES residences(id) ON DELETE RESTRICT;

COMMENT ON COLUMN cleaning_shifts.residence_id IS
    'Residence the operator works in for this shift.';

-- 2. Task -> block, planned timing, travel.
ALTER TABLE cleaning_tasks
    ADD COLUMN block              cleaning_slot NOT NULL DEFAULT 'morning',
    ADD COLUMN planned_start_time TIME,
    ADD COLUMN planned_end_time   TIME,
    ADD COLUMN travel_seconds     INTEGER NOT NULL DEFAULT 0;

COMMENT ON COLUMN cleaning_tasks.block IS
    'Half-day block the task belongs to: morning or afternoon.';
COMMENT ON COLUMN cleaning_tasks.planned_start_time IS
    'Planned start of the task inside its block (08:00-12:00 or 13:00-17:00).';
COMMENT ON COLUMN cleaning_tasks.planned_end_time IS
    'Planned end of the task inside its block.';
COMMENT ON COLUMN cleaning_tasks.travel_seconds IS
    'Estimated walking time before this task, in seconds.';

-- 3. Unit -> last cleaning time (drives the 7-day rule and alpha backlog).
ALTER TABLE dorm_units
    ADD COLUMN last_cleaned_at TIMESTAMPTZ;

COMMENT ON COLUMN dorm_units.last_cleaned_at IS
    'When the unit was last cleaned (set when a cleaning task is completed).';

-- 4. Replace the ISO-week quota with one live request per unit.
DROP INDEX IF EXISTS uq_unit_weekly_cleaning_quota;

CREATE UNIQUE INDEX uq_unit_one_live_request
    ON cleaning_requests (dorm_unit_id)
    WHERE status IN ('pending', 'scheduled');

COMMENT ON INDEX uq_unit_one_live_request IS
    'A unit can have at most one live cleaning request (pending or scheduled). '
    'Completed, cancelled and rejected requests release the slot.';

COMMIT;
