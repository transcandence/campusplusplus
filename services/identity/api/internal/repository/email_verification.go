package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/transcandence/campusplusplus/services/identity/api/internal/model"
)

type EmailVerificationRepository struct {
	pool *pgxpool.Pool
}

func NewEmailVerificationRepository(pool *pgxpool.Pool) *EmailVerificationRepository {
	return &EmailVerificationRepository{pool: pool}
}

type PendingRegistration struct {
	UserID  int64
	Role    model.Role
	Status  model.Status
	Deleted bool
	Email   *string
}

func (r *EmailVerificationRepository) FindPendingStudentByEmail(
	ctx context.Context,
	email string,
) (*PendingRegistration, error) {
	const q = `
		SELECT id, role, status, deleted_at IS NOT NULL, email
		FROM users
		WHERE lower(email) = lower($1)
		LIMIT 1
	`
	var p PendingRegistration
	err := r.pool.QueryRow(ctx, q, email).Scan(&p.UserID, &p.Role, &p.Status, &p.Deleted, &p.Email)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, model.ErrUserNotFound
		}
		return nil, fmt.Errorf("find pending student by email: %w", err)
	}
	return &p, nil
}

func (r *EmailVerificationRepository) CreatePendingStudentWithVerification(
	ctx context.Context,
	user model.User,
	tokenHash []byte,
	expiresAt time.Time,
	userCreatedPayload []byte,
	verificationPayload []byte,
) (int64, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	const insertUser = `
		INSERT INTO users (
			first_name, last_name, email, phone_number,
			password_hash, affiliation, role, worker_role, gender,
			nationality, status, campus_id, created_at, updated_at
		)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,NOW(),NOW())
		RETURNING id
	`
	var userID int64
	if err := tx.QueryRow(ctx, insertUser,
		user.FirstName, user.LastName, user.Email, user.PhoneNumber,
		user.PasswordHash, user.Affiliation, user.Role, user.WorkerRole,
		user.Gender, user.Nationality, user.Status, user.CampusID,
	).Scan(&userID); err != nil {
		return 0, mapUserWriteError(err)
	}

	const insertToken = `
		INSERT INTO email_verification_tokens (user_id, token_hash, expires_at, created_at)
		VALUES ($1, $2, $3, NOW())
	`
	if _, err := tx.Exec(ctx, insertToken, userID, tokenHash, expiresAt); err != nil {
		return 0, fmt.Errorf("insert verification token: %w", err)
	}

	const insertOutbox = `
		INSERT INTO outbox_events (aggregate_id, event_type, payload, status)
		VALUES ($1, $2, $3, 'pending')
	`
	if _, err := tx.Exec(ctx, insertOutbox, userID, "user.created", string(userCreatedPayload)); err != nil {
		return 0, fmt.Errorf("insert user.created outbox: %w", err)
	}
	if _, err := tx.Exec(ctx, insertOutbox, userID, "user.email_verification_requested", string(verificationPayload)); err != nil {
		return 0, fmt.Errorf("insert verification outbox: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return userID, nil
}

func (r *EmailVerificationRepository) ReplacePendingStudentRegistration(
	ctx context.Context,
	userID int64,
	user model.User,
	tokenHash []byte,
	expiresAt time.Time,
	cooldown time.Duration,
	dailyCap int,
	verificationPayload []byte,
) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	const lockUser = `
		SELECT id
		FROM users
		WHERE id = $1
		  AND role = 'student'
		  AND status = 'pending_verification'
		  AND deleted_at IS NULL
		FOR UPDATE
	`
	var lockedID int64
	if err := tx.QueryRow(ctx, lockUser, userID).Scan(&lockedID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.ErrUserNotFound
		}
		return fmt.Errorf("lock pending user: %w", err)
	}

	if user.PhoneNumber != nil && *user.PhoneNumber != "" {
		const phoneConflict = `
			SELECT EXISTS (
				SELECT 1 FROM users
				WHERE phone_number = $1
				  AND id <> $2
				  AND deleted_at IS NULL
			)
		`
		var exists bool
		if err := tx.QueryRow(ctx, phoneConflict, *user.PhoneNumber, userID).Scan(&exists); err != nil {
			return fmt.Errorf("check phone conflict: %w", err)
		}
		if exists {
			return model.ErrUserAlreadyExists
		}
	}

	if err := enforceVerificationRateLimits(ctx, tx, userID, cooldown, dailyCap); err != nil {
		return err
	}

	const invalidateTokens = `
		UPDATE email_verification_tokens
		SET consumed_at = NOW()
		WHERE user_id = $1 AND consumed_at IS NULL
	`
	if _, err := tx.Exec(ctx, invalidateTokens, userID); err != nil {
		return fmt.Errorf("invalidate old verification tokens: %w", err)
	}

	const updateUser = `
		UPDATE users
		SET first_name = $2,
		    last_name = $3,
		    email = $4,
		    phone_number = $5,
		    password_hash = $6,
		    affiliation = $7,
		    role = 'student',
		    worker_role = NULL,
		    gender = $8,
		    nationality = $9,
		    status = 'pending_verification',
		    campus_id = $10,
		    updated_at = NOW(),
		    deleted_at = NULL
		WHERE id = $1
		  AND role = 'student'
		  AND status = 'pending_verification'
		  AND deleted_at IS NULL
	`
	tag, err := tx.Exec(ctx, updateUser,
		userID, user.FirstName, user.LastName, user.Email, user.PhoneNumber,
		user.PasswordHash, user.Affiliation, user.Gender, user.Nationality, user.CampusID,
	)
	if err != nil {
		return mapUserWriteError(err)
	}
	if tag.RowsAffected() == 0 {
		return model.ErrUserNotFound
	}

	const insertToken = `
		INSERT INTO email_verification_tokens (user_id, token_hash, expires_at, created_at)
		VALUES ($1, $2, $3, NOW())
	`
	if _, err := tx.Exec(ctx, insertToken, userID, tokenHash, expiresAt); err != nil {
		return fmt.Errorf("insert verification token: %w", err)
	}

	const insertOutbox = `
		INSERT INTO outbox_events (aggregate_id, event_type, payload, status)
		VALUES ($1, 'user.email_verification_requested', $2, 'pending')
	`
	if _, err := tx.Exec(ctx, insertOutbox, userID, string(verificationPayload)); err != nil {
		return fmt.Errorf("insert verification outbox: %w", err)
	}

	return tx.Commit(ctx)
}

func enforceVerificationRateLimits(ctx context.Context, tx pgx.Tx, userID int64, cooldown time.Duration, dailyCap int) error {
	cooldownSeconds := int64(cooldown.Seconds())
	if cooldownSeconds < 1 {
		cooldownSeconds = 1
	}

	const cooldownQ = `
		SELECT EXISTS (
			SELECT 1
			FROM email_verification_tokens
			WHERE user_id = $1
			  AND created_at > NOW() - ($2 * INTERVAL '1 second')
		)
	`
	var inCooldown bool
	if err := tx.QueryRow(ctx, cooldownQ, userID, cooldownSeconds).Scan(&inCooldown); err != nil {
		return fmt.Errorf("check verification cooldown: %w", err)
	}
	if inCooldown {
		return model.ErrVerificationCooldown
	}

	const capQ = `
		SELECT COUNT(*)
		FROM email_verification_tokens
		WHERE user_id = $1
		  AND created_at > NOW() - INTERVAL '24 hours'
	`
	var count int
	if err := tx.QueryRow(ctx, capQ, userID).Scan(&count); err != nil {
		return fmt.Errorf("check verification daily cap: %w", err)
	}
	if count >= dailyCap {
		return model.ErrVerificationDailyCap
	}
	return nil
}

func (r *EmailVerificationRepository) GetVerificationStateByTokenHash(
	ctx context.Context,
	tokenHash []byte,
) (*model.EmailVerificationState, error) {
	const q = `
		SELECT
			t.id, t.user_id, t.token_hash, t.expires_at, t.consumed_at,
			u.status, u.role, (u.deleted_at IS NOT NULL), u.password_hash,
			u.email, u.first_name, u.last_name
		FROM email_verification_tokens t
		JOIN users u ON u.id = t.user_id
		WHERE t.token_hash = $1
	`
	var s model.EmailVerificationState
	err := r.pool.QueryRow(ctx, q, tokenHash).Scan(
		&s.TokenID, &s.UserID, &s.TokenHash, &s.ExpiresAt, &s.ConsumedAt,
		&s.UserStatus, &s.UserRole, &s.UserDeleted, &s.PasswordHash,
		&s.Email, &s.FirstName, &s.LastName,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, model.ErrInvalidVerificationToken
		}
		return nil, fmt.Errorf("get verification state: %w", err)
	}
	return &s, nil
}

func (r *EmailVerificationRepository) ConsumeVerificationTokenAndActivateStudent(
	ctx context.Context,
	tokenID int64,
	userID int64,
	now time.Time,
) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// hello
	const lockUser = `
		SELECT status, role, (deleted_at IS NOT NULL)
		FROM users
		WHERE id = $1
		FOR UPDATE
	`
	var status model.Status
	var role model.Role
	var deleted bool
	if err := tx.QueryRow(ctx, lockUser, userID).Scan(&status, &role, &deleted); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.ErrInvalidVerificationToken
		}
		return fmt.Errorf("lock user for verification: %w", err)
	}
	if deleted || role != model.RoleStudent || status != model.StatusPendingVerification {
		return model.ErrInvalidVerificationToken
	}

	const lockToken = `
		SELECT expires_at, consumed_at
		FROM email_verification_tokens
		WHERE id = $1 AND user_id = $2
		FOR UPDATE
	`
	var expiresAt time.Time
	var consumedAt *time.Time
	if err := tx.QueryRow(ctx, lockToken, tokenID, userID).Scan(&expiresAt, &consumedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.ErrInvalidVerificationToken
		}
		return fmt.Errorf("lock verification token: %w", err)
	}
	if consumedAt != nil || !expiresAt.After(now) {
		return model.ErrInvalidVerificationToken
	}

	const activateUser = `
		UPDATE users
		SET status = 'active', updated_at = NOW()
		WHERE id = $1
		  AND role = 'student'
		  AND status = 'pending_verification'
		  AND deleted_at IS NULL
	`
	userTag, err := tx.Exec(ctx, activateUser, userID)
	if err != nil {
		return fmt.Errorf("activate verified user: %w", err)
	}
	if userTag.RowsAffected() != 1 {
		return model.ErrInvalidVerificationToken
	}

	const consumeToken = `
		UPDATE email_verification_tokens
		SET consumed_at = $2
		WHERE id = $1
		  AND user_id = $3
		  AND consumed_at IS NULL
	`
	tokenTag, err := tx.Exec(ctx, consumeToken, tokenID, now, userID)
	if err != nil {
		return fmt.Errorf("consume verification token: %w", err)
	}
	if tokenTag.RowsAffected() != 1 {
		return model.ErrInvalidVerificationToken
	}

	return tx.Commit(ctx)
}

func (r *EmailVerificationRepository) RotateResendVerificationToken(
	ctx context.Context,
	email string,
	tokenHash []byte,
	expiresAt time.Time,
	cooldown time.Duration,
	dailyCap int,
	verificationPayload []byte,
) (bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	const lockUser = `
		SELECT id, role, status, (deleted_at IS NOT NULL)
		FROM users
		WHERE lower(email) = lower($1)
		FOR UPDATE
	`
	var userID int64
	var role model.Role
	var status model.Status
	var deleted bool
	err = tx.QueryRow(ctx, lockUser, email).Scan(&userID, &role, &status, &deleted)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, fmt.Errorf("lock user for resend: %w", err)
	}
	if deleted || role != model.RoleStudent || status != model.StatusPendingVerification {
		return false, nil
	}

	if err := enforceVerificationRateLimits(ctx, tx, userID, cooldown, dailyCap); err != nil {
		if errors.Is(err, model.ErrVerificationCooldown) || errors.Is(err, model.ErrVerificationDailyCap) {
			return false, nil
		}
		return false, err
	}

	const invalidateTokens = `
		UPDATE email_verification_tokens
		SET consumed_at = NOW()
		WHERE user_id = $1 AND consumed_at IS NULL
	`
	if _, err := tx.Exec(ctx, invalidateTokens, userID); err != nil {
		return false, fmt.Errorf("invalidate old verification tokens: %w", err)
	}

	const insertToken = `
		INSERT INTO email_verification_tokens (user_id, token_hash, expires_at, created_at)
		VALUES ($1, $2, $3, NOW())
	`
	if _, err := tx.Exec(ctx, insertToken, userID, tokenHash, expiresAt); err != nil {
		return false, fmt.Errorf("insert verification token: %w", err)
	}

	const insertOutbox = `
		INSERT INTO outbox_events (aggregate_id, event_type, payload, status)
		VALUES ($1, 'user.email_verification_requested', $2, 'pending')
	`
	if _, err := tx.Exec(ctx, insertOutbox, userID, string(verificationPayload)); err != nil {
		return false, fmt.Errorf("insert verification outbox: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	return true, nil
}

func (r *EmailVerificationRepository) DeleteExpiredPendingStudentsWithTokens(
	ctx context.Context,
	now time.Time,
) (int, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	const selectExpired = `
		SELECT u.id, COALESCE(u.email::text, ''), u.first_name, u.last_name
		FROM users u
		WHERE u.role = 'student'
		  AND u.status = 'pending_verification'
		  AND u.deleted_at IS NULL
		  AND EXISTS (
		      SELECT 1 FROM email_verification_tokens t
		      WHERE t.user_id = u.id
		  )
		  AND (
		      SELECT t2.expires_at
		      FROM email_verification_tokens t2
		      WHERE t2.user_id = u.id
		      ORDER BY t2.created_at DESC, t2.id DESC
		      LIMIT 1
		  ) < $1
		FOR UPDATE OF u
	`
	rows, err := tx.Query(ctx, selectExpired, now)
	if err != nil {
		return 0, fmt.Errorf("select expired pending students: %w", err)
	}
	defer rows.Close()

	type expiredUser struct {
		id        int64
		email     string
		firstName string
		lastName  string
	}
	var users []expiredUser
	for rows.Next() {
		var u expiredUser
		if err := rows.Scan(&u.id, &u.email, &u.firstName, &u.lastName); err != nil {
			return 0, fmt.Errorf("scan expired pending student: %w", err)
		}
		users = append(users, u)
	}
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("iterate expired pending students: %w", err)
	}

	for _, u := range users {
		const insertOutbox = `
			INSERT INTO outbox_events (aggregate_id, event_type, payload, status)
			VALUES ($1, 'user.deleted', $2, 'pending')
		`
		payload := fmt.Sprintf(
			`{"userId":%d,"email":%q,"reason":"email_verification_expired"}`,
			u.id, u.email,
		)
		if _, err := tx.Exec(ctx, insertOutbox, u.id, payload); err != nil {
			return 0, fmt.Errorf("insert user.deleted outbox: %w", err)
		}

		const deleteUser = `
			DELETE FROM users
			WHERE id = $1
			  AND role = 'student'
			  AND status = 'pending_verification'
			  AND deleted_at IS NULL
		`
		if _, err := tx.Exec(ctx, deleteUser, u.id); err != nil {
			return 0, fmt.Errorf("delete expired pending student: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return len(users), nil
}
