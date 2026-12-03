-- The scheduler rejects requests it cannot accept (no capacity, no shift,
-- expired, stay ended). A rejected request is terminal and releases the
-- unit's weekly quota.
--
-- This migration only adds the enum value. PostgreSQL does not allow a new
-- enum value to be used in the same transaction that adds it, so the quota
-- index and audit columns are updated in 0008.
ALTER TYPE cleaning_request_status
    ADD VALUE IF NOT EXISTS 'rejected' AFTER 'cancelled';
