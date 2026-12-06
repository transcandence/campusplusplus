-- 0007_admin_user_management.up.sql
--
-- Admin user management (Advanced Permissions).
--
-- Soft delete: users are never hard-deleted, because sessions, outbox events,
-- housing stays, partner operators, and housekeeper assignments all reference
-- users.id. Instead we add `deleted_at`; a deleted user is excluded from the
-- admin list, cannot log in (the service sets status = 'suspended' at delete
-- time), and keeps its row for referential integrity and audit.
--
-- No BEGIN/COMMIT: golang-migrate runs each migration in a transaction.

ALTER TABLE users
    ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;

-- The common predicate for admin reads is `deleted_at IS NULL`.
CREATE INDEX IF NOT EXISTS idx_users_not_deleted
    ON users (id) WHERE deleted_at IS NULL;

-- The admin list endpoint filters by role + status and sorts by created_at.
CREATE INDEX IF NOT EXISTS idx_users_role_status_created
    ON users (role, status, created_at DESC) WHERE deleted_at IS NULL;
