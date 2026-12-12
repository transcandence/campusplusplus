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
	const cooldownQ = `
		SELECT EXISTS (
			SELECT 1
			FROM email_verification_tokens
			WHERE user_id = $1
			  AND created_at > NOW() - $2::interval
		)
	`
	var inCooldown bool
	if err := tx.QueryRow(ctx, cooldownQ, userID, cooldown.String()).Scan(&inCooldown); err != nil {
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
