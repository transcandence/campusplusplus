ALTER TABLE cleaning_tasks
    DROP CONSTRAINT IF EXISTS ck_cleaning_task_duration_non_negative;

ALTER TABLE cleaning_tasks
    DROP COLUMN IF EXISTS actual_duration_seconds,
    DROP COLUMN IF EXISTS started_at;
