-- Restore the old quota semantics. Convert rejected rows to cancelled first
-- so they do not collide with the old partial unique index.
UPDATE cleaning_requests
   SET status = 'cancelled'
 WHERE status = 'rejected';

DROP INDEX IF EXISTS uq_unit_weekly_cleaning_quota;

CREATE UNIQUE INDEX uq_unit_weekly_cleaning_quota
    ON cleaning_requests (dorm_unit_id, year, iso_week)
    WHERE status <> 'cancelled';

ALTER TABLE cleaning_requests
    DROP COLUMN IF EXISTS rejection_reason,
    DROP COLUMN IF EXISTS rejected_by,
    DROP COLUMN IF EXISTS rejected_at;
