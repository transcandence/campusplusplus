-- 0011_split_shifts_by_block.up.sql
--
-- A cleaning shift becomes one operator HALF-DAY (morning or afternoon) instead
-- of one operator-day. Each row therefore carries exactly one residence and one
-- block, which lets the scheduler pair a morning in one residence with an
-- afternoon in another.
--
-- The migration is deliberately non-destructive:
--   * no existing shift row is deleted;
--   * the original row id is kept for the morning block (or for the only block
--     of the day);
--   * only the missing afternoon rows of mixed days are inserted.
-- cleaning_tasks.shift_id has ON DELETE CASCADE, so deleting rows would destroy
-- tasks. We never do that here: tasks are re-pointed first.
--
-- It requires the shift table to be non-empty-safe (no taskless shifts). Any
-- taskless shift is removed first: it carries no tasks, so no cascade happens.

BEGIN;

-- Audit timestamps must not be bumped on every existing row.
ALTER TABLE cleaning_shifts DISABLE TRIGGER trg_cleaning_shifts_updated_at;

ALTER TABLE cleaning_shifts ADD COLUMN block cleaning_slot;

-- 1. Remove taskless shifts (nothing references them, so no cascade).
DELETE FROM cleaning_shifts s
WHERE NOT EXISTS (
    SELECT 1 FROM cleaning_tasks t WHERE t.shift_id = s.id
);

-- 2. Derive the residence for legacy rows that have none, from their tasks.
UPDATE cleaning_shifts s
SET residence_id = x.residence_id
FROM (
    SELECT t.shift_id, min(r.id) AS residence_id
    FROM cleaning_tasks t
    JOIN dorm_units du ON du.id = t.dorm_unit_id
    JOIN floors f      ON f.id = du.floor_id
    JOIN buildings b   ON b.id = f.building_id
    JOIN residences r  ON r.id = b.residence_id
    GROUP BY t.shift_id
) x
WHERE s.id = x.shift_id
  AND s.residence_id IS NULL;

-- 3. Flag which blocks each legacy day actually holds.
ALTER TABLE cleaning_shifts ADD COLUMN legacy_has_morning   BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE cleaning_shifts ADD COLUMN legacy_has_afternoon BOOLEAN NOT NULL DEFAULT false;

UPDATE cleaning_shifts s
SET legacy_has_morning = EXISTS (
        SELECT 1 FROM cleaning_tasks t
        WHERE t.shift_id = s.id AND t.block = 'morning'
    ),
    legacy_has_afternoon = EXISTS (
        SELECT 1 FROM cleaning_tasks t
        WHERE t.shift_id = s.id AND t.block = 'afternoon'
    );

-- 4. The legacy row becomes the morning row, or the afternoon row when that is
--    its only block.
UPDATE cleaning_shifts
SET block = 'morning', start_time = TIME '08:00', end_time = TIME '12:00'
WHERE legacy_has_morning OR NOT legacy_has_afternoon;

UPDATE cleaning_shifts
SET block = 'afternoon', start_time = TIME '13:00', end_time = TIME '17:00'
WHERE legacy_has_afternoon AND NOT legacy_has_morning;

-- 5. Mixed days need an extra afternoon row. legacy_shift_id maps the new row
--    back to the legacy row so its afternoon tasks can be re-pointed.
ALTER TABLE cleaning_shifts ADD COLUMN legacy_shift_id INTEGER;

INSERT INTO cleaning_shifts
    (operator_id, supervisor_id, campus_id, shift_date,
     start_time, end_time, status, residence_id, block, created_at, legacy_shift_id)
SELECT operator_id, supervisor_id, campus_id, shift_date,
       TIME '13:00', TIME '17:00', status, residence_id, 'afternoon',
       created_at, id
FROM cleaning_shifts
WHERE legacy_has_morning AND legacy_has_afternoon;

UPDATE cleaning_tasks ct
SET shift_id = ns.id
FROM cleaning_shifts ns
WHERE ns.legacy_shift_id = ct.shift_id
  AND ct.block = 'afternoon';

-- 6. Guard rails: refuse to commit on any inconsistency.
DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM cleaning_tasks ct
        JOIN cleaning_shifts s ON s.id = ct.shift_id
        WHERE s.block IS DISTINCT FROM ct.block
    ) THEN
        RAISE EXCEPTION 'task/shift block mismatch after split';
    END IF;

    IF EXISTS (
        SELECT 1 FROM cleaning_shifts WHERE residence_id IS NULL OR block IS NULL
    ) THEN
        RAISE EXCEPTION 'shift without residence or block after split';
    END IF;

    IF EXISTS (
        SELECT 1 FROM cleaning_shifts
        GROUP BY operator_id, shift_date, block
        HAVING count(*) > 1
    ) THEN
        RAISE EXCEPTION 'duplicate (operator, date, block) after split';
    END IF;

    IF EXISTS (
        SELECT 1 FROM cleaning_tasks t
        LEFT JOIN cleaning_shifts s ON s.id = t.shift_id
        WHERE s.id IS NULL
    ) THEN
        RAISE EXCEPTION 'orphan task after split';
    END IF;
END $$;

-- 7. Drop the temporary columns.
ALTER TABLE cleaning_shifts
    DROP COLUMN legacy_shift_id,
    DROP COLUMN legacy_has_morning,
    DROP COLUMN legacy_has_afternoon;

-- 8. Final shape.
ALTER TABLE cleaning_shifts ALTER COLUMN block SET NOT NULL;
ALTER TABLE cleaning_shifts ALTER COLUMN residence_id SET NOT NULL;

ALTER TABLE cleaning_shifts DROP CONSTRAINT ck_shift_operating_hours;
ALTER TABLE cleaning_shifts ADD CONSTRAINT ck_shift_block_hours CHECK (
    (block = 'morning'   AND start_time = TIME '08:00' AND end_time = TIME '12:00') OR
    (block = 'afternoon' AND start_time = TIME '13:00' AND end_time = TIME '17:00')
);

CREATE UNIQUE INDEX uq_cleaning_shifts_operator_block
    ON cleaning_shifts (operator_id, shift_date, block);

COMMENT ON COLUMN cleaning_shifts.block IS
    'Half-day block: one shift row per operator and block.';
COMMENT ON COLUMN cleaning_shifts.residence_id IS
    'Residence the operator works in for this half-day.';

ALTER TABLE cleaning_shifts ENABLE TRIGGER trg_cleaning_shifts_updated_at;

COMMIT;
