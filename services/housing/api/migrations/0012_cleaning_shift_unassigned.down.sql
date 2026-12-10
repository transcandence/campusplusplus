-- 0012_cleaning_shift_unassigned.down.sql
--
-- Restoring NOT NULL is only possible when every shift has an operator.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM cleaning_shifts WHERE operator_id IS NULL) THEN
        RAISE EXCEPTION
            'cannot restore NOT NULL: unassigned cleaning shifts exist';
    END IF;
END $$;

ALTER TABLE cleaning_shifts ALTER COLUMN operator_id SET NOT NULL;

COMMENT ON COLUMN cleaning_shifts.operator_id IS
  'UserID of Housekeeper Operator';
