-- 0012_cleaning_shift_unassigned.up.sql
--
-- A planned shift may exist without an operator: the housekeeper supervisor can
-- unassign the current operator and reassign another one later. The shift and
-- its tasks are kept; only operator_id becomes nullable.
ALTER TABLE cleaning_shifts ALTER COLUMN operator_id DROP NOT NULL;

COMMENT ON COLUMN cleaning_shifts.operator_id IS
  'Identity user id of the operator, NULL while the shift is unassigned.';
