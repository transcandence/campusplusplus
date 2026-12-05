// Package repository provides Postgres data access for users and sessions.
package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/transcandence/campusplusplus/services/identity/api/internal/model"
)

// adminUserSortColumns is the whitelist of sortable columns for the admin user
// list. The column name is the only dynamic SQL fragment in ListUsers, and it
// is looked up here — never taken from user input.
var adminUserSortColumns = map[string]string{
	"created_at": "u.created_at",
	"updated_at": "u.updated_at",
	"email":      "u.email",
	"first_name": "u.first_name",
	"last_name":  "u.last_name",
	"role":       "u.role",
	"status":     "u.status",
}

// adminUserSelect is the shared SELECT column list for UserAdminView, joined
// against campuses so the view carries the campus code (not the numeric id).
const adminUserSelect = `
	u.id, u.email::text, u.first_name, u.last_name, u.phone_number,
	u.gender, u.birthday::text, u.nationality, u.affiliation, u.role,
	u.worker_role, u.status, c.code, u.created_at, u.updated_at`

// scanAdminView scans a row of adminUserSelect into a UserAdminView.
func scanAdminView(row pgx.Row) (model.UserAdminView, error) {
	var v model.UserAdminView
	err := row.Scan(
		&v.ID,
		&v.Email,
		&v.FirstName,
		&v.LastName,
		&v.Phone,
		&v.Gender,
		&v.Birthday,
		&v.Nationality,
		&v.Affiliation,
		&v.Role,
		&v.WorkerRole,
		&v.Status,
		&v.Campus,
		&v.CreatedAt,
		&v.UpdatedAt,
	)
	return v, err
}

// ListUsers returns a page of non-deleted users matching the filter, plus the
// total count (for pagination). Filters and limits are parameterized; only the
// sort column/order are interpolated from the whitelist.
func (r *UserRepository) ListUsers(ctx context.Context, f model.ListUsersFilter) ([]model.UserAdminView, int, error) {
	var conds []string
	var args []any
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}

	conds = append(conds, "u.deleted_at IS NULL")

	if f.Q != "" {
		p := arg("%" + f.Q + "%")
		conds = append(conds, fmt.Sprintf("(u.email::text ILIKE %s OR u.first_name ILIKE %s OR u.last_name ILIKE %s)", p, p, p))
	}
	if f.Role != nil {
		conds = append(conds, fmt.Sprintf("u.role = %s", arg(string(*f.Role))))
	}
	if f.Status != nil {
		conds = append(conds, fmt.Sprintf("u.status = %s", arg(string(*f.Status))))
	}
	if f.Campus != nil && *f.Campus != "" {
		conds = append(conds, fmt.Sprintf("c.code = %s", arg(*f.Campus)))
	}

	where := strings.Join(conds, " AND ")

	sortCol, ok := adminUserSortColumns[f.Sort]
	if !ok {
		sortCol = "u.created_at"
	}
	dir := "DESC"
	if f.Order == "asc" {
		dir = "ASC"
	}

	var total int
	countQuery := "SELECT count(*) FROM users u JOIN campuses c ON c.id = u.campus_id WHERE " + where
	if err := r.pool.QueryRow(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("listing users count: %w", err)
	}

	offset := (f.Page - 1) * f.PageSize
	listArgs := append([]any{}, args...)
	listArgs = append(listArgs, f.PageSize, offset)

	listQuery := fmt.Sprintf(
		"SELECT %s FROM users u JOIN campuses c ON c.id = u.campus_id WHERE %s ORDER BY %s %s LIMIT $%d OFFSET $%d",
		adminUserSelect, where, sortCol, dir, len(args)+1, len(args)+2,
	)

	rows, err := r.pool.Query(ctx, listQuery, listArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("listing users: %w", err)
	}
	defer rows.Close()

	users := make([]model.UserAdminView, 0)
	for rows.Next() {
		v, err := scanAdminView(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("scanning user: %w", err)
		}
		users = append(users, v)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterating users: %w", err)
	}

	return users, total, nil
}

// FindAdminByID returns a non-deleted user by id, or ErrUserNotFound.
func (r *UserRepository) FindAdminByID(ctx context.Context, id int64) (*model.UserAdminView, error) {
	query := fmt.Sprintf(
		"SELECT %s FROM users u JOIN campuses c ON c.id = u.campus_id WHERE u.id = $1 AND u.deleted_at IS NULL",
		adminUserSelect,
	)
	v, err := scanAdminView(r.pool.QueryRow(ctx, query, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, model.ErrUserNotFound
		}
		return nil, fmt.Errorf("user admin repo find by id: %w", err)
	}
	return &v, nil
}

// findUserByIDTx loads a non-deleted user within a transaction, for the
// update/delete guards.
func findUserByIDTx(ctx context.Context, tx pgx.Tx, id int64) (*model.User, error) {
	const query = `
		SELECT id, first_name, last_name, email, phone_number, birthday,
		       affiliation, role, worker_role, gender, password_hash, nationality, status,
		       campus_id, created_at, updated_at
		FROM users
		WHERE id = $1 AND deleted_at IS NULL`
	var u model.User
	err := tx.QueryRow(ctx, query, id).Scan(
		&u.ID,
		&u.FirstName,
		&u.LastName,
		&u.Email,
		&u.PhoneNumber,
		&u.Birthday,
		&u.Affiliation,
		&u.Role,
		&u.WorkerRole,
		&u.Gender,
		&u.PasswordHash,
		&u.Nationality,
		&u.Status,
		&u.CampusID,
		&u.CreatedAt,
		&u.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, model.ErrUserNotFound
		}
		return nil, fmt.Errorf("user admin repo find by id (tx): %w", err)
	}
	return &u, nil
}

// lockActiveAdmins locks every active admin row FOR UPDATE so concurrent admin
// removal operations serialize against each other.
func lockActiveAdmins(ctx context.Context, tx pgx.Tx) error {
	rows, err := tx.Query(ctx, `
		SELECT id FROM users
		 WHERE role = 'admin' AND status = 'active' AND deleted_at IS NULL
		 FOR UPDATE`)
	if err != nil {
		return fmt.Errorf("locking active admins: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return fmt.Errorf("scanning locked admin: %w", err)
		}
	}
	return rows.Err()
}

// countActiveAdminsExcludingTx counts active admins other than excludeID.
func countActiveAdminsExcludingTx(ctx context.Context, tx pgx.Tx, excludeID int64) (int, error) {
	const query = `
		SELECT count(*) FROM users
		 WHERE role = 'admin' AND status = 'active' AND deleted_at IS NULL
		   AND id <> $1`
	var n int
	if err := tx.QueryRow(ctx, query, excludeID).Scan(&n); err != nil {
		return 0, fmt.Errorf("counting active admins: %w", err)
	}
	return n, nil
}

// UpdateUserByAdmin applies a partial update within a transaction that locks
// the active-admin rows and runs the guard before writing, so self-modification
// and last-admin rules are race-safe.
func (r *UserRepository) UpdateUserByAdmin(ctx context.Context, id int64, input model.AdminUpdateUserInput, guard model.AdminGuard) (*model.UserAdminView, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("beginning update tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := lockActiveAdmins(ctx, tx); err != nil {
		return nil, err
	}
	target, err := findUserByIDTx(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	otherAdmins, err := countActiveAdminsExcludingTx(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if guard != nil {
		if err := guard(target, otherAdmins); err != nil {
			return nil, err
		}
	}

	setClauses, fieldArgs, ok := buildAdminUpdateSet(input)
	if !ok {
		return nil, model.ErrInvalidInput
	}

	query := fmt.Sprintf("UPDATE users SET %s WHERE id = $1 AND deleted_at IS NULL", setClauses)
	args := append([]any{id}, fieldArgs...)

	cmd, err := tx.Exec(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("updating user by admin: %w", mapUserWriteError(err))
	}
	if cmd.RowsAffected() == 0 {
		return nil, model.ErrUserNotFound
	}

	view, err := r.findAdminViewTx(ctx, tx, id)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("committing update tx: %w", err)
	}
	return view, nil
}

// SoftDeleteUser marks a user deleted and suspended within a transaction that
// locks the active-admin rows and runs the guard first. Returns false when the
// user does not exist or is already deleted.
func (r *UserRepository) SoftDeleteUser(ctx context.Context, id int64, guard model.AdminGuard) (bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("beginning delete tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := lockActiveAdmins(ctx, tx); err != nil {
		return false, err
	}
	target, err := findUserByIDTx(ctx, tx, id)
	if err != nil {
		return false, err
	}
	otherAdmins, err := countActiveAdminsExcludingTx(ctx, tx, id)
	if err != nil {
		return false, err
	}
	if guard != nil {
		if err := guard(target, otherAdmins); err != nil {
			return false, err
		}
	}

	const query = `
		UPDATE users
		   SET deleted_at = now(), status = 'suspended', updated_at = now()
		 WHERE id = $1 AND deleted_at IS NULL`
	cmd, err := tx.Exec(ctx, query, id)
	if err != nil {
		return false, fmt.Errorf("soft deleting user: %w", err)
	}
	if cmd.RowsAffected() == 0 {
		return false, nil
	}

	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("committing delete tx: %w", err)
	}
	return true, nil
}

// findAdminViewTx loads a UserAdminView within a transaction.
func (r *UserRepository) findAdminViewTx(ctx context.Context, tx pgx.Tx, id int64) (*model.UserAdminView, error) {
	query := fmt.Sprintf(
		"SELECT %s FROM users u JOIN campuses c ON c.id = u.campus_id WHERE u.id = $1 AND u.deleted_at IS NULL",
		adminUserSelect,
	)
	v, err := scanAdminView(tx.QueryRow(ctx, query, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, model.ErrUserNotFound
		}
		return nil, fmt.Errorf("user admin repo find view (tx): %w", err)
	}
	return &v, nil
}

// buildAdminUpdateSet constructs the SET clause and the field arguments for a
// partial admin update. The user id is always $1 and is prepended by the
// caller. Returns ok=false when no field is set (a no-op).
func buildAdminUpdateSet(in model.AdminUpdateUserInput) (sets string, args []any, ok bool) {
	var clauses []string
	add := func(col string, v any) {
		args = append(args, v)
		clauses = append(clauses, fmt.Sprintf("%s = $%d", col, len(args)+1)) // +1: id is $1
	}

	if in.FirstName != nil {
		add("first_name", *in.FirstName)
	}
	if in.LastName != nil {
		add("last_name", *in.LastName)
	}
	if in.Email != nil {
		add("email", *in.Email)
	}
	if in.PhoneSet {
		add("phone_number", in.Phone)
	}
	if in.GenderSet {
		add("gender", in.Gender)
	}
	if in.Affiliation != nil {
		add("affiliation", *in.Affiliation)
	}
	if in.CampusID != nil {
		add("campus_id", *in.CampusID)
	}
	if in.Role != nil {
		add("role", *in.Role)
	}
	if in.WorkerRoleSet {
		add("worker_role", in.WorkerRole)
	}
	if in.Status != nil {
		add("status", *in.Status)
	}

	if len(clauses) == 0 {
		return "", nil, false
	}
	clauses = append(clauses, "updated_at = now()")
	return strings.Join(clauses, ", "), args, true
}
