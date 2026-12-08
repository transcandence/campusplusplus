-- 0008_remove_staff_role.up.sql
-- Removes the `staff` value from user_role. Staff is no longer a supported role.
-- Adds `housing_operator` to worker_role.
--
-- Safety: refuses to run if any user currently has role='staff'.
-- Handle/convert those rows before applying this migration.

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM users WHERE role::text = 'staff') THEN
        RAISE EXCEPTION 'Cannot remove staff role: users.role=staff rows exist. Reassign them before migrating.';
    END IF;
END
$$;

ALTER TYPE user_role RENAME TO user_role_old;

CREATE TYPE user_role AS ENUM (
    'student', 'admin', 'guest', 'worker'
);

ALTER TABLE users ALTER COLUMN role DROP DEFAULT;
ALTER TABLE users DROP CONSTRAINT IF EXISTS users_worker_role_ck;
ALTER TABLE users
    ALTER COLUMN role TYPE user_role
    USING role::text::user_role;
ALTER TABLE users
    ALTER COLUMN role SET DEFAULT 'student'::user_role;
ALTER TABLE users
    ADD CONSTRAINT users_worker_role_ck CHECK (
        (role = 'worker' AND worker_role IS NOT NULL)
        OR
        (role <> 'worker' AND worker_role IS NULL)
    );

DROP TYPE user_role_old;

ALTER TYPE worker_role ADD VALUE 'housing_operator';
