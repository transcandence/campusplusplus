-- 0008_remove_staff_role.down.sql
-- Reverses 0008: restores `staff` to user_role and removes `housing_operator`
-- from worker_role.
--
-- Safety: refuses to run if any user currently has worker_role='housing_operator'.

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM users WHERE worker_role::text = 'housing_operator') THEN
        RAISE EXCEPTION 'Cannot remove housing_operator worker_role: rows exist. Reassign them before migrating down.';
    END IF;
END
$$;

ALTER TYPE worker_role RENAME TO worker_role_old;

CREATE TYPE worker_role AS ENUM (
    'housing_manager',
    'housekeeper_supervisor',
    'housekeeper_operator'
);

ALTER TABLE users DROP CONSTRAINT IF EXISTS users_worker_role_ck;
ALTER TABLE users
    ALTER COLUMN worker_role TYPE worker_role
    USING worker_role::text::worker_role;
ALTER TABLE users
    ADD CONSTRAINT users_worker_role_ck CHECK (
        (role = 'worker' AND worker_role IS NOT NULL)
        OR
        (role <> 'worker' AND worker_role IS NULL)
    );

DROP TYPE worker_role_old;

ALTER TYPE user_role RENAME TO user_role_old;

CREATE TYPE user_role AS ENUM (
    'student', 'staff', 'admin', 'guest', 'worker'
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
