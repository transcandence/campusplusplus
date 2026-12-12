-- The daily closer cancels shifts whose date has passed and that still have
-- pending work. A cancelled shift is terminal: it is never written by the
-- scheduler (which only creates planned shifts) and cannot be reassigned.
--
-- PostgreSQL does not allow a new enum value to be used in the same
-- transaction that adds it, so this migration only adds the value.
ALTER TYPE cleaning_shift_status
    ADD VALUE IF NOT EXISTS 'cancelled' AFTER 'in_progress';
