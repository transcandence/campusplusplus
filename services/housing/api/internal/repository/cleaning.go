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
	// The rolling 7-day rule is checked before inserting: a unit cleaned less
	// than seven days ago stays out of the waiting list entirely.
	const activeUnitQuery = `
		SELECT s.dorm_unit_id,
		       (du.last_cleaned_at IS NOT NULL
		        AND du.last_cleaned_at > now() - interval '7 days') AS too_soon
		FROM stays s
		JOIN dorm_units du ON du.id = s.dorm_unit_id
		WHERE s.student_id = $1
		  AND s.status = 'active'
		LIMIT 1;
	`
	var (
		unitID  int64
		tooSoon bool
	)
	err := r.pool.QueryRow(ctx, activeUnitQuery, studentID).Scan(&unitID, &tooSoon)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, model.ErrNoActiveStay
		}
		return nil, fmt.Errorf("load active stay unit: %w", err)
	}
	if tooSoon {
		return nil, model.ErrUnitCleanedRecently
	}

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
		          status, rejection_reason, rejected_at, rejected_by,
		          year, iso_week, created_at, updated_at;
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
		          status, rejection_reason, rejected_at, rejected_by,
		          year, iso_week, created_at, updated_at;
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

// ListRequestsForCampus is the supervisor/manager request view.
func (r *CleaningRepository) ListRequestsForCampus(
	ctx context.Context,
	campusID int64,
	filter model.CleaningRequestFilter,
) ([]model.CleaningRequest, error) {
	const query = `
		SELECT cr.id, cr.dorm_unit_id, cr.student_id, cr.stay_id,
		       cr.scheduled_date, cr.slot, cr.status,
		       cr.rejection_reason, cr.rejected_at, cr.rejected_by,
		       cr.year, cr.iso_week, cr.created_at, cr.updated_at
		FROM cleaning_requests cr
		JOIN dorm_units du ON du.id = cr.dorm_unit_id
		JOIN floors fl   ON fl.id = du.floor_id
		JOIN buildings b ON b.id = fl.building_id
		JOIN residences r ON r.id = b.residence_id
		WHERE r.campus_id = $1
		  AND ($2::date IS NULL OR cr.scheduled_date = $2::date)
		  AND ($3::text IS NULL OR cr.status::text = $3)
		  AND ($4::bigint IS NULL OR r.id = $4)
		ORDER BY cr.scheduled_date DESC, cr.id DESC;
	`
	rows, err := r.pool.Query(ctx, query, campusID, filter.Date, filter.Status, filter.ResidenceID)
	if err != nil {
		return nil, fmt.Errorf("list campus cleaning requests: %w", err)
	}
	defer rows.Close()

	requests := make([]model.CleaningRequest, 0)
	for rows.Next() {
		var req model.CleaningRequest
		if err := rows.Scan(
			&req.ID, &req.DormUnitID, &req.StudentID, &req.StayID,
			&req.ScheduledDate, &req.Slot, &req.Status,
			&req.RejectionReason, &req.RejectedAt, &req.RejectedBy,
			&req.Year, &req.ISOWeek, &req.CreatedAt, &req.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan campus cleaning request: %w", err)
		}
		requests = append(requests, req)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate campus cleaning requests: %w", err)
	}
	return requests, nil
}

// ListShiftsForCampus is the supervisor/manager shift view.
func (r *CleaningRepository) ListShiftsForCampus(
	ctx context.Context,
	campusID int64,
	filter model.CleaningShiftFilter,
) ([]model.CleaningShift, error) {
	const query = `
		SELECT id, operator_id, supervisor_id, campus_id, residence_id,
		       shift_date, block::text, start_time::text, end_time::text,
		       status, created_at, updated_at
		FROM cleaning_shifts
		WHERE campus_id = $1
		  AND ($2::date IS NULL OR shift_date = $2::date)
		  AND ($3::bigint IS NULL OR residence_id = $3)
		ORDER BY shift_date DESC, start_time, id;
	`
	rows, err := r.pool.Query(ctx, query, campusID, filter.Date, filter.ResidenceID)
	if err != nil {
		return nil, fmt.Errorf("list campus cleaning shifts: %w", err)
	}
	defer rows.Close()

	shifts := make([]model.CleaningShift, 0)
	for rows.Next() {
		var s model.CleaningShift
		if err := rows.Scan(
			&s.ID, &s.OperatorID, &s.SupervisorID, &s.CampusID, &s.ResidenceID,
			&s.ShiftDate, &s.Block, &s.StartTime, &s.EndTime, &s.Status,
			&s.CreatedAt, &s.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan campus cleaning shift: %w", err)
		}
		shifts = append(shifts, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate campus cleaning shifts: %w", err)
	}
	return shifts, nil
}

func (r *CleaningRepository) ListRequestsByStudent(
	ctx context.Context,
	studentID int64,
) ([]model.CleaningRequest, error) {
	const listRequestsByStudentQuery = `
		SELECT id, dorm_unit_id, student_id, stay_id, scheduled_date, slot,
		       status, rejection_reason, rejected_at, rejected_by,
		       year, iso_week, created_at, updated_at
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
			&req.ScheduledDate, &req.Slot, &req.Status,
			&req.RejectionReason, &req.RejectedAt, &req.RejectedBy,
			&req.Year, &req.ISOWeek, &req.CreatedAt, &req.UpdatedAt,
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
		SELECT id, operator_id, supervisor_id, campus_id, residence_id, shift_date,
		       block::text, start_time::text, end_time::text, status, created_at, updated_at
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
			&s.ID, &s.OperatorID, &s.SupervisorID, &s.CampusID, &s.ResidenceID,
			&s.ShiftDate, &s.Block, &s.StartTime, &s.EndTime, &s.Status,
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

// GetShiftForCampus loads one shift scoped to a campus. A shift from another
// campus is reported as not found so callers cannot probe other campuses.
func (r *CleaningRepository) GetShiftForCampus(
	ctx context.Context,
	shiftID, campusID int64,
) (*model.CleaningShift, error) {
	const query = `
		SELECT id, operator_id, supervisor_id, campus_id, residence_id,
		       shift_date, block::text, start_time::text, end_time::text,
		       status, created_at, updated_at
		FROM cleaning_shifts
		WHERE id = $1
		  AND campus_id = $2;
	`

	shift, err := scanShift(r.pool.QueryRow(ctx, query, shiftID, campusID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, model.ErrShiftNotFound
		}
		return nil, fmt.Errorf("get cleaning shift %d: %w", shiftID, err)
	}
	return shift, nil
}

// SetShiftOperator assigns (operatorID non-nil) or unassigns (nil) the operator
// of a planned shift. The campus and status are re-checked in the UPDATE so a
// shift that changed state between the service read and this write is refused.
func (r *CleaningRepository) SetShiftOperator(
	ctx context.Context,
	shiftID, campusID int64,
	operatorID *int64,
) (*model.CleaningShift, error) {
	const query = `
		UPDATE cleaning_shifts
		   SET operator_id = $3
		 WHERE id = $1
		   AND campus_id = $2
		   AND status = 'planned'
		RETURNING id, operator_id, supervisor_id, campus_id, residence_id,
		          shift_date, block::text, start_time::text, end_time::text,
		          status, created_at, updated_at;
	`

	shift, err := scanShift(r.pool.QueryRow(ctx, query, shiftID, campusID, operatorID))
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("set cleaning shift %d operator: %w",
				shiftID, mapShiftOperatorError(err))
		}

		// Distinguish "does not exist on this campus" from "exists but is no
		// longer planned", the same way RejectRequest does.
		var status string
		lookupErr := r.pool.QueryRow(ctx,
			`SELECT status::text FROM cleaning_shifts
			  WHERE id = $1 AND campus_id = $2`,
			shiftID, campusID,
		).Scan(&status)
		if errors.Is(lookupErr, pgx.ErrNoRows) {
			return nil, model.ErrShiftNotFound
		}
		if lookupErr != nil {
			return nil, fmt.Errorf("lookup cleaning shift %d: %w", shiftID, lookupErr)
		}
		return nil, model.ErrInvalidShiftTransition
	}
	return shift, nil
}

func (r *CleaningRepository) ListTasksForOperator(
	ctx context.Context,
	operatorID int64,
	filter model.TaskFilter,
) ([]model.CleaningTask, error) {
	const listTasksForOperatorQuery = `
		SELECT t.id, t.shift_id, t.dorm_unit_id, t.cleaning_request_id,
		       t.block::text, t.task_order, t.status,
		       to_char(t.planned_start_time, 'HH24:MI:SS'),
		       to_char(t.planned_end_time, 'HH24:MI:SS'),
		       t.travel_seconds, t.started_at, t.completed_at,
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
		       t.block::text, t.task_order, t.status,
		       to_char(t.planned_start_time, 'HH24:MI:SS'),
		       to_char(t.planned_end_time, 'HH24:MI:SS'),
		       t.travel_seconds, t.started_at, t.completed_at,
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
			&t.Block, &t.TaskOrder, &t.Status,
			&t.PlannedStartTime, &t.PlannedEndTime, &t.TravelSeconds,
			&t.StartedAt, &t.CompletedAt,
			&t.ActualDurationSeconds, &t.Notes,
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
		          block::text, task_order, status,
		          to_char(planned_start_time, 'HH24:MI:SS'),
		          to_char(planned_end_time, 'HH24:MI:SS'),
		          travel_seconds, started_at, completed_at,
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
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin task completion: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	task, err := r.loadTaskForUpdate(ctx, tx, taskID, operatorID)
	if err != nil {
		return nil, err
	}
	if task.Status != model.CleaningTaskStatusInProgress {
		return nil, model.ErrInvalidTaskTransition
	}

	updated, err := r.markTaskDone(ctx, tx, taskID)
	if err != nil {
		return nil, err
	}
	if err := r.completeCleaning(ctx, tx, task); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit task completion: %w", err)
	}
	return updated, nil
}

// markTaskDone stamps the terminal task columns and returns the updated row.
func (r *CleaningRepository) markTaskDone(
	ctx context.Context,
	tx pgx.Tx,
	taskID int64,
) (*model.CleaningTask, error) {
	const query = `
		UPDATE cleaning_tasks
		   SET status = 'done',
		       completed_at = now(),
		       actual_duration_seconds = CASE
		           WHEN started_at IS NULL THEN NULL
		           ELSE EXTRACT(EPOCH FROM (now() - started_at))::int
		       END
		 WHERE id = $1
		RETURNING id, shift_id, dorm_unit_id, cleaning_request_id,
		          block::text, task_order, status,
		          to_char(planned_start_time, 'HH24:MI:SS'),
		          to_char(planned_end_time, 'HH24:MI:SS'),
		          travel_seconds, started_at, completed_at,
		          actual_duration_seconds, notes, created_at, updated_at;
	`
	updated, err := scanTask(tx.QueryRow(ctx, query, taskID))
	if err != nil {
		return nil, fmt.Errorf("update task status: %w", err)
	}
	return updated, nil
}

// completeCleaning propagates a finished task to its request, unit and shift.
// A living request becomes completed and the unit remembers when it was last
// cleaned, which is what drives the rolling 7-day rule and the alpha backlog.
// A shift becomes completed once it no longer has pending work.
func (r *CleaningRepository) completeCleaning(
	ctx context.Context,
	tx pgx.Tx,
	task *model.CleaningTask,
) error {
	if task.CleaningRequestID != nil {
		if _, err := tx.Exec(ctx,
			`UPDATE cleaning_requests
			    SET status = 'completed'
			  WHERE id = $1
			    AND status IN ('pending', 'scheduled')`,
			*task.CleaningRequestID,
		); err != nil {
			return fmt.Errorf("complete cleaning request %d: %w", *task.CleaningRequestID, err)
		}
	}

	if _, err := tx.Exec(ctx,
		`UPDATE dorm_units SET last_cleaned_at = now() WHERE id = $1`,
		task.DormUnitID,
	); err != nil {
		return fmt.Errorf("stamp last cleaned unit %d: %w", task.DormUnitID, err)
	}

	if err := r.resolveShiftAfterTask(ctx, tx, task.ShiftID); err != nil {
		return fmt.Errorf("resolve cleaning shift %d: %w", task.ShiftID, err)
	}

	return nil
}

// resolveShiftAfterTask recomputes a shift's status after one of its tasks
// reaches a terminal state:
//
//   - pending/in_progress work remains -> in_progress
//   - no work remains and at least one task is done -> completed
//   - no work remains and every task is skipped -> cancelled
//
// The WHERE clause makes this a no-op for shifts already completed/cancelled.
func (r *CleaningRepository) resolveShiftAfterTask(
	ctx context.Context,
	tx pgx.Tx,
	shiftID int64,
) error {
	const query = `
		UPDATE cleaning_shifts s
		   SET status = CASE
		       WHEN EXISTS (
		           SELECT 1 FROM cleaning_tasks t
		            WHERE t.shift_id = s.id
		              AND t.status IN ('pending', 'in_progress')
		       ) THEN 'in_progress'
		       WHEN EXISTS (
		           SELECT 1 FROM cleaning_tasks t
		            WHERE t.shift_id = s.id
		              AND t.status = 'done'
		       ) THEN 'completed'
		       ELSE 'cancelled'
		   END
		 WHERE s.id = $1
		   AND s.status IN ('planned', 'in_progress')
	`
	if _, err := tx.Exec(ctx, query, shiftID); err != nil {
		return fmt.Errorf("resolve shift %d status: %w", shiftID, err)
	}
	return nil
}

// SkipTask marks a task skipped. If the task came from a living request, the
// request is cancelled so the unit is released for a later booking; the unit is
// intentionally not stamped as cleaned.
func (r *CleaningRepository) SkipTask(
	ctx context.Context,
	taskID, operatorID int64,
) (*model.CleaningTask, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin task skip: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	task, err := r.loadTaskForUpdate(ctx, tx, taskID, operatorID)
	if err != nil {
		return nil, err
	}
	if task.Status != model.CleaningTaskStatusPending &&
		task.Status != model.CleaningTaskStatusInProgress {
		return nil, model.ErrInvalidTaskTransition
	}

	const skipQuery = `
		UPDATE cleaning_tasks
		   SET status = 'skipped'
		 WHERE id = $1
		RETURNING id, shift_id, dorm_unit_id, cleaning_request_id,
		          block::text, task_order, status,
		          to_char(planned_start_time, 'HH24:MI:SS'),
		          to_char(planned_end_time, 'HH24:MI:SS'),
		          travel_seconds, started_at, completed_at,
		          actual_duration_seconds, notes, created_at, updated_at;
	`
	updated, err := scanTask(tx.QueryRow(ctx, skipQuery, taskID))
	if err != nil {
		return nil, fmt.Errorf("skip task %d: %w", taskID, err)
	}
	if task.CleaningRequestID != nil {
		if _, err := tx.Exec(ctx,
			`UPDATE cleaning_requests
			    SET status = 'cancelled'
			  WHERE id = $1
			    AND status IN ('pending', 'scheduled')`,
			*task.CleaningRequestID,
		); err != nil {
			return nil, fmt.Errorf("cancel skipped request %d: %w", *task.CleaningRequestID, err)
		}
	}
	if err := r.resolveShiftAfterTask(ctx, tx, task.ShiftID); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit task skip: %w", err)
	}
	return updated, nil
}

// CloseSummary reports what CloseStaleShifts changed.
type CloseSummary struct {
	Shifts   int
	Tasks    int
	Requests int
}

// CloseStaleShifts cancels every shift dated on or before through that still
// has pending work. Their unfinished tasks become skipped and the scheduled
// requests behind them are cancelled, mirroring SkipTask: the unit is
// intentionally not stamped as cleaned. Shifts already completed are left
// untouched, and the status guards make the operation safe against an operator
// finishing a task concurrently.
func (r *CleaningRepository) CloseStaleShifts(
	ctx context.Context,
	through time.Time,
) (CloseSummary, error) {
	summary := CloseSummary{}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return summary, fmt.Errorf("begin stale shift close: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx,
		`SELECT id
		   FROM cleaning_shifts
		  WHERE shift_date <= $1::date
		    AND status IN ('planned', 'in_progress')
		  ORDER BY id`,
		through.Format("2006-01-02"),
	)
	if err != nil {
		return summary, fmt.Errorf("select stale shifts: %w", err)
	}
	shiftIDs := make([]int64, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return summary, fmt.Errorf("scan stale shift: %w", err)
		}
		shiftIDs = append(shiftIDs, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return summary, fmt.Errorf("iterate stale shifts: %w", err)
	}
	if len(shiftIDs) == 0 {
		if err := tx.Commit(ctx); err != nil {
			return summary, fmt.Errorf("commit stale shift close: %w", err)
		}
		return summary, nil
	}

	taskRows, err := tx.Query(ctx,
		`UPDATE cleaning_tasks
		    SET status = 'skipped'
		  WHERE shift_id = ANY($1)
		    AND status IN ('pending', 'in_progress')
		  RETURNING cleaning_request_id`,
		shiftIDs,
	)
	if err != nil {
		return summary, fmt.Errorf("skip stale tasks: %w", err)
	}
	requestIDs := make([]int64, 0)
	for taskRows.Next() {
		var requestID *int64
		if err := taskRows.Scan(&requestID); err != nil {
			taskRows.Close()
			return summary, fmt.Errorf("scan skipped task: %w", err)
		}
		summary.Tasks++
		if requestID != nil {
			requestIDs = append(requestIDs, *requestID)
		}
	}
	taskRows.Close()
	if err := taskRows.Err(); err != nil {
		return summary, fmt.Errorf("iterate skipped tasks: %w", err)
	}

	if len(requestIDs) > 0 {
		tag, err := tx.Exec(ctx,
			`UPDATE cleaning_requests
			    SET status = 'cancelled'
			  WHERE id = ANY($1)
			    AND status IN ('pending', 'scheduled')`,
			requestIDs,
		)
		if err != nil {
			return summary, fmt.Errorf("cancel stale requests: %w", err)
		}
		summary.Requests = int(tag.RowsAffected())
	}

	tag, err := tx.Exec(ctx,
		`UPDATE cleaning_shifts
		    SET status = 'cancelled'
		  WHERE id = ANY($1)
		    AND status IN ('planned', 'in_progress')`,
		shiftIDs,
	)
	if err != nil {
		return summary, fmt.Errorf("cancel stale shifts: %w", err)
	}
	summary.Shifts = int(tag.RowsAffected())

	if err := tx.Commit(ctx); err != nil {
		return summary, fmt.Errorf("commit stale shift close: %w", err)
	}
	return summary, nil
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

	task, err := r.loadTaskForUpdate(ctx, tx, taskID, operatorID)
	if err != nil {
		return nil, err
	}
	if task.Status != expectedStatus {
		return nil, model.ErrInvalidTaskTransition
	}

	updated, err := scanTask(tx.QueryRow(ctx, updateQuery, taskID))
	if err != nil {
		return nil, fmt.Errorf("update task status: %w", err)
	}
	if err := r.resolveShiftAfterTask(ctx, tx, task.ShiftID); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit task transition: %w", err)
	}
	return updated, nil
}

// loadTaskForUpdate locks one task owned by the operator and returns it with
// its unit and request identifiers, which the completion path needs.
func (r *CleaningRepository) loadTaskForUpdate(
	ctx context.Context,
	tx pgx.Tx,
	taskID, operatorID int64,
) (*model.CleaningTask, error) {
	const query = `
		SELECT t.id, t.shift_id, t.dorm_unit_id, t.cleaning_request_id,
		       t.block::text, t.task_order, t.status,
		       to_char(t.planned_start_time, 'HH24:MI:SS'),
		       to_char(t.planned_end_time, 'HH24:MI:SS'),
		       t.travel_seconds, t.started_at, t.completed_at,
		       t.actual_duration_seconds, t.notes,
		       t.created_at, t.updated_at
		FROM cleaning_tasks t
		JOIN cleaning_shifts s ON s.id = t.shift_id
		WHERE t.id = $1
		  AND s.operator_id = $2
		FOR UPDATE OF t;
	`

	task, err := scanTask(tx.QueryRow(ctx, query, taskID, operatorID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, model.ErrTaskNotFound
		}
		return nil, fmt.Errorf("load task for transition: %w", err)
	}
	return task, nil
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

// ListHousekeeperAssignments lists operator assignments for one campus.
func (r *CleaningRepository) ListHousekeeperAssignments(
	ctx context.Context,
	campusID int64,
	residenceID *int64,
) ([]model.HousekeeperAssignment, error) {
	const query = `
		SELECT ha.id, ha.user_id, ha.residence_id, ha.created_at
		FROM housekeeper_assignments ha
		JOIN residences res ON res.id = ha.residence_id
		WHERE res.campus_id = $1
		  AND ($2::bigint IS NULL OR ha.residence_id = $2)
		ORDER BY ha.residence_id, ha.user_id;
	`
	rows, err := r.pool.Query(ctx, query, campusID, residenceID)
	if err != nil {
		return nil, fmt.Errorf("list housekeeper assignments: %w", err)
	}
	defer rows.Close()

	assignments := make([]model.HousekeeperAssignment, 0)
	for rows.Next() {
		var a model.HousekeeperAssignment
		if err := rows.Scan(&a.ID, &a.UserID, &a.ResidenceID, &a.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan housekeeper assignment: %w", err)
		}
		assignments = append(assignments, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate housekeeper assignments: %w", err)
	}
	return assignments, nil
}

// DeleteHousekeeperAssignment removes an assignment scoped to the campus.
func (r *CleaningRepository) DeleteHousekeeperAssignment(
	ctx context.Context,
	assignmentID, campusID int64,
) error {
	const query = `
		DELETE FROM housekeeper_assignments ha
		USING residences res
		WHERE ha.id = $1
		  AND res.id = ha.residence_id
		  AND res.campus_id = $2
		RETURNING ha.id;
	`
	var deleted int64
	if err := r.pool.QueryRow(ctx, query, assignmentID, campusID).Scan(&deleted); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.ErrAssignmentNotFound
		}
		return fmt.Errorf("delete housekeeper assignment %d: %w", assignmentID, err)
	}
	return nil
}

func scanCleaningRequest(row pgx.Row) (*model.CleaningRequest, error) {
	var req model.CleaningRequest
	err := row.Scan(
		&req.ID, &req.DormUnitID, &req.StudentID, &req.StayID,
		&req.ScheduledDate, &req.Slot, &req.Status,
		&req.RejectionReason, &req.RejectedAt, &req.RejectedBy,
		&req.Year, &req.ISOWeek, &req.CreatedAt, &req.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &req, nil
}

func scanShift(row pgx.Row) (*model.CleaningShift, error) {
	var s model.CleaningShift
	err := row.Scan(
		&s.ID, &s.OperatorID, &s.SupervisorID, &s.CampusID, &s.ResidenceID,
		&s.ShiftDate, &s.Block, &s.StartTime, &s.EndTime, &s.Status,
		&s.CreatedAt, &s.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func scanTask(row pgx.Row) (*model.CleaningTask, error) {
	var t model.CleaningTask
	err := row.Scan(
		&t.ID, &t.ShiftID, &t.DormUnitID, &t.CleaningRequestID,
		&t.Block, &t.TaskOrder, &t.Status,
		&t.PlannedStartTime, &t.PlannedEndTime, &t.TravelSeconds,
		&t.StartedAt, &t.CompletedAt,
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
		case pgErr.Code == "23505" &&
			(pgErr.ConstraintName == "uq_unit_one_live_request" ||
				pgErr.ConstraintName == "uq_unit_weekly_cleaning_quota"):
			return model.ErrWeeklyQuotaExceeded
		case pgErr.Code == "23514" || strings.HasPrefix(pgErr.Code, "22"):
			return model.ErrInvalidInput
		}
	}
	return err
}

func mapShiftOperatorError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch {
		case pgErr.Code == "23505" &&
			pgErr.ConstraintName == "uq_cleaning_shifts_operator_block":
			return model.ErrShiftOperatorAlreadyAssigned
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
