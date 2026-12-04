-- Keep btree_gist: other constraints or future migrations may rely on it.
ALTER TABLE stays
    DROP CONSTRAINT IF EXISTS ex_student_stay_overlap;
