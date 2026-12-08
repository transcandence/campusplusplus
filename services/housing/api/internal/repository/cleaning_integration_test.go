package repository

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/transcandence/campusplusplus/services/housing/api/internal/model"
	"github.com/transcandence/campusplusplus/services/housing/api/internal/scheduler"
)

// integrationPool opens TEST_DATABASE_URL and skips the test when it is not
// configured. The caller is responsible for cleaning up the rows it creates.
func integrationPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatalf("connect test database: %v", err)
	}
	if err := pool.Ping(context.Background()); err != nil {
		pool.Close()
		t.Fatalf("ping test database: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// TestCompleteTaskClosesCleaningAndStampsUnit checks the full lifecycle:
// in_progress task -> done, request completed, unit last_cleaned_at set, shift
// completed, and a second request for the same unit refused for 7 days.
func TestCompleteTaskClosesCleaningAndStampsUnit(t *testing.T) {
	pool := integrationPool(t)
	ctx := context.Background()
	suffix := time.Now().UnixNano()

	var campusID, residenceID, buildingID, floorID, unitID int64
	if err := pool.QueryRow(ctx,
		`INSERT INTO campuses (code, name) VALUES ($1, 'Integration Campus') RETURNING id`,
		fmt.Sprintf("test-%d", suffix),
	).Scan(&campusID); err != nil {
		t.Fatalf("insert campus: %v", err)
	}
	if err := pool.QueryRow(ctx,
		`INSERT INTO residences (campus_id, code, name, gender_policy)
		 VALUES ($1, $2, 'Integration Residence', 'male_only') RETURNING id`,
		campusID, fmt.Sprintf("%d", suffix%1_000_000_000),
	).Scan(&residenceID); err != nil {
		t.Fatalf("insert residence: %v", err)
	}
	if err := pool.QueryRow(ctx,
		`INSERT INTO buildings (residence_id, code, name)
		 VALUES ($1, 'A', 'Building A') RETURNING id`,
		residenceID,
	).Scan(&buildingID); err != nil {
		t.Fatalf("insert building: %v", err)
	}
	if err := pool.QueryRow(ctx,
		`INSERT INTO floors (building_id, floor_number) VALUES ($1, 0) RETURNING id`,
		buildingID,
	).Scan(&floorID); err != nil {
		t.Fatalf("insert floor: %v", err)
	}
	if err := pool.QueryRow(ctx,
		`INSERT INTO dorm_units (floor_id, unit_number, code, unit_type, capacity)
		 VALUES ($1, '1', $2, 'room', 1) RETURNING id`,
		floorID, fmt.Sprintf("T%d-1", suffix),
	).Scan(&unitID); err != nil {
		t.Fatalf("insert unit: %v", err)
	}

	studentID := suffix % 1_000_000_000
	var stayID int64
	if err := pool.QueryRow(ctx,
		`INSERT INTO stays (student_id, dorm_unit_id, start_date, end_date, status, assigned_by)
		 VALUES ($1, $2, current_date, current_date + 1, 'active', 1) RETURNING id`,
		studentID, unitID,
	).Scan(&stayID); err != nil {
		t.Fatalf("insert stay: %v", err)
	}

	tomorrow := time.Now().UTC().AddDate(0, 0, 1)
	isoYear, isoWeek := tomorrow.ISOWeek()
	var requestID int64
	if err := pool.QueryRow(ctx,
		`INSERT INTO cleaning_requests
		     (dorm_unit_id, student_id, stay_id, scheduled_date, slot, status, year, iso_week)
		 VALUES ($1, $2, $3, $4::date, 'morning', 'pending', $5, $6)
		 RETURNING id`,
		unitID, studentID, stayID, tomorrow.Format("2006-01-02"), isoYear, isoWeek,
	).Scan(&requestID); err != nil {
		t.Fatalf("insert request: %v", err)
	}

	operatorID := suffix % 1_000_000_000
	var shiftID int64
	if err := pool.QueryRow(ctx,
		`INSERT INTO cleaning_shifts
		     (operator_id, supervisor_id, campus_id, shift_date, start_time, end_time,
		      status, residence_id, block)
		 VALUES ($1, 1, $2, $3::date, '08:00', '12:00', 'planned', $4, 'morning')
		 RETURNING id`,
		operatorID, campusID, tomorrow.Format("2006-01-02"), residenceID,
	).Scan(&shiftID); err != nil {
		t.Fatalf("insert shift: %v", err)
	}

	var taskID int64
	if err := pool.QueryRow(ctx,
		`INSERT INTO cleaning_tasks
		     (shift_id, dorm_unit_id, cleaning_request_id, task_order, status,
		      block, planned_start_time, planned_end_time, travel_seconds, started_at)
		 VALUES ($1, $2, $3, 1, 'in_progress', 'morning', '08:00', '08:30', 0,
		         now() - interval '2 minutes')
		 RETURNING id`,
		shiftID, unitID, requestID,
	).Scan(&taskID); err != nil {
		t.Fatalf("insert task: %v", err)
	}

	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM cleaning_tasks WHERE id = $1`, taskID)
		_, _ = pool.Exec(ctx, `DELETE FROM cleaning_shifts WHERE id = $1`, shiftID)
		_, _ = pool.Exec(ctx, `DELETE FROM cleaning_requests WHERE id = $1`, requestID)
		_, _ = pool.Exec(ctx, `DELETE FROM stays WHERE id = $1`, stayID)
		_, _ = pool.Exec(ctx, `DELETE FROM dorm_units WHERE id = $1`, unitID)
		_, _ = pool.Exec(ctx, `DELETE FROM floors WHERE id = $1`, floorID)
		_, _ = pool.Exec(ctx, `DELETE FROM buildings WHERE id = $1`, buildingID)
		_, _ = pool.Exec(ctx, `DELETE FROM residences WHERE id = $1`, residenceID)
		_, _ = pool.Exec(ctx, `DELETE FROM campuses WHERE id = $1`, campusID)
	})

	repo := NewCleaningRepository(pool)
	task, err := repo.CompleteTask(ctx, taskID, operatorID)
	if err != nil {
		t.Fatalf("CompleteTask: %v", err)
	}
	if task.Status != model.CleaningTaskStatusDone {
		t.Fatalf("task status = %q, want done", task.Status)
	}

	var requestStatus string
	var lastCleaned *time.Time
	if err := pool.QueryRow(ctx,
		`SELECT status::text FROM cleaning_requests WHERE id = $1`, requestID,
	).Scan(&requestStatus); err != nil {
		t.Fatalf("read request status: %v", err)
	}
	if requestStatus != model.CleaningRequestStatusCompleted {
		t.Fatalf("request status = %q, want completed", requestStatus)
	}
	if err := pool.QueryRow(ctx,
		`SELECT last_cleaned_at FROM dorm_units WHERE id = $1`, unitID,
	).Scan(&lastCleaned); err != nil {
		t.Fatalf("read last_cleaned_at: %v", err)
	}
	if lastCleaned == nil {
		t.Fatal("last_cleaned_at was not stamped")
	}

	var shiftStatus string
	if err := pool.QueryRow(ctx,
		`SELECT status::text FROM cleaning_shifts WHERE id = $1`, shiftID,
	).Scan(&shiftStatus); err != nil {
		t.Fatalf("read shift status: %v", err)
	}
	if shiftStatus != model.CleaningShiftStatusCompleted {
		t.Fatalf("shift status = %q, want completed", shiftStatus)
	}

	if _, err := repo.CreateFromActiveStay(
		ctx, studentID, tomorrow, model.CleaningSlotMorning, isoYear, isoWeek,
	); !errors.Is(err, model.ErrUnitCleanedRecently) {
		t.Fatalf("second request error = %v, want ErrUnitCleanedRecently", err)
	}
}

// TestSupervisorViewsCancelAndSkip covers the added operational API paths:
// campus request/shift views, assignment listing/removal and operator task
// skip.
func TestSupervisorViewsAndSkip(t *testing.T) {
	pool := integrationPool(t)
	ctx := context.Background()
	suffix := time.Now().UnixNano()

	var campusID, residenceID, buildingID, floorID, unitID int64
	if err := pool.QueryRow(ctx,
		`INSERT INTO campuses (code, name) VALUES ($1, 'Ops Campus') RETURNING id`,
		fmt.Sprintf("ops-%d", suffix),
	).Scan(&campusID); err != nil {
		t.Fatalf("insert campus: %v", err)
	}
	if err := pool.QueryRow(ctx,
		`INSERT INTO residences (campus_id, code, name, gender_policy)
		 VALUES ($1, $2, 'Ops Residence', 'male_only') RETURNING id`,
		campusID, fmt.Sprintf("%d", suffix%1_000_000_000),
	).Scan(&residenceID); err != nil {
		t.Fatalf("insert residence: %v", err)
	}
	if err := pool.QueryRow(ctx,
		`INSERT INTO buildings (residence_id, code, name)
		 VALUES ($1, 'A', 'Building A') RETURNING id`,
		residenceID,
	).Scan(&buildingID); err != nil {
		t.Fatalf("insert building: %v", err)
	}
	if err := pool.QueryRow(ctx,
		`INSERT INTO floors (building_id, floor_number) VALUES ($1, 0) RETURNING id`,
		buildingID,
	).Scan(&floorID); err != nil {
		t.Fatalf("insert floor: %v", err)
	}
	if err := pool.QueryRow(ctx,
		`INSERT INTO dorm_units (floor_id, unit_number, code, unit_type, capacity)
		 VALUES ($1, '1', $2, 'room', 1) RETURNING id`,
		floorID, fmt.Sprintf("O%d-1", suffix),
	).Scan(&unitID); err != nil {
		t.Fatalf("insert unit: %v", err)
	}

	studentID := (suffix + 3) % 1_000_000_000
	var stayID int64
	if err := pool.QueryRow(ctx,
		`INSERT INTO stays (student_id, dorm_unit_id, start_date, end_date, status, assigned_by)
		 VALUES ($1, $2, current_date, current_date + 1, 'active', 1) RETURNING id`,
		studentID, unitID,
	).Scan(&stayID); err != nil {
		t.Fatalf("insert stay: %v", err)
	}

	tomorrow := time.Now().UTC().AddDate(0, 0, 1)
	isoYear, isoWeek := tomorrow.ISOWeek()
	repo := NewCleaningRepository(pool)
	created, err := repo.CreateFromActiveStay(
		ctx, studentID, tomorrow, model.CleaningSlotMorning, isoYear, isoWeek,
	)
	if err != nil {
		t.Fatalf("CreateFromActiveStay: %v", err)
	}
	requestID := created.ID

	studentRequests, err := repo.ListRequestsByStudent(ctx, studentID)
	if err != nil {
		t.Fatalf("ListRequestsByStudent: %v", err)
	}
	if len(studentRequests) != 1 || studentRequests[0].ID != requestID {
		t.Fatalf("student requests = %+v, want request %d", studentRequests, requestID)
	}
	if studentRequests[0].RejectionReason != nil {
		t.Fatalf("fresh request rejectionReason = %v, want nil", studentRequests[0].RejectionReason)
	}

	operatorID := (suffix + 4) % 1_000_000_000
	var assignmentID int64
	if err := pool.QueryRow(ctx,
		`INSERT INTO housekeeper_assignments (user_id, residence_id)
		 VALUES ($1, $2) RETURNING id`,
		operatorID, residenceID,
	).Scan(&assignmentID); err != nil {
		t.Fatalf("insert assignment: %v", err)
	}

	var shiftID, taskID int64
	if err := pool.QueryRow(ctx,
		`INSERT INTO cleaning_shifts
		     (operator_id, supervisor_id, campus_id, shift_date, start_time, end_time,
		      status, residence_id, block)
		 VALUES ($1, 1, $2, $3::date, '08:00', '12:00', 'planned', $4, 'morning')
		 RETURNING id`,
		operatorID, campusID, tomorrow.Format("2006-01-02"), residenceID,
	).Scan(&shiftID); err != nil {
		t.Fatalf("insert shift: %v", err)
	}
	if err := pool.QueryRow(ctx,
		`INSERT INTO cleaning_tasks
		     (shift_id, dorm_unit_id, cleaning_request_id, task_order, status, block)
		 VALUES ($1, $2, $3, 1, 'in_progress', 'morning')
		 RETURNING id`,
		shiftID, unitID, requestID,
	).Scan(&taskID); err != nil {
		t.Fatalf("insert task: %v", err)
	}

	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM cleaning_tasks WHERE id = $1`, taskID)
		_, _ = pool.Exec(ctx, `DELETE FROM cleaning_shifts WHERE id = $1`, shiftID)
		_, _ = pool.Exec(ctx, `DELETE FROM cleaning_requests WHERE id = $1`, requestID)
		_, _ = pool.Exec(ctx, `DELETE FROM stays WHERE id = $1`, stayID)
		_, _ = pool.Exec(ctx, `DELETE FROM housekeeper_assignments WHERE id = $1`, assignmentID)
		_, _ = pool.Exec(ctx, `DELETE FROM dorm_units WHERE id = $1`, unitID)
		_, _ = pool.Exec(ctx, `DELETE FROM floors WHERE id = $1`, floorID)
		_, _ = pool.Exec(ctx, `DELETE FROM buildings WHERE id = $1`, buildingID)
		_, _ = pool.Exec(ctx, `DELETE FROM residences WHERE id = $1`, residenceID)
		_, _ = pool.Exec(ctx, `DELETE FROM campuses WHERE id = $1`, campusID)
	})

	requests, err := repo.ListRequestsForCampus(ctx, campusID, model.CleaningRequestFilter{Date: &tomorrow})
	if err != nil {
		t.Fatalf("ListRequestsForCampus: %v", err)
	}
	if len(requests) != 1 || requests[0].ID != requestID {
		t.Fatalf("requests = %+v, want request %d", requests, requestID)
	}

	shifts, err := repo.ListShiftsForCampus(ctx, campusID, model.CleaningShiftFilter{Date: &tomorrow})
	if err != nil {
		t.Fatalf("ListShiftsForCampus: %v", err)
	}
	if len(shifts) != 1 || shifts[0].ID != shiftID {
		t.Fatalf("shifts = %+v, want shift %d", shifts, shiftID)
	}

	assignments, err := repo.ListHousekeeperAssignments(ctx, campusID, &residenceID)
	if err != nil {
		t.Fatalf("ListHousekeeperAssignments: %v", err)
	}
	if len(assignments) != 1 || assignments[0].ID != assignmentID {
		t.Fatalf("assignments = %+v, want %d", assignments, assignmentID)
	}

	task, err := repo.SkipTask(ctx, taskID, operatorID)
	if err != nil {
		t.Fatalf("SkipTask: %v", err)
	}
	if task.Status != model.CleaningTaskStatusSkipped {
		t.Fatalf("task status = %q, want skipped", task.Status)
	}
	var requestStatus string
	if err := pool.QueryRow(ctx,
		`SELECT status::text FROM cleaning_requests WHERE id = $1`, requestID,
	).Scan(&requestStatus); err != nil {
		t.Fatalf("read request status: %v", err)
	}
	if requestStatus != model.CleaningRequestStatusCancelled {
		t.Fatalf("request status = %q, want cancelled", requestStatus)
	}

	if err := repo.DeleteHousekeeperAssignment(ctx, assignmentID, campusID); err != nil {
		t.Fatalf("DeleteHousekeeperAssignment: %v", err)
	}
	assignments, err = repo.ListHousekeeperAssignments(ctx, campusID, &residenceID)
	if err != nil {
		t.Fatalf("ListHousekeeperAssignments after delete: %v", err)
	}
	if len(assignments) != 0 {
		t.Fatalf("assignments after delete = %+v, want empty", assignments)
	}
}

// TestWritePlanPersistsHalfDayPlan checks the plan -> database path: pairing
// selects one operator, both half-days are written, tasks keep their planned
// times/travel, the request becomes scheduled, and a second run is refused.
func TestWritePlanPersistsHalfDayPlan(t *testing.T) {
	pool := integrationPool(t)
	ctx := context.Background()
	suffix := time.Now().UnixNano()

	var campusID, residenceID, buildingID, floorID int64
	if err := pool.QueryRow(ctx,
		`INSERT INTO campuses (code, name) VALUES ($1, 'Write Plan Campus') RETURNING id`,
		fmt.Sprintf("write-%d", suffix),
	).Scan(&campusID); err != nil {
		t.Fatalf("insert campus: %v", err)
	}
	if err := pool.QueryRow(ctx,
		`INSERT INTO residences (campus_id, code, name, gender_policy)
		 VALUES ($1, $2, 'Write Plan Residence', 'male_only') RETURNING id`,
		campusID, fmt.Sprintf("%d", suffix%1_000_000_000),
	).Scan(&residenceID); err != nil {
		t.Fatalf("insert residence: %v", err)
	}
	if err := pool.QueryRow(ctx,
		`INSERT INTO buildings (residence_id, code, name)
		 VALUES ($1, 'A', 'Building A') RETURNING id`,
		residenceID,
	).Scan(&buildingID); err != nil {
		t.Fatalf("insert building: %v", err)
	}
	if err := pool.QueryRow(ctx,
		`INSERT INTO floors (building_id, floor_number) VALUES ($1, 0) RETURNING id`,
		buildingID,
	).Scan(&floorID); err != nil {
		t.Fatalf("insert floor: %v", err)
	}

	var livingID, commonID int64
	if err := pool.QueryRow(ctx,
		`INSERT INTO dorm_units (floor_id, unit_number, code, unit_type, capacity)
		 VALUES ($1, '1', $2, 'room', 1) RETURNING id`,
		floorID, fmt.Sprintf("W%d-1", suffix),
	).Scan(&livingID); err != nil {
		t.Fatalf("insert living unit: %v", err)
	}
	if err := pool.QueryRow(ctx,
		`INSERT INTO dorm_units (floor_id, unit_number, code, unit_type, capacity)
		 VALUES ($1, 'CORR', $2, 'corridor', 0) RETURNING id`,
		floorID, fmt.Sprintf("W%d-CORR", suffix),
	).Scan(&commonID); err != nil {
		t.Fatalf("insert common unit: %v", err)
	}

	studentID := (suffix + 1) % 1_000_000_000
	var stayID, requestID int64
	if err := pool.QueryRow(ctx,
		`INSERT INTO stays (student_id, dorm_unit_id, start_date, end_date, status, assigned_by)
		 VALUES ($1, $2, current_date, current_date + 1, 'active', 1) RETURNING id`,
		studentID, livingID,
	).Scan(&stayID); err != nil {
		t.Fatalf("insert stay: %v", err)
	}

	tomorrow := time.Now().UTC().AddDate(0, 0, 1)
	isoYear, isoWeek := tomorrow.ISOWeek()
	if err := pool.QueryRow(ctx,
		`INSERT INTO cleaning_requests
		     (dorm_unit_id, student_id, stay_id, scheduled_date, slot, status, year, iso_week)
		 VALUES ($1, $2, $3, $4::date, 'morning', 'pending', $5, $6)
		 RETURNING id`,
		livingID, studentID, stayID, tomorrow.Format("2006-01-02"), isoYear, isoWeek,
	).Scan(&requestID); err != nil {
		t.Fatalf("insert request: %v", err)
	}

	operatorID := (suffix + 2) % 1_000_000_000
	if _, err := pool.Exec(ctx,
		`INSERT INTO housekeeper_assignments (user_id, residence_id)
		 VALUES ($1, $2)`,
		operatorID, residenceID,
	); err != nil {
		t.Fatalf("insert assignment: %v", err)
	}

	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM cleaning_tasks WHERE shift_id IN
			(SELECT id FROM cleaning_shifts WHERE campus_id = $1)`, campusID)
		_, _ = pool.Exec(ctx, `DELETE FROM cleaning_shifts WHERE campus_id = $1`, campusID)
		_, _ = pool.Exec(ctx, `DELETE FROM cleaning_requests WHERE id = $1`, requestID)
		_, _ = pool.Exec(ctx, `DELETE FROM stays WHERE id = $1`, stayID)
		_, _ = pool.Exec(ctx, `DELETE FROM housekeeper_assignments WHERE user_id = $1`, operatorID)
		_, _ = pool.Exec(ctx, `DELETE FROM dorm_units WHERE id IN ($1, $2)`, livingID, commonID)
		_, _ = pool.Exec(ctx, `DELETE FROM floors WHERE id = $1`, floorID)
		_, _ = pool.Exec(ctx, `DELETE FROM buildings WHERE id = $1`, buildingID)
		_, _ = pool.Exec(ctx, `DELETE FROM residences WHERE id = $1`, residenceID)
		_, _ = pool.Exec(ctx, `DELETE FROM campuses WHERE id = $1`, campusID)
	})

	request := requestID
	morning := &scheduler.Shift{
		Block:     scheduler.BlockMorning,
		Residence: residenceID,
		Tasks: []*scheduler.Task{{
			Block: scheduler.BlockMorning, Residence: residenceID,
			UnitID: livingID, UnitCode: "W-LIVING", Building: "A", Floor: 0,
			UnitType: scheduler.UnitRoom, Duration: 30, RequestID: &request,
		}},
	}
	afternoon := &scheduler.Shift{
		Block:     scheduler.BlockAfternoon,
		Residence: residenceID,
		Tasks: []*scheduler.Task{{
			Block: scheduler.BlockAfternoon, Residence: residenceID,
			UnitID: commonID, UnitCode: "W-CORR", Building: "A", Floor: 0,
			UnitType: scheduler.UnitCorridor, Duration: 15,
		}},
	}
	plan := scheduler.Plan{
		Shifts:     []*scheduler.Shift{morning, afternoon},
		Accepted:   []int64{requestID},
		Rejected:   nil,
		NoCapacity: nil,
	}

	repo := NewCleaningRepository(pool)
	summary, err := repo.WritePlan(ctx, tomorrow, plan, 1)
	if err != nil {
		t.Fatalf("WritePlan: %v", err)
	}
	if summary.Shifts != 2 || summary.Tasks != 2 || summary.Scheduled != 1 {
		t.Fatalf("summary = %+v, want shifts=2 tasks=2 scheduled=1", summary)
	}

	var requestStatus string
	if err := pool.QueryRow(ctx,
		`SELECT status::text FROM cleaning_requests WHERE id = $1`, requestID,
	).Scan(&requestStatus); err != nil {
		t.Fatalf("read request status: %v", err)
	}
	if requestStatus != model.CleaningRequestStatusScheduled {
		t.Fatalf("request status = %q, want scheduled", requestStatus)
	}

	var shiftCount, taskCount int
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM cleaning_shifts WHERE campus_id = $1 AND shift_date = $2::date`,
		campusID, tomorrow.Format("2006-01-02"),
	).Scan(&shiftCount); err != nil {
		t.Fatalf("count shifts: %v", err)
	}
	if err := pool.QueryRow(ctx,
		`SELECT count(*) FROM cleaning_tasks t
		   JOIN cleaning_shifts s ON s.id = t.shift_id
		  WHERE s.campus_id = $1 AND s.shift_date = $2::date`,
		campusID, tomorrow.Format("2006-01-02"),
	).Scan(&taskCount); err != nil {
		t.Fatalf("count tasks: %v", err)
	}
	if shiftCount != 2 || taskCount != 2 {
		t.Fatalf("shifts=%d tasks=%d, want 2/2", shiftCount, taskCount)
	}

	var block, plannedStart, plannedEnd string
	var travel int
	if err := pool.QueryRow(ctx,
		`SELECT t.block::text, t.planned_start_time::text, t.planned_end_time::text, t.travel_seconds
		   FROM cleaning_tasks t
		   JOIN cleaning_shifts s ON s.id = t.shift_id
		  WHERE s.campus_id = $1 AND s.shift_date = $2::date
		    AND t.cleaning_request_id = $3`,
		campusID, tomorrow.Format("2006-01-02"), requestID,
	).Scan(&block, &plannedStart, &plannedEnd, &travel); err != nil {
		t.Fatalf("read task timing: %v", err)
	}
	if block != string(scheduler.BlockMorning) || plannedStart != "08:00:00" || plannedEnd != "08:30:00" {
		t.Fatalf("task timing = %s %s-%s, want morning 08:00-08:30", block, plannedStart, plannedEnd)
	}
	if travel != 0 {
		t.Fatalf("travel = %d, want 0", travel)
	}

	if _, err := repo.WritePlan(ctx, tomorrow, plan, 1); err == nil {
		t.Fatal("second WritePlan succeeded, want idempotence error")
	}
}
