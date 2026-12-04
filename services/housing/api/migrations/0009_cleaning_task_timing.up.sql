-- Record when an operator actually starts a cleaning task and how long it
-- took. started_at is stamped on pending -> in_progress; completed_at already
-- exists and is stamped on in_progress -> done. actual_duration_seconds is
-- computed in the same transaction as completed_at.
ALTER TABLE cleaning_tasks
    ADD COLUMN IF NOT EXISTS started_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS actual_duration_seconds INTEGER;

ALTER TABLE cleaning_tasks
    ADD CONSTRAINT ck_cleaning_task_duration_non_negative
    CHECK (actual_duration_seconds IS NULL OR actual_duration_seconds >= 0);

COMMENT ON COLUMN cleaning_tasks.started_at IS
    'When the operator moved the task to in_progress.';
COMMENT ON COLUMN cleaning_tasks.actual_duration_seconds IS
    'Seconds between started_at and completed_at; NULL when one of them is unknown.';
