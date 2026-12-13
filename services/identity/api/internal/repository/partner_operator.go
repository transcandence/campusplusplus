package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/transcandence/campusplusplus/services/identity/api/internal/model"
)

// PartnerOperatorRepository handles the partner roster and the operator
// accounts created through it.
type PartnerOperatorRepository struct {
	db *pgxpool.Pool
}

func NewPartnerOperatorRepository(db *pgxpool.Pool) *PartnerOperatorRepository {
	return &PartnerOperatorRepository{db: db}
}

const operatorColumns = `
	u.id, u.first_name, u.last_name, COALESCE(u.email::text, ''),
	u.phone_number, u.status, u.created_at
`

const revokeOperatorSessionsQuery = `
	UPDATE sessions
	   SET revoked_at = now(),
	       updated_at = now()
	 WHERE user_id = $1
	   AND revoked_at IS NULL
`

// CreateOperatorWithOutbox inserts a new worker user and its roster row for a
// company in one transaction, plus an outbox event. If either insert fails the
// whole thing rolls back, so a roster row never points at a missing user and a
// user never exists without a tenant.
func (r *PartnerOperatorRepository) CreateOperatorWithOutbox(
	ctx context.Context,
	companyID int64,
	user model.User,
	eventPayload []byte,
) (int64, time.Time, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return 0, time.Time{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	const insertUser = `
		INSERT INTO users (first_name, last_name, email, phone_number,
		password_hash, affiliation, role, worker_role, gender,
		nationality, status, campus_id, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, NOW(), NOW())
		RETURNING id, created_at
	`
	var userID int64
	var createdAt time.Time
	err = tx.QueryRow(ctx, insertUser,
		user.FirstName,
		user.LastName,
		user.Email,
		user.PhoneNumber,
		user.PasswordHash,
		user.Affiliation,
		user.Role,
		user.WorkerRole,
		user.Gender,
		user.Nationality,
		user.Status,
		user.CampusID,
	).Scan(&userID, &createdAt)
	if err != nil {
		return 0, time.Time{}, mapUserWriteError(err)
	}

	const insertRoster = `
		INSERT INTO partner_operators (user_id, company_id)
		VALUES ($1, $2)
	`
	if _, err := tx.Exec(ctx, insertRoster, userID, companyID); err != nil {
		return 0, time.Time{}, fmt.Errorf("adding operator to roster: %w", err)
	}

	const insertOutbox = `
		INSERT INTO outbox_events (aggregate_id, event_type, payload, status)
		VALUES ($1, 'operator.created', $2, 'pending')
	`
	if _, err := tx.Exec(ctx, insertOutbox, userID, string(eventPayload)); err != nil {
		return 0, time.Time{}, fmt.Errorf("writing operator outbox event: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, time.Time{}, err
	}
	return userID, createdAt, nil
}

// FindOperator returns an operator only if it belongs to companyID's active
// roster. A pointer to another tenant's operator is indistinguishable from a
// missing one, which is what keeps tenancy opaque.
func (r *PartnerOperatorRepository) FindOperator(ctx context.Context, companyID, userID int64) (*model.Operator, error) {
	const query = `
		SELECT ` + operatorColumns + `
		FROM users u
		JOIN partner_operators po ON po.user_id = u.id
		WHERE u.id = $1
		  AND po.company_id = $2
		  AND po.offboarded_at IS NULL
	`
	var op model.Operator
	err := r.db.QueryRow(ctx, query, userID, companyID).Scan(
		&op.ID, &op.FirstName, &op.LastName, &op.Email,
		&op.Phone, &op.Status, &op.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, model.ErrOperatorNotFound
		}
		return nil, fmt.Errorf("finding operator %d: %w", userID, err)
	}
	return &op, nil
}

// ListByCompany returns the operators on a company's active roster, newest
// first. Offboarded operators are excluded.
func (r *PartnerOperatorRepository) ListByCompany(ctx context.Context, companyID int64) ([]model.Operator, error) {
	const query = `
		SELECT ` + operatorColumns + `
		FROM users u
		JOIN partner_operators po ON po.user_id = u.id
		WHERE po.company_id = $1
		  AND po.offboarded_at IS NULL
		ORDER BY u.created_at DESC, u.id DESC
	`
	rows, err := r.db.Query(ctx, query, companyID)
	if err != nil {
		return nil, fmt.Errorf("listing operators for company %d: %w", companyID, err)
	}
	defer rows.Close()

	operators := make([]model.Operator, 0)
	for rows.Next() {
		var op model.Operator
		if err := rows.Scan(
			&op.ID, &op.FirstName, &op.LastName, &op.Email,
			&op.Phone, &op.Status, &op.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scanning operator: %w", err)
		}
		operators = append(operators, op)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating operators: %w", err)
	}
	return operators, nil
}

// UpdateOperator replaces an operator's profile. It only touches a user that is
// on companyID's active roster, so a cross-tenant id behaves like a missing one.
// When revokeSessions is true (a password rotation), the operator's active
// sessions are revoked in the same transaction.
func (r *PartnerOperatorRepository) UpdateOperator(
	ctx context.Context,
	companyID, userID int64,
	input model.OperatorUpdateInput,
	passwordHash *string,
	revokeSessions bool,
) (*model.Operator, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	const updateUser = `
		UPDATE users u
		   SET first_name    = $3,
		       last_name     = $4,
		       email         = $5::citext,
		       phone_number  = $6,
		       password_hash = COALESCE($7::text, u.password_hash),
		       updated_at    = now()
		 WHERE u.id = $1
		   AND EXISTS (
		       SELECT 1
		         FROM partner_operators po
		        WHERE po.user_id = u.id
		          AND po.company_id = $2
		          AND po.offboarded_at IS NULL
		   )
	`
	cmdTag, err := tx.Exec(ctx, updateUser,
		userID,
		companyID,
		input.FirstName,
		input.LastName,
		input.Email,
		input.Phone,
		passwordHash,
	)
	if err != nil {
		return nil, fmt.Errorf("updating operator %d: %w", userID, mapUserWriteError(err))
	}
	if cmdTag.RowsAffected() == 0 {
		return nil, model.ErrOperatorNotFound
	}

	if revokeSessions {
		if _, err := tx.Exec(ctx, revokeOperatorSessionsQuery, userID); err != nil {
			return nil, fmt.Errorf("revoking operator sessions: %w", err)
		}
	}

	payload, err := json.Marshal(map[string]any{
		"operatorId":      userID,
		"companyId":       companyID,
		"firstName":       input.FirstName,
		"lastName":        input.LastName,
		"email":           input.Email,
		"phone":           input.Phone,
		"passwordChanged": revokeSessions,
	})
	if err != nil {
		return nil, fmt.Errorf("encoding operator.updated event: %w", err)
	}
	const insertEvent = `
		INSERT INTO outbox_events (aggregate_id, event_type, payload, status)
		VALUES ($1, 'operator.updated', $2, 'pending')
	`
	if _, err := tx.Exec(ctx, insertEvent, userID, string(payload)); err != nil {
		return nil, fmt.Errorf("writing operator.updated outbox event: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return r.FindOperator(ctx, companyID, userID)
}

// offboardOperatorTx applies the offboarding side effects on the caller's
// transaction. It reports whether this was the first offboard, so a repeated
// call stays idempotent and does not emit a second event.
func offboardOperatorTx(ctx context.Context, tx pgx.Tx, companyID, userID int64) (bool, error) {
	// COALESCE keeps the original timestamp on a repeated DELETE while still
	// returning a row, so a retry stays idempotent.
	const touchRoster = `
		WITH current AS (
			SELECT offboarded_at IS NULL AS is_new
			FROM partner_operators
			WHERE user_id = $1 AND company_id = $2
			FOR UPDATE
		)
		UPDATE partner_operators po
		   SET offboarded_at = COALESCE(po.offboarded_at, now())
		 FROM current
		 WHERE po.user_id = $1
		   AND po.company_id = $2
		RETURNING current.is_new
	`
	var firstOffboard bool
	err := tx.QueryRow(ctx, touchRoster, userID, companyID).Scan(&firstOffboard)
	if errors.Is(err, pgx.ErrNoRows) {
		// Not this company's operator: nothing to do.
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("offboarding operator %d: %w", userID, err)
	}

	if firstOffboard {
		const suspend = `
			UPDATE users
			   SET status = 'suspended',
			       updated_at = now()
			 WHERE id = $1
		`
		if _, err := tx.Exec(ctx, suspend, userID); err != nil {
			return false, fmt.Errorf("suspending offboarded operator %d: %w", userID, err)
		}

		if _, err := tx.Exec(ctx, revokeOperatorSessionsQuery, userID); err != nil {
			return false, fmt.Errorf("revoking offboarded operator sessions: %w", err)
		}

		payload, err := json.Marshal(map[string]any{
			"operatorId": userID,
			"companyId":  companyID,
			"status":     "suspended",
		})
		if err != nil {
			return false, fmt.Errorf("encoding operator.offboarded event: %w", err)
		}
		const insertEvent = `
			INSERT INTO outbox_events (aggregate_id, event_type, payload, status)
			VALUES ($1, 'operator.offboarded', $2, 'pending')
		`
		if _, err := tx.Exec(ctx, insertEvent, userID, string(payload)); err != nil {
			return false, fmt.Errorf("writing operator.offboarded outbox event: %w", err)
		}
	}

	return firstOffboard, nil
}

// OffboardOperator removes an operator from a company's roster. It is
// idempotent and tenant-scoped: an operator that is not on this company's
// roster is left untouched (no cross-tenant suspension or session revocation).
// When the operator does belong to the company, the account is suspended and
// all of its active sessions are revoked in one transaction.
func (r *PartnerOperatorRepository) OffboardOperator(ctx context.Context, companyID, userID int64) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := offboardOperatorTx(ctx, tx, companyID, userID); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

// OffboardCompanyOperators offboards every active operator on companyID's
// roster using the caller's transaction. It returns the number of operators it
// offboarded. Already-offboarded rows are untouched, so no duplicate events are
// emitted. The caller owns the transaction and must commit or roll it back.
func OffboardCompanyOperators(ctx context.Context, tx pgx.Tx, companyID int64) (int64, error) {
	rows, err := tx.Query(ctx, `
		SELECT user_id
		FROM partner_operators
		WHERE company_id = $1
		  AND offboarded_at IS NULL
		FOR UPDATE`, companyID)
	if err != nil {
		return 0, fmt.Errorf("listing active operators for company %d: %w", companyID, err)
	}

	var userIDs []int64
	for rows.Next() {
		var userID int64
		if err := rows.Scan(&userID); err != nil {
			rows.Close()
			return 0, fmt.Errorf("reading active operator for company %d: %w", companyID, err)
		}
		userIDs = append(userIDs, userID)
	}
	rowsErr := rows.Err()
	rows.Close()
	if rowsErr != nil {
		return 0, fmt.Errorf("reading active operators for company %d: %w", companyID, rowsErr)
	}

	var offboarded int64
	for _, userID := range userIDs {
		first, err := offboardOperatorTx(ctx, tx, companyID, userID)
		if err != nil {
			return offboarded, fmt.Errorf("offboarding operator %d for company %d: %w", userID, companyID, err)
		}
		if first {
			offboarded++
		}
	}
	return offboarded, nil
}
