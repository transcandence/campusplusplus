package repository

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/transcandence/campusplusplus/services/housing/api/internal/scheduler"
)

// WriteSummary reports what a WritePlan call persisted. Shifts counts
// half-day shift rows (two per full operator-day).
type WriteSummary struct {
	Shifts    int
	Tasks     int
	Scheduled int
	Rejected  int
}

// WritePlan persists a computed plan for one day.
//
// A database cleaning_shift is now one operator half-day: the plan's morning
// and afternoon shifts become separate rows, each with its own block, times and
// residence. The same operator still works both blocks of a residence; global
// pairing can later pair blocks across residences. Operators are taken from
// housekeeper_assignments (one residence per operator) in id order.
//
// Everything runs in one transaction: on any error nothing is written. If a
// plan already exists for the date and campus, the call is refused
// (idempotence).
func (r *CleaningRepository) WritePlan(
	ctx context.Context,
	date time.Time,
	plan scheduler.Plan,
	supervisorID int64,
) (WriteSummary, error) {
	summary := WriteSummary{}
	if len(plan.OverBudget) > 0 {
		return summary, fmt.Errorf(
			"plan is infeasible: not enough operator-days for residences %v",
			plan.OverBudget,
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

	// Group shifts by campus: the only pairing constraint is the campus.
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

	// Serialize concurrent runs per (campus, date), then refuse to overwrite
	// an existing plan for the same campus. The lock is released on commit or
	// rollback.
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
				"a plan already exists for %s on campus %v",
				date.Format("2006-01-02"), campusIDs,
			)
		}
	}

	assignments, err := loadAssignments(ctx, tx)
	if err != nil {
		return summary, err
	}

	for _, campusID := range campusIDs {
		shifts := shiftsByCampus[campusID]
		pairs, singles := scheduler.PairShifts(shifts)
		campusPool := campusOperatorPool(shifts, assignments)
		pairOps, singleOps, err := pickOperators(pairs, singles, assignments, campusPool)
		if err != nil {
			return summary, err
		}

		for i, pair := range pairs {
			if err := insertBlock(ctx, tx, pairOps[i], supervisorID, campusID, date, pair.Morning, &summary); err != nil {
				return summary, err
			}
			if err := insertBlock(ctx, tx, pairOps[i], supervisorID, campusID, date, pair.Afternoon, &summary); err != nil {
				return summary, err
			}
		}
		for i, single := range singles {
			if err := insertBlock(ctx, tx, singleOps[i], supervisorID, campusID, date, single, &summary); err != nil {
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

// updateRejections groups rejected requests by reason and stamps the audit
// columns. Requests without an explicit reason default to no_shift, except the
// no_capacity subset kept for backward compatibility.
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

// insertBlock writes one half-day shift and its ordered tasks.
func insertBlock(
	ctx context.Context,
	tx pgx.Tx,
	operatorID, supervisorID, campusID int64,
	date time.Time,
	shift *scheduler.Shift,
	summary *WriteSummary,
) error {
	shiftID, err := insertShift(ctx, tx, operatorID, supervisorID, campusID, shift.Residence, date, shift.Block)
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

// campusOperatorPool returns the union of the operators assigned to the
// residences of one campus, sorted and deduplicated.
func campusOperatorPool(shifts []*scheduler.Shift, byResidence map[int64][]int64) []int64 {
	seen := make(map[int64]struct{})
	pool := make([]int64, 0)
	for _, shift := range shifts {
		for _, operator := range byResidence[shift.Residence] {
			if _, ok := seen[operator]; ok {
				continue
			}
			seen[operator] = struct{}{}
			pool = append(pool, operator)
		}
	}
	sort.Slice(pool, func(i, j int) bool { return pool[i] < pool[j] })
	return pool
}

// pickOperators assigns one distinct operator to every pair and every single.
// It prefers operators assigned to the pair's residence(s) and falls back to
// the campus pool, which is the only constraint the scheduler keeps (same
// campus).
func pickOperators(
	pairs []scheduler.Pair,
	singles []*scheduler.Shift,
	byResidence map[int64][]int64,
	campusPool []int64,
) (pairOps []int64, singleOps []int64, err error) {
	used := make(map[int64]struct{})

	pick := func(preferred []int64) (int64, bool) {
		for _, operator := range preferred {
			if _, ok := used[operator]; ok {
				continue
			}
			used[operator] = struct{}{}
			return operator, true
		}
		for _, operator := range campusPool {
			if _, ok := used[operator]; ok {
				continue
			}
			used[operator] = struct{}{}
			return operator, true
		}
		return 0, false
	}

	pairOps = make([]int64, len(pairs))
	for i, pair := range pairs {
		operator, ok := pick(pairPreferredPool(pair, byResidence))
		if !ok {
			return nil, nil, fmt.Errorf("not enough operators assigned on this campus for %d pairs and %d half-days",
				len(pairs), len(singles))
		}
		pairOps[i] = operator
	}

	singleOps = make([]int64, len(singles))
	for i, single := range singles {
		operator, ok := pick(byResidence[single.Residence])
		if !ok {
			return nil, nil, fmt.Errorf("not enough operators assigned on this campus for %d pairs and %d half-days",
				len(pairs), len(singles))
		}
		singleOps[i] = operator
	}

	return pairOps, singleOps, nil
}

// pairPreferredPool lists the operators assigned to the residence(s) of a pair.
func pairPreferredPool(pair scheduler.Pair, byResidence map[int64][]int64) []int64 {
	morning := byResidence[pair.Morning.Residence]
	if pair.Morning.Residence == pair.Afternoon.Residence {
		return morning
	}
	afternoon := byResidence[pair.Afternoon.Residence]
	out := make([]int64, 0, len(morning)+len(afternoon))
	out = append(out, morning...)
	out = append(out, afternoon...)
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })

	dedup := out[:0]
	for _, operator := range out {
		if len(dedup) == 0 || dedup[len(dedup)-1] != operator {
			dedup = append(dedup, operator)
		}
	}
	return dedup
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

func insertShift(
	ctx context.Context,
	tx pgx.Tx,
	operatorID, supervisorID, campusID, residenceID int64,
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
		VALUES ($1, $2, $3, $4::date, $5, $6, 'planned', $7, $8::cleaning_slot)
		RETURNING id`
	var id int64
	if err := tx.QueryRow(ctx, q,
		operatorID, supervisorID, campusID, date.Format("2006-01-02"),
		start, end, residenceID, string(block),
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
