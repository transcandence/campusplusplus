-- 0010_email_verification.up.sql
--
-- Email verification for student self-registration.
-- Stores only token hashes (raw token is sent by email once).

CREATE TABLE IF NOT EXISTS email_verification_tokens (
    id          BIGSERIAL PRIMARY KEY,
    user_id     BIGINT      NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash  BYTEA       NOT NULL UNIQUE,
    expires_at  TIMESTAMPTZ NOT NULL,
    consumed_at TIMESTAMPTZ NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_email_verification_tokens_user_id
    ON email_verification_tokens (user_id);

CREATE INDEX IF NOT EXISTS idx_email_verification_tokens_active_user
    ON email_verification_tokens (user_id, created_at DESC)
    WHERE consumed_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_email_verification_tokens_expires_at
    ON email_verification_tokens (expires_at);

-- Supports cleanup lookup for pending self-registered students only.
CREATE INDEX IF NOT EXISTS idx_users_pending_student_created_at
    ON users (created_at)
    WHERE status = 'pending_verification'
      AND role = 'student'
      AND deleted_at IS NULL;
