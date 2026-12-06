-- Rollback: 0007_admin_user_management

DROP INDEX IF EXISTS idx_users_role_status_created;
DROP INDEX IF EXISTS idx_users_not_deleted;

ALTER TABLE users
    DROP COLUMN IF EXISTS deleted_at;
