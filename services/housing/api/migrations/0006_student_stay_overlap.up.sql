-- A student can hold at most one stay in a non-terminal status at any time.
-- `planned` and `active` stays are the occupancies that matter for planning;
-- `cancelled` and `ended` stays must release their date range.
--
-- The range is half-open: [start_date, end_date). This matches the capacity
-- query in repository/stay.go (start_date < new_end AND end_date > new_start)
-- and allows a same-day handover: a stay ending on D does not occupy D, so a
-- new stay may start on D.
--
-- btree_gist provides the GiST equality operator for the integer student_id
-- column, which is required to combine it with the range overlap operator.
CREATE EXTENSION IF NOT EXISTS btree_gist;

-- Fail with an actionable message before adding the constraint if historical
-- rows already overlap. The operator must resolve these first; the constraint
-- does not silently choose a winner.
DO $$
DECLARE
    conflict_count integer;
BEGIN
    SELECT count(*) INTO conflict_count
    FROM stays a
    JOIN stays b
      ON a.student_id = b.student_id
     AND a.id < b.id
    WHERE a.status IN ('planned', 'active')
      AND b.status IN ('planned', 'active')
      AND a.start_date < b.end_date
      AND b.start_date < a.end_date;

    IF conflict_count > 0 THEN
        RAISE EXCEPTION
            'cannot add ex_student_stay_overlap: % overlapping stay pair(s) exist; resolve them first',
            conflict_count;
    END IF;
END
$$;

ALTER TABLE stays
    ADD CONSTRAINT ex_student_stay_overlap
    EXCLUDE USING gist (
        student_id WITH =,
        daterange(start_date, end_date, '[)') WITH &&
    )
    WHERE (status IN ('planned', 'active'));

COMMENT ON CONSTRAINT ex_student_stay_overlap ON stays IS
    'A student cannot have two planned/active stays with overlapping [start_date, end_date) ranges.';
