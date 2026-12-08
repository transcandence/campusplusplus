-- 0011_split_shifts_by_block.down.sql
--
-- Merges each operator's half-day rows back into one operator-day row
-- (08:00-17:00) and restores the 0010 shape.
--
-- The merge is lossy when the morning and afternoon were in different
-- residences (possible once global pairing is enabled): the row keeps the
-- morning residence. Tasks are re-pointed before the extra rows are deleted so
-- the ON DELETE CASCADE on cleaning_tasks never fires.

BEGIN;

ALTER TABLE cleaning_shifts DISABLE TRIGGER trg_cleaning_shifts_updated_at;

-- Mark one row per operator/day to keep, preferring the morning row.
ALTER TABLE cleaning_shifts ADD COLUMN legacy_merge_keep BOOLEAN NOT NULL DEFAULT false;

WITH ranked AS (
    SELECT id,
           row_number() OVER (
               PARTITION BY operator_id, shift_date
               ORDER BY CASE block WHEN 'morning' THEN 0 ELSE 1 END, id
           ) AS rn
    FROM cleaning_shifts
)
UPDATE cleaning_shifts s
SET legacy_merge_keep = true
FROM ranked r
WHERE s.id = r.id
  AND r.rn = 1;

-- Re-point every task of a discarded half-day row to the kept day row.
UPDATE cleaning_tasks ct
SET shift_id = keep.id
FROM cleaning_shifts other
JOIN cleaning_shifts keep
  ON keep.operator_id = other.operator_id
 AND keep.shift_date  = other.shift_date
 AND keep.legacy_merge_keep
WHERE ct.shift_id = other.id
  AND NOT other.legacy_merge_keep;

-- Every task now points at a kept row, so deleting the extras cascades nothing.
DELETE FROM cleaning_shifts WHERE NOT legacy_merge_keep;

ALTER TABLE cleaning_shifts DROP COLUMN legacy_merge_keep;

-- Drop the block-specific hours check before widening the times back.
ALTER TABLE cleaning_shifts DROP CONSTRAINT ck_shift_block_hours;

UPDATE cleaning_shifts
SET start_time = TIME '08:00', end_time = TIME '17:00';

DROP INDEX IF EXISTS uq_cleaning_shifts_operator_block;

ALTER TABLE cleaning_shifts ADD CONSTRAINT ck_shift_operating_hours CHECK (
    start_time >= TIME '08:00' AND end_time <= TIME '17:00' AND end_time > start_time
);

ALTER TABLE cleaning_shifts DROP COLUMN block;
ALTER TABLE cleaning_shifts ALTER COLUMN residence_id DROP NOT NULL;

COMMENT ON COLUMN cleaning_shifts.residence_id IS
    'Residence the operator works in for this shift.';

ALTER TABLE cleaning_shifts ENABLE TRIGGER trg_cleaning_shifts_updated_at;

COMMIT;
