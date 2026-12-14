package repository

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/transcandence/campusplusplus/services/housing/api/internal/scheduler"
)

// ErrPlanAlreadyExists is returned by WritePlan when a plan for the same
// date and campus already exists. Callers (the scheduler retry loop) treat
// it as a benign no-op: a duplicate run — e.g. a restart catch-up or a
// second replica — must not be retried or logged as a failure.
var ErrPlanAlreadyExists = errors.New("a plan already exists for this date and campus")

// ErrPlanInfeasible is returned by WritePlan when the computed plan needs
// more operator-days than the campus budget. Retrying cannot fix it within
// the same run.
var ErrPlanInfeasible = errors.New("plan is infeasible")

type WriteSummary struct {
	Shifts    int
	Tasks     int
	Scheduled int
	Rejected  int
}

func (r *CleaningRepository) WritePlan(
	ctx context.Context,
	date time.Time,
	plan scheduler.Plan,
	supervisorID int64,
) (WriteSummary, error) {
	summary := WriteSummary{}
	if len(plan.OverBudget) > 0 {
		return summary, fmt.Errorf(
			"%w: not enough operator-days for residences %v",
			ErrPlanInfeasible, plan.OverBudget,
		)
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return summary, fmt.Errorf("begin plan tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	campusByResidence, err := loadResidenceCampus(ctx, tx)
	if err != nil {
		return summary, err
	}

	shiftsByCampus := make(map[int64][]*scheduler.Shift)
	campusIDs := make([]int64, 0)
	for _, shift := range plan.Shifts {
		campusID := campusByResidence[shift.Residence]
		if _, ok := shiftsByCampus[campusID]; !ok {
			campusIDs = append(campusIDs, campusID)
		}
		shiftsByCampus[campusID] = append(shiftsByCampus[campusID], shift)
	}
	sort.Slice(campusIDs, func(i, j int) bool { return campusIDs[i] < campusIDs[j] })

	for _, campusID := range campusIDs {
		key := fmt.Sprintf("cleaning-plan:%s:%d", date.Format("2006-01-02"), campusID)
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, key); err != nil {
			return summary, fmt.Errorf("lock plan run: %w", err)
		}
	}

	if len(campusIDs) > 0 {
		var existing int
		if err := tx.QueryRow(ctx,
			`SELECT count(*) FROM cleaning_shifts
			  WHERE shift_date = $1::date
			    AND campus_id = ANY($2)`,
			date.Format("2006-01-02"), campusIDs,
		).Scan(&existing); err != nil {
			return summary, fmt.Errorf("check existing plan: %w", err)
		}
		if existing > 0 {
			return summary, fmt.Errorf(
				"%w for %s on campus %v",
				ErrPlanAlreadyExists, date.Format("2006-01-02"), campusIDs,
			)
		}
	}

	for _, campusID := range campusIDs {
		shifts := shiftsByCampus[campusID]
		pairs, singles := scheduler.PairShifts(shifts)
		for _, pair := range pairs {
			if err := insertBlock(ctx, tx, supervisorID, campusID, date, pair.Morning, &summary); err != nil {
				return summary, err
			}
			if err := insertBlock(ctx, tx, supervisorID, campusID, date, pair.Afternoon, &summary); err != nil {
				return summary, err
			}
		}
		for _, single := range singles {
			if err := insertBlock(ctx, tx, supervisorID, campusID, date, single, &summary); err != nil {
				return summary, err
			}
		}
	}

	if len(plan.Accepted) > 0 {
		if _, err := tx.Exec(ctx,
			`UPDATE cleaning_requests
			    SET status = 'scheduled'
			  WHERE id = ANY($1)
			    AND status = 'pending'`,
			plan.Accepted,
		); err != nil {
			return summary, fmt.Errorf("schedule accepted requests: %w", err)
		}
		summary.Scheduled = len(plan.Accepted)
	}
	if len(plan.Rejected) > 0 {
		if err := updateRejections(ctx, tx, plan); err != nil {
			return summary, err
		}
		summary.Rejected = len(plan.Rejected)
	}

	if err := tx.Commit(ctx); err != nil {
		return summary, fmt.Errorf("commit plan: %w", err)
	}
	return summary, nil
}

func updateRejections(
	ctx context.Context,
	tx pgx.Tx,
	plan scheduler.Plan,
) error {
	noCapacity := make(map[int64]struct{}, len(plan.NoCapacity))
	for _, id := range plan.NoCapacity {
		noCapacity[id] = struct{}{}
	}

	byReason := make(map[string][]int64)
	for _, id := range plan.Rejected {
		reason := plan.RejectReasons[id]
		if reason == "" {
			if _, ok := noCapacity[id]; ok {
				reason = scheduler.RejectNoCapacity
			} else {
				reason = scheduler.RejectNoShift
			}
		}
		byReason[reason] = append(byReason[reason], id)
	}

	reasons := make([]string, 0, len(byReason))
	for reason := range byReason {
		reasons = append(reasons, reason)
	}
	sort.Slice(reasons, func(i, j int) bool { return reasons[i] < reasons[j] })

	for _, reason := range reasons {
		if _, err := tx.Exec(ctx,
			`UPDATE cleaning_requests
			    SET status = 'rejected', rejected_at = now(), rejection_reason = $2
			  WHERE id = ANY($1)
			    AND status = 'pending'`,
			byReason[reason], reason,
		); err != nil {
			return fmt.Errorf("reject requests as %s: %w", reason, err)
		}
	}
	return nil
}

func insertBlock(
	ctx context.Context,
	tx pgx.Tx,
	supervisorID, campusID int64,
	date time.Time,
	shift *scheduler.Shift,
	summary *WriteSummary,
) error {
	shiftID, err := insertShift(ctx, tx, supervisorID, campusID, shift.Residence, date, shift.Block)
	if err != nil {
		return err
	}
	summary.Shifts++

	order := 0
	n, err := insertTasks(ctx, tx, shiftID, shift.Block, shift.Tasks, &order)
	if err != nil {
		return err
	}
	summary.Tasks += n
	return nil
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

func insertShift(
	ctx context.Context,
	tx pgx.Tx,
	supervisorID, campusID, residenceID int64,
	date time.Time,
	block scheduler.Block,
) (int64, error) {
	start, end := "08:00", "12:00"
	if block == scheduler.BlockAfternoon {
		start, end = "13:00", "17:00"
	}

	const q = `
		INSERT INTO cleaning_shifts
		    (operator_id, supervisor_id, campus_id, shift_date,
		     start_time, end_time, status, residence_id, block)
		VALUES (NULL, $1, $2, $3::date, $4, $5, 'planned', $6, $7::cleaning_slot)
		RETURNING id`
	var id int64
	if err := tx.QueryRow(ctx, q,
		supervisorID, campusID, date.Format("2006-01-02"),
		start, end, residenceID, string(block),
	).Scan(&id); err != nil {
		return 0, fmt.Errorf("insert shift: %w", err)
	}
	return id, nil
}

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

func formatClock(minutes int) string {
	return fmt.Sprintf("%02d:%02d:00", minutes/60, minutes%60)
}
