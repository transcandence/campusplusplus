package repository

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/transcandence/campusplusplus/services/housing/api/internal/scheduler"
)

// WriteSummary reports what a WritePlan call persisted.
type WriteSummary struct {
	Shifts    int
	Tasks     int
	Scheduled int
	Rejected  int
}

// WritePlan persists a computed plan for one day.
//
// A database cleaning_shift is one operator-day (08:00-17:00): the plan's
// morning and afternoon half-shifts for the same operator are merged into a
// single row, and each task carries its block. Operators are taken from
// housekeeper_assignments (one residence per operator) in id order.
//
// Everything runs in one transaction: on any error nothing is written. If a
// plan already exists for the date, the call is refused (idempotence).
func (r *CleaningRepository) WritePlan(
	ctx context.Context,
	date time.Time,
	plan scheduler.Plan,
	supervisorID int64,
) (WriteSummary, error) {
	summary := WriteSummary{}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return summary, fmt.Errorf("begin plan tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Idempotence: refuse to overwrite an existing plan.
	var existing int
	if err := tx.QueryRow(ctx,
		`SELECT count(*) FROM cleaning_shifts WHERE shift_date = $1::date`,
		date.Format("2006-01-02"),
	).Scan(&existing); err != nil {
		return summary, fmt.Errorf("check existing plan: %w", err)
	}
	if existing > 0 {
		return summary, fmt.Errorf("a plan already exists for %s", date.Format("2006-01-02"))
	}

	assignments, err := loadAssignments(ctx, tx)
	if err != nil {
		return summary, err
	}
	campusByResidence, err := loadResidenceCampus(ctx, tx)
	if err != nil {
		return summary, err
	}

	shiftsByResidence := make(map[int64][]*scheduler.Shift)
	residenceIDs := make([]int64, 0)
	for _, shift := range plan.Shifts {
		if _, ok := shiftsByResidence[shift.Residence]; !ok {
			residenceIDs = append(residenceIDs, shift.Residence)
		}
		shiftsByResidence[shift.Residence] = append(shiftsByResidence[shift.Residence], shift)
	}
	sort.Slice(residenceIDs, func(i, j int) bool { return residenceIDs[i] < residenceIDs[j] })

	for _, residenceID := range residenceIDs {
		morning, afternoon := splitByBlock(shiftsByResidence[residenceID])
		pairCount := len(morning)
		if len(afternoon) > pairCount {
			pairCount = len(afternoon)
		}
		pool := assignments[residenceID]
		if len(pool) < pairCount {
			return summary, fmt.Errorf(
				"residence %d needs %d operators but only %d are assigned",
				residenceID, pairCount, len(pool),
			)
		}
		campusID := campusByResidence[residenceID]

		for i := 0; i < pairCount; i++ {
			shiftID, err := insertShift(ctx, tx, pool[i], supervisorID, campusID, residenceID, date)
			if err != nil {
				return summary, err
			}
			summary.Shifts++

			order := 0
			if i < len(morning) {
				n, err := insertTasks(ctx, tx, shiftID, scheduler.BlockMorning, morning[i].Tasks, &order)
				if err != nil {
					return summary, err
				}
				summary.Tasks += n
			}
			if i < len(afternoon) {
				n, err := insertTasks(ctx, tx, shiftID, scheduler.BlockAfternoon, afternoon[i].Tasks, &order)
				if err != nil {
					return summary, err
				}
				summary.Tasks += n
			}
		}
	}

	if len(plan.Accepted) > 0 {
		if _, err := tx.Exec(ctx,
			`UPDATE cleaning_requests SET status = 'scheduled' WHERE id = ANY($1)`,
			plan.Accepted,
		); err != nil {
			return summary, fmt.Errorf("schedule accepted requests: %w", err)
		}
		summary.Scheduled = len(plan.Accepted)
	}
	if len(plan.Rejected) > 0 {
		if _, err := tx.Exec(ctx,
			`UPDATE cleaning_requests
			    SET status = 'rejected', rejected_at = now(), rejection_reason = 'no_shift'
			  WHERE id = ANY($1)`,
			plan.Rejected,
		); err != nil {
			return summary, fmt.Errorf("reject requests: %w", err)
		}
		summary.Rejected = len(plan.Rejected)
	}

	if err := tx.Commit(ctx); err != nil {
		return summary, fmt.Errorf("commit plan: %w", err)
	}
	return summary, nil
}

func loadAssignments(ctx context.Context, tx pgx.Tx) (map[int64][]int64, error) {
	const q = `
		SELECT residence_id, user_id
		FROM housekeeper_assignments
		ORDER BY residence_id, user_id`
	rows, err := tx.Query(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("load assignments: %w", err)
	}
	defer rows.Close()

	out := make(map[int64][]int64)
	for rows.Next() {
		var residenceID, userID int64
		if err := rows.Scan(&residenceID, &userID); err != nil {
			return nil, fmt.Errorf("scan assignment: %w", err)
		}
		out[residenceID] = append(out[residenceID], userID)
	}
	return out, rows.Err()
}

func loadResidenceCampus(ctx context.Context, tx pgx.Tx) (map[int64]int64, error) {
	const q = `SELECT id, campus_id FROM residences`
	rows, err := tx.Query(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("load residences: %w", err)
	}
	defer rows.Close()

	out := make(map[int64]int64)
	for rows.Next() {
		var id, campusID int64
		if err := rows.Scan(&id, &campusID); err != nil {
			return nil, fmt.Errorf("scan residence: %w", err)
		}
		out[id] = campusID
	}
	return out, rows.Err()
}

// splitByBlock separates morning and afternoon shifts and sorts each block by
// operator slot so the operator assigned to slot i works both blocks.
func splitByBlock(shifts []*scheduler.Shift) (morning, afternoon []*scheduler.Shift) {
	for _, shift := range shifts {
		if shift.Block == scheduler.BlockMorning {
			morning = append(morning, shift)
		} else {
			afternoon = append(afternoon, shift)
		}
	}
	sort.Slice(morning, func(i, j int) bool { return morning[i].OperatorSlot < morning[j].OperatorSlot })
	sort.Slice(afternoon, func(i, j int) bool { return afternoon[i].OperatorSlot < afternoon[j].OperatorSlot })
	return morning, afternoon
}

func insertShift(
	ctx context.Context,
	tx pgx.Tx,
	operatorID, supervisorID, campusID, residenceID int64,
	date time.Time,
) (int64, error) {
	const q = `
		INSERT INTO cleaning_shifts
		    (operator_id, supervisor_id, campus_id, shift_date,
		     start_time, end_time, status, residence_id)
		VALUES ($1, $2, $3, $4::date, '08:00', '17:00', 'planned', $5)
		RETURNING id`
	var id int64
	if err := tx.QueryRow(ctx, q,
		operatorID, supervisorID, campusID, date.Format("2006-01-02"), residenceID,
	).Scan(&id); err != nil {
		return 0, fmt.Errorf("insert shift: %w", err)
	}
	return id, nil
}

// insertTasks writes the ordered tasks of one block and computes their planned
// start/end from the block start, adding walking time between tasks.
func insertTasks(
	ctx context.Context,
	tx pgx.Tx,
	shiftID int64,
	block scheduler.Block,
	tasks []*scheduler.Task,
	order *int,
) (int, error) {
	cursor := 8 * 60
	if block == scheduler.BlockAfternoon {
		cursor = 13 * 60
	}

	inserted := 0
	for i, task := range tasks {
		travel := 0
		if i > 0 {
			travel = scheduler.TravelMinutes(tasks[i-1], task)
		}
		start := cursor + travel
		end := start + task.Duration
		cursor = end

		*order = *order + 1
		var requestID any
		if task.RequestID != nil {
			requestID = *task.RequestID
		}

		const q = `
			INSERT INTO cleaning_tasks
			    (shift_id, dorm_unit_id, cleaning_request_id, task_order,
			     status, block, planned_start_time, planned_end_time, travel_seconds)
			VALUES ($1, $2, $3, $4, 'pending', $5, $6, $7, $8)`
		if _, err := tx.Exec(ctx, q,
			shiftID, task.UnitID, requestID, *order, string(block),
			formatClock(start), formatClock(end), travel*60,
		); err != nil {
			return inserted, fmt.Errorf("insert task: %w", err)
		}
		inserted++
	}
	return inserted, nil
}

// formatClock renders minutes since midnight as HH:MM:SS.
func formatClock(minutes int) string {
	return fmt.Sprintf("%02d:%02d:00", minutes/60, minutes%60)
}
