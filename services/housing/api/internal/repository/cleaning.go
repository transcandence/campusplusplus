// Package repository provides PostgreSQL access for the housing service.
package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/transcandence/campusplusplus/services/housing/api/internal/model"
)

type CleaningRepository struct {
	pool *pgxpool.Pool
}

func NewCleaningRepository(pool *pgxpool.Pool) *CleaningRepository {
	return &CleaningRepository{pool: pool}
}

func (r *CleaningRepository) CreateFromActiveStay(
	ctx context.Context,
	studentID int64,
	scheduledDate time.Time,
	slot model.CleaningSlot,
	isoYear, isoWeek int,
) (*model.CleaningRequest, error) {
	const createCleaningRequestQuery = `
		INSERT INTO cleaning_requests (
		    dorm_unit_id, student_id, stay_id, scheduled_date, slot, status, year, iso_week
		)
		SELECT s.dorm_unit_id, s.student_id, s.id, $2::date, $3::cleaning_slot, 'pending', $4, $5
		FROM stays s
		WHERE s.student_id = $1
		  AND s.status = 'active'
		LIMIT 1
		RETURNING id, dorm_unit_id, student_id, stay_id, scheduled_date, slot,
		          status, year, iso_week, created_at, updated_at;
	`

	req, err := scanCleaningRequest(r.pool.QueryRow(ctx, createCleaningRequestQuery,
		studentID, scheduledDate.Format("2006-01-02"), slot, isoYear, isoWeek,
	))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, model.ErrNoActiveStay
		}
		return nil, fmt.Errorf("create cleaning request: %w", mapCleaningRequestError(err))
	}
	return req, nil
}

// RejectRequest moves a pending request to rejected and stamps the audit
// columns. The partial unique quota index excludes rejected rows, so the unit
// becomes bookable again for the same ISO week. It is called by the scheduler
// (never directly by an HTTP handler).
func (r *CleaningRepository) RejectRequest(
	ctx context.Context,
	requestID int64,
	reason string,
	rejectedBy *int64,
) (*model.CleaningRequest, error) {
	const rejectQuery = `
		UPDATE cleaning_requests
		   SET status = 'rejected',
		       rejected_at = now(),
		       rejected_by = $2,
		       rejection_reason = $3
		 WHERE id = $1
		   AND status = 'pending'
		RETURNING id, dorm_unit_id, student_id, stay_id, scheduled_date, slot,
		          status, year, iso_week, created_at, updated_at;
	`

	req, err := scanCleaningRequest(r.pool.QueryRow(ctx, rejectQuery, requestID, rejectedBy, reason))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			// Distinguish "does not exist" from "exists but is no longer
			// pending" for the scheduler's logs.
			var status string
			lookupErr := r.pool.QueryRow(ctx,
				`SELECT status::text FROM cleaning_requests WHERE id = $1`, requestID,
			).Scan(&status)
			if errors.Is(lookupErr, pgx.ErrNoRows) {
				return nil, model.ErrCleaningRequestNotFound
			}
			if lookupErr != nil {
				return nil, fmt.Errorf("lookup cleaning request %d: %w", requestID, lookupErr)
			}
			return nil, model.ErrInvalidCleaningRequestTransition
		}
		return nil, fmt.Errorf("reject cleaning request %d: %w", requestID, err)
	}
	return req, nil
}

func (r *CleaningRepository) ListRequestsByStudent(
	ctx context.Context,
	studentID int64,
) ([]model.CleaningRequest, error) {
	const listRequestsByStudentQuery = `
		SELECT id, dorm_unit_id, student_id, stay_id, scheduled_date, slot,
		       status, year, iso_week, created_at, updated_at
		FROM cleaning_requests
		WHERE student_id = $1
		ORDER BY created_at DESC, id DESC;
	`
	rows, err := r.pool.Query(ctx, listRequestsByStudentQuery, studentID)
	if err != nil {
		return nil, fmt.Errorf("list cleaning requests: %w", err)
	}
	defer rows.Close()

	requests := make([]model.CleaningRequest, 0)
	for rows.Next() {
		var req model.CleaningRequest
		if err := rows.Scan(
			&req.ID, &req.DormUnitID, &req.StudentID, &req.StayID,
			&req.ScheduledDate, &req.Slot, &req.Status, &req.Year, &req.ISOWeek,
			&req.CreatedAt, &req.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan cleaning request: %w", err)
		}
		requests = append(requests, req)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate cleaning requests: %w", err)
	}
	return requests, nil
}

func (r *CleaningRepository) ListShiftsByOperator(
	ctx context.Context,
	operatorID int64,
	shiftDate time.Time,
) ([]model.CleaningShift, error) {
	const listShiftsByOperatorQuery = `
		SELECT id, operator_id, supervisor_id, campus_id, shift_date,
		       start_time::text, end_time::text, status, created_at, updated_at
		FROM cleaning_shifts
		WHERE operator_id = $1
		  AND shift_date = $2::date
		ORDER BY start_time, id;
	`

	rows, err := r.pool.Query(ctx, listShiftsByOperatorQuery, operatorID, shiftDate.Format("2006-01-02"))
	if err != nil {
		return nil, fmt.Errorf("list cleaning shifts: %w", err)
	}
	defer rows.Close()

	shifts := make([]model.CleaningShift, 0)
	for rows.Next() {
		var s model.CleaningShift
		if err := rows.Scan(
			&s.ID, &s.OperatorID, &s.SupervisorID, &s.CampusID,
			&s.ShiftDate, &s.StartTime, &s.EndTime, &s.Status,
			&s.CreatedAt, &s.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan cleaning shift: %w", err)
		}
		shifts = append(shifts, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate cleaning shifts: %w", err)
	}
	return shifts, nil
}

// ListPartnerShifts returns one day of shifts for the operators assigned to a
// partner company. Visibility comes from housekeeper_assignments, not from
// anything the caller sends: a shift whose operator has no assignment row, or
// is assigned to another company, is invisible. operatorID narrows the result
// to one operator when provided.
func (r *CleaningRepository) ListPartnerShifts(
	ctx context.Context,
	companyID int64,
	shiftDate time.Time,
	operatorID *int64,
) ([]model.CleaningShift, error) {
	const listPartnerShiftsQuery = `
		SELECT cs.id, cs.operator_id, cs.supervisor_id, cs.campus_id, cs.shift_date,
		       cs.start_time::text, cs.end_time::text, cs.status,
		       cs.created_at, cs.updated_at
		FROM cleaning_shifts cs
		JOIN housekeeper_assignments ha ON ha.user_id = cs.operator_id
		WHERE ha.partner_company_id = $1
		  AND cs.shift_date = $2::date
		  AND ($3::bigint IS NULL OR cs.operator_id = $3)
		ORDER BY cs.start_time, cs.id
	`

	rows, err := r.pool.Query(ctx, listPartnerShiftsQuery,
		companyID, shiftDate.Format("2006-01-02"), operatorID)
	if err != nil {
		return nil, fmt.Errorf("list partner shifts: %w", err)
	}
	defer rows.Close()

	shifts := make([]model.CleaningShift, 0)
	for rows.Next() {
		var s model.CleaningShift
		if err := rows.Scan(
			&s.ID, &s.OperatorID, &s.SupervisorID, &s.CampusID,
			&s.ShiftDate, &s.StartTime, &s.EndTime, &s.Status,
			&s.CreatedAt, &s.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan partner shift: %w", err)
		}
		shifts = append(shifts, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate partner shifts: %w", err)
	}
	return shifts, nil
}

func (r *CleaningRepository) ListTasksForOperator(
	ctx context.Context,
	operatorID int64,
	filter model.TaskFilter,
) ([]model.CleaningTask, error) {
	const listTasksForOperatorQuery = `
		SELECT t.id, t.shift_id, t.dorm_unit_id, t.cleaning_request_id,
		       t.task_order, t.status, t.started_at, t.completed_at,
		       t.actual_duration_seconds, t.notes,
		       t.created_at, t.updated_at
		FROM cleaning_tasks t
		JOIN cleaning_shifts s ON s.id = t.shift_id
		WHERE s.operator_id = $1
		  AND ($2::bigint IS NULL OR t.shift_id = $2)
		  AND ($3::cleaning_task_status IS NULL OR t.status = $3)
		  AND ($4::bigint IS NULL OR t.dorm_unit_id = $4)
		ORDER BY t.shift_id, t.task_order, t.id;
	`

	return r.listTasks(ctx, listTasksForOperatorQuery,
		operatorID, filter.ShiftID, filter.Status, filter.DormUnitID,
	)
}

func (r *CleaningRepository) ListTasksForSupervisor(
	ctx context.Context,
	campusID int64,
	filter model.TaskFilter,
) ([]model.CleaningTask, error) {
	const listTasksForSupervisorQuery = `
		SELECT t.id, t.shift_id, t.dorm_unit_id, t.cleaning_request_id,
		       t.task_order, t.status, t.started_at, t.completed_at,
		       t.actual_duration_seconds, t.notes,
		       t.created_at, t.updated_at
		FROM cleaning_tasks t
		JOIN cleaning_shifts s ON s.id = t.shift_id
		WHERE s.campus_id = $1
		  AND ($2::bigint IS NULL OR t.shift_id = $2)
		  AND ($3::cleaning_task_status IS NULL OR t.status = $3)
		  AND ($4::bigint IS NULL OR t.dorm_unit_id = $4)
		ORDER BY t.shift_id, t.task_order, t.id;
	`
	return r.listTasks(ctx, listTasksForSupervisorQuery,
		campusID, filter.ShiftID, filter.Status, filter.DormUnitID,
	)
}

func (r *CleaningRepository) listTasks(
	ctx context.Context,
	query string,
	scopeID int64,
	shiftID *int64,
	status *string,
	dormUnitID *int64,
) ([]model.CleaningTask, error) {
	rows, err := r.pool.Query(ctx, query, scopeID, shiftID, status, dormUnitID)
	if err != nil {
		return nil, fmt.Errorf("list cleaning tasks: %w", mapCleaningRequestError(err))
	}
	defer rows.Close()

	tasks := make([]model.CleaningTask, 0)
	for rows.Next() {
		var t model.CleaningTask
		if err := rows.Scan(
			&t.ID, &t.ShiftID, &t.DormUnitID, &t.CleaningRequestID,
			&t.TaskOrder, &t.Status, &t.CompletedAt, &t.Notes,
			&t.CreatedAt, &t.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan cleaning task: %w", err)
		}
		tasks = append(tasks, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate cleaning tasks: %w", err)
	}
	return tasks, nil
}

func (r *CleaningRepository) StartTask(
	ctx context.Context,
	taskID, operatorID int64,
) (*model.CleaningTask, error) {
	const startTaskUpdateQuery = `
		UPDATE cleaning_tasks
		   SET status = 'in_progress',
		       started_at = now()
		 WHERE id = $1
		RETURNING id, shift_id, dorm_unit_id, cleaning_request_id,
		          task_order, status, started_at, completed_at,
		          actual_duration_seconds, notes, created_at, updated_at;
	`

	return r.transitionTask(ctx, taskID, operatorID,
		model.CleaningTaskStatusPending, startTaskUpdateQuery,
	)
}

func (r *CleaningRepository) CompleteTask(
	ctx context.Context,
	taskID, operatorID int64,
) (*model.CleaningTask, error) {
	const completeTaskUpdateQuery = `
		UPDATE cleaning_tasks
		   SET status = 'done',
		       completed_at = now(),
		       actual_duration_seconds = CASE
		           WHEN started_at IS NULL THEN NULL
		           ELSE EXTRACT(EPOCH FROM (now() - started_at))::int
		       END
		 WHERE id = $1
		RETURNING id, shift_id, dorm_unit_id, cleaning_request_id,
		          task_order, status, started_at, completed_at,
		          actual_duration_seconds, notes, created_at, updated_at;
	`
	return r.transitionTask(ctx, taskID, operatorID,
		model.CleaningTaskStatusInProgress, completeTaskUpdateQuery,
	)
}

func (r *CleaningRepository) transitionTask(
	ctx context.Context,
	taskID, operatorID int64,
	expectedStatus, updateQuery string,
) (*model.CleaningTask, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin task transition: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	const getTaskForUpdateQuery = `
		SELECT t.id, t.shift_id, t.dorm_unit_id, t.cleaning_request_id,
		       t.task_order, t.status, t.started_at, t.completed_at,
		       t.actual_duration_seconds, t.notes,
		       t.created_at, t.updated_at
		FROM cleaning_tasks t
		JOIN cleaning_shifts s ON s.id = t.shift_id
		WHERE t.id = $1
		  AND s.operator_id = $2
		FOR UPDATE OF t;
	`

	task, err := scanTask(tx.QueryRow(ctx, getTaskForUpdateQuery, taskID, operatorID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, model.ErrTaskNotFound
		}
		return nil, fmt.Errorf("load task for transition: %w", err)
	}
	if task.Status != expectedStatus {
		return nil, model.ErrInvalidTaskTransition
	}

	updated, err := scanTask(tx.QueryRow(ctx, updateQuery, taskID))
	if err != nil {
		return nil, fmt.Errorf("update task status: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit task transition: %w", err)
	}
	return updated, nil
}

// NOTE: user_id is an Identity user id. CleaningService validates the target
// through the internal Identity directory (role, worker_role, status, campus)
// before calling this method. The database still enforces one residence per
// operator (UNIQUE(user_id)).

// ResidenceCampus returns the campus owning a residence. It is used before
// inserting a housekeeper assignment so a manager cannot assign an operator
// across campus boundaries.
func (r *CleaningRepository) ResidenceCampus(ctx context.Context, residenceID int64) (int64, error) {
	const query = `SELECT campus_id FROM residences WHERE id = $1`

	var campusID int64
	if err := r.pool.QueryRow(ctx, query, residenceID).Scan(&campusID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, model.ErrResidenceNotFound
		}
		return 0, fmt.Errorf("get residence campus %d: %w", residenceID, err)
	}
	return campusID, nil
}

func (r *CleaningRepository) AssignHousekeeper(
	ctx context.Context,
	userID, residenceID int64,
) (*model.HousekeeperAssignment, error) {
	var a model.HousekeeperAssignment
	const assignHousekeeperQuery = `
		INSERT INTO housekeeper_assignments (user_id, residence_id)
		VALUES ($1, $2)
		RETURNING id, user_id, residence_id, created_at;
	`
	err := r.pool.QueryRow(ctx, assignHousekeeperQuery, userID, residenceID).Scan(
		&a.ID, &a.UserID, &a.ResidenceID, &a.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("assign housekeeper: %w", mapAssignmentError(err))
	}
	return &a, nil
}

func scanCleaningRequest(row pgx.Row) (*model.CleaningRequest, error) {
	var req model.CleaningRequest
	err := row.Scan(
		&req.ID, &req.DormUnitID, &req.StudentID, &req.StayID,
		&req.ScheduledDate, &req.Slot, &req.Status, &req.Year, &req.ISOWeek,
		&req.CreatedAt, &req.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &req, nil
}

func scanTask(row pgx.Row) (*model.CleaningTask, error) {
	var t model.CleaningTask
	err := row.Scan(
		&t.ID, &t.ShiftID, &t.DormUnitID, &t.CleaningRequestID,
		&t.TaskOrder, &t.Status, &t.StartedAt, &t.CompletedAt,
		&t.ActualDurationSeconds, &t.Notes,
		&t.CreatedAt, &t.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func mapCleaningRequestError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch {
		case pgErr.Code == "23505" && pgErr.ConstraintName == "uq_unit_weekly_cleaning_quota":
			return model.ErrWeeklyQuotaExceeded
		case pgErr.Code == "23514" || strings.HasPrefix(pgErr.Code, "22"):
			return model.ErrInvalidInput
		}
	}
	return err
}

func mapAssignmentError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch {
		case pgErr.Code == "23505" && pgErr.ConstraintName == "uq_housekeeper_assignments":
			return model.ErrAssignmentExists
		case pgErr.Code == "23503":
			// housekeeper_assignments.residence_id -> residences(id)
			return model.ErrResidenceNotFound
		case pgErr.Code == "23514" || strings.HasPrefix(pgErr.Code, "22"):
			return model.ErrInvalidInput
		}
	}
	return err
}
