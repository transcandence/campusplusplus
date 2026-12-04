-- Audit columns for the scheduler's rejection decision. rejected_by is an
-- Identity user id; NULL means the scheduler/system made the decision.
ALTER TABLE cleaning_requests
    ADD COLUMN IF NOT EXISTS rejected_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS rejected_by INTEGER,
    ADD COLUMN IF NOT EXISTS rejection_reason TEXT;

-- A rejected request no longer consumes the unit's weekly quota. Keep
-- cancelled in the predicate for backward compatibility with rows written
-- before the rejected status existed.
DROP INDEX IF EXISTS uq_unit_weekly_cleaning_quota;

CREATE UNIQUE INDEX uq_unit_weekly_cleaning_quota
    ON cleaning_requests (dorm_unit_id, year, iso_week)
    WHERE status NOT IN ('cancelled', 'rejected');

COMMENT ON INDEX uq_unit_weekly_cleaning_quota IS
    'Max one live cleaning request per unit and ISO week; cancelled/rejected rows release the slot.';
