package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/transcandence/campusplusplus/services/housing/api/internal/repository"
	"github.com/transcandence/campusplusplus/services/housing/api/internal/service"
)

// This test exercises the real chain: HTTP handler -> service -> repository ->
// PostgreSQL. It is skipped unless TEST_DATABASE_URL is set. It truncates the
// housing tables, so point it at a disposable database (campus_housing_test).

type housingFixture struct {
	campusID    int64
	residenceID int64
	unit1ID     int64
	unit2ID     int64
	shift1ID    int64
	shift2ID    int64
	task1ID     int64
	task2ID     int64
	task3ID     int64
}

func integrationPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatalf("connecting to test database: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := pool.Ping(context.Background()); err != nil {
		t.Fatalf("pinging test database: %v", err)
	}
	return pool
}

func seedHousingFixture(t *testing.T, pool *pgxpool.Pool, shiftDate string) housingFixture {
	t.Helper()
	ctx := context.Background()
	var f housingFixture

	if err := pool.QueryRow(ctx, `SELECT id FROM campuses WHERE code = 'rabat'`).Scan(&f.campusID); err != nil {
		t.Fatalf("resolving rabat campus: %v", err)
	}

	if err := pool.QueryRow(ctx, `
		INSERT INTO residences (campus_id, code, name, gender_policy)
		VALUES ($1, '12', 'Residence 12', 'female_only')
		RETURNING id`, f.campusID).Scan(&f.residenceID); err != nil {
		t.Fatalf("inserting residence: %v", err)
	}

	var buildingID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO buildings (residence_id, code, name)
		VALUES ($1, 'A', 'Building A')
		RETURNING id`, f.residenceID).Scan(&buildingID); err != nil {
		t.Fatalf("inserting building: %v", err)
	}

	var floorID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO floors (building_id, floor_number)
		VALUES ($1, 2)
		RETURNING id`, buildingID).Scan(&floorID); err != nil {
		t.Fatalf("inserting floor: %v", err)
	}

	if err := pool.QueryRow(ctx, `
		INSERT INTO dorm_units (floor_id, unit_number, unit_type, capacity)
		VALUES ($1, '1', 'room', 1)
		RETURNING id`, floorID).Scan(&f.unit1ID); err != nil {
		t.Fatalf("inserting unit 1: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO dorm_units (floor_id, unit_number, unit_type, capacity)
		VALUES ($1, '2', 'apart', 2)
		RETURNING id`, floorID).Scan(&f.unit2ID); err != nil {
		t.Fatalf("inserting unit 2: %v", err)
	}

	if _, err := pool.Exec(ctx, `
		INSERT INTO stays (student_id, dorm_unit_id, start_date, end_date, status, assigned_by)
		VALUES (1, $1, CURRENT_DATE - 1, CURRENT_DATE + 30, 'active', 13)`, f.unit1ID); err != nil {
		t.Fatalf("inserting active stay: %v", err)
	}

	// Operator 2 works the first shift; operator 99 works a second one so we
	// can test cross-operator scoping.
	if err := pool.QueryRow(ctx, `
		INSERT INTO cleaning_shifts (operator_id, supervisor_id, campus_id, shift_date)
		VALUES (2, 14, $1, $2::date)
		RETURNING id`, f.campusID, shiftDate).Scan(&f.shift1ID); err != nil {
		t.Fatalf("inserting operator shift: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO cleaning_shifts (operator_id, supervisor_id, campus_id, shift_date)
		VALUES (99, 14, $1, $2::date)
		RETURNING id`, f.campusID, shiftDate).Scan(&f.shift2ID); err != nil {
		t.Fatalf("inserting other operator shift: %v", err)
	}

	if err := pool.QueryRow(ctx, `
		INSERT INTO cleaning_tasks (shift_id, dorm_unit_id, task_order, status)
		VALUES ($1, $2, 1, 'pending')
		RETURNING id`, f.shift1ID, f.unit1ID).Scan(&f.task1ID); err != nil {
		t.Fatalf("inserting task 1: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO cleaning_tasks (shift_id, dorm_unit_id, task_order, status)
		VALUES ($1, $2, 2, 'in_progress')
		RETURNING id`, f.shift1ID, f.unit2ID).Scan(&f.task2ID); err != nil {
		t.Fatalf("inserting task 2: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO cleaning_tasks (shift_id, dorm_unit_id, task_order, status)
		VALUES ($1, $2, 1, 'pending')
		RETURNING id`, f.shift2ID, f.unit2ID).Scan(&f.task3ID); err != nil {
		t.Fatalf("inserting task 3: %v", err)
	}

	return f
}

func integrationRouter(pool *pgxpool.Pool, claims *Claims) *gin.Engine {
	gin.SetMode(gin.TestMode)
	loc := time.FixedZone("Casa", 3600)
	repo := repository.NewCleaningRepository(pool)
	svc := service.NewCleaningService(repo, loc)
	h := NewHousingHandler(svc, nil, nil)

	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Header("X-Request-Id", testRequestID)
		c.Set("requestId", testRequestID)
		if claims != nil {
			c.Set("userID", claims.UserID)
			c.Set("role", claims.Role)
			c.Set("workerRole", claims.WorkerRole)
			c.Set("campusID", claims.CampusID)
			c.Set("sessionID", claims.SessionID)
		}
		c.Next()
	})
	RegisterHandlers(r, h)
	return r
}

func integrationRequest(t *testing.T, r http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	var reader *strings.Reader
	if body == "" {
		reader = strings.NewReader("")
	} else {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestIntegrationCleaningFlow(t *testing.T) {
	pool := integrationPool(t)
	ctx := context.Background()

	if _, err := pool.Exec(ctx, `
		TRUNCATE cleaning_tasks, cleaning_shifts, cleaning_requests, stays,
		         housekeeper_assignments, dorm_units, floors, buildings, residences
		RESTART IDENTITY CASCADE`); err != nil {
		t.Fatalf("truncating housing tables: %v", err)
	}

	loc := time.FixedZone("Casa", 3600)
	now := time.Now().In(loc)
	tomorrow := time.Date(now.Year(), now.Month(), now.Day()+1, 12, 0, 0, 0, loc)
	tomorrowStr := tomorrow.Format("2006-01-02")

	f := seedHousingFixture(t, pool, tomorrowStr)

	student := &Claims{UserID: 1, Role: "student"}
	operator := &Claims{UserID: 2, Role: "worker", WorkerRole: "housekeeper_operator", CampusID: f.campusID}
	supervisor := &Claims{UserID: 14, Role: "worker", WorkerRole: "housekeeper_supervisor", CampusID: f.campusID}
	manager := &Claims{UserID: 13, Role: "worker", WorkerRole: "housing_manager", CampusID: f.campusID}

	// --- createCleaningRequest -------------------------------------------
	r := integrationRouter(pool, student)
	w := integrationRequest(t, r, http.MethodPost, "/housing/cleaning-requests",
		fmt.Sprintf(`{"slot":"morning","scheduledDate":%q}`, tomorrowStr))
	if w.Code != http.StatusCreated {
		t.Fatalf("create: status = %d, want 201 (body: %s)", w.Code, w.Body.String())
	}

	var created struct {
		ID           int64  `json:"id"`
		DormUnitID   int64  `json:"dormUnitId"`
		StudentID    int64  `json:"studentId"`
		Slot         string `json:"slot"`
		Status       string `json:"status"`
		ScheduledDay string `json:"scheduledDate"`
		Year         int    `json:"year"`
		ISOWeek      int    `json:"isoWeek"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatalf("create: decoding body: %v", err)
	}
	if created.DormUnitID != f.unit1ID || created.StudentID != 1 || created.Slot != "morning" || created.Status != "pending" {
		t.Fatalf("create: unexpected body: %+v", created)
	}
	if created.ScheduledDay != tomorrowStr {
		t.Fatalf("create: scheduledDate = %q, want %q", created.ScheduledDay, tomorrowStr)
	}
	if created.Year == 0 || created.ISOWeek == 0 {
		t.Fatalf("create: missing ISO year/week: %+v", created)
	}

	var dbStudentID, dbUnitID int64
	var dbSlot, dbStatus string
	if err := pool.QueryRow(ctx, `
		SELECT student_id, dorm_unit_id, slot, status
		FROM cleaning_requests WHERE id = $1`, created.ID).Scan(&dbStudentID, &dbUnitID, &dbSlot, &dbStatus); err != nil {
		t.Fatalf("create: reading DB row: %v", err)
	}
	if dbStudentID != 1 || dbUnitID != f.unit1ID || dbSlot != "morning" || dbStatus != "pending" {
		t.Fatalf("create: DB row = %d/%d/%s/%s", dbStudentID, dbUnitID, dbSlot, dbStatus)
	}

	// Same unit, same ISO week -> 409.
	w = integrationRequest(t, r, http.MethodPost, "/housing/cleaning-requests",
		fmt.Sprintf(`{"slot":"afternoon","scheduledDate":%q}`, tomorrowStr))
	if w.Code != http.StatusConflict {
		t.Fatalf("duplicate create: status = %d, want 409 (body: %s)", w.Code, w.Body.String())
	}

	// --- listMyCleaningRequests ------------------------------------------
	r = integrationRouter(pool, student)
	w = integrationRequest(t, r, http.MethodGet, "/housing/me/cleaning-requests", "")
	if w.Code != http.StatusOK {
		t.Fatalf("list my requests: status = %d, want 200 (body: %s)", w.Code, w.Body.String())
	}
	var requests []struct {
		ID   int64  `json:"id"`
		Slot string `json:"slot"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &requests); err != nil {
		t.Fatalf("list my requests: decoding body: %v", err)
	}
	if len(requests) != 1 || requests[0].ID != created.ID || requests[0].Slot != "morning" {
		t.Fatalf("list my requests: unexpected body: %+v", requests)
	}

	// --- listMyShifts -----------------------------------------------------
	r = integrationRouter(pool, operator)
	w = integrationRequest(t, r, http.MethodGet, "/housing/me/shifts?date="+tomorrowStr, "")
	if w.Code != http.StatusOK {
		t.Fatalf("list my shifts: status = %d, want 200 (body: %s)", w.Code, w.Body.String())
	}
	var shifts []struct {
		ID         int64  `json:"id"`
		OperatorID int64  `json:"operatorId"`
		ShiftDate  string `json:"shiftDate"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &shifts); err != nil {
		t.Fatalf("list my shifts: decoding body: %v", err)
	}
	if len(shifts) != 1 || shifts[0].ID != f.shift1ID || shifts[0].OperatorID != 2 || shifts[0].ShiftDate != tomorrowStr {
		t.Fatalf("list my shifts: unexpected body: %+v", shifts)
	}

	// --- listCleaningTasks (operator scope + cross-operator filter) ------
	r = integrationRouter(pool, operator)
	w = integrationRequest(t, r, http.MethodGet, "/housing/cleaning-tasks", "")
	if w.Code != http.StatusOK {
		t.Fatalf("operator list tasks: status = %d, want 200 (body: %s)", w.Code, w.Body.String())
	}
	var tasks []struct {
		ID      int64  `json:"id"`
		ShiftID int64  `json:"shiftId"`
		Status  string `json:"status"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &tasks); err != nil {
		t.Fatalf("operator list tasks: decoding body: %v", err)
	}
	if len(tasks) != 2 {
		t.Fatalf("operator list tasks: got %d tasks, want 2 (body: %+v)", len(tasks), tasks)
	}
	for _, task := range tasks {
		if task.ShiftID != f.shift1ID {
			t.Fatalf("operator list tasks leaked shift %d", task.ShiftID)
		}
	}

	// Another operator's shiftId must return an empty list, not their tasks.
	w = integrationRequest(t, r, http.MethodGet, fmt.Sprintf("/housing/cleaning-tasks?shiftId=%d", f.shift2ID), "")
	if w.Code != http.StatusOK {
		t.Fatalf("cross-operator list: status = %d, want 200 (body: %s)", w.Code, w.Body.String())
	}
	if err := json.Unmarshal(w.Body.Bytes(), &tasks); err != nil {
		t.Fatalf("cross-operator list: decoding body: %v", err)
	}
	if len(tasks) != 0 {
		t.Fatalf("cross-operator list leaked %d tasks", len(tasks))
	}

	// --- start / complete state machine ----------------------------------
	// Completing a pending task is illegal.
	w = integrationRequest(t, r, http.MethodPost, fmt.Sprintf("/housing/cleaning-tasks/%d/complete", f.task1ID), "")
	if w.Code != http.StatusConflict {
		t.Fatalf("complete pending: status = %d, want 409 (body: %s)", w.Code, w.Body.String())
	}
	// Start it.
	w = integrationRequest(t, r, http.MethodPost, fmt.Sprintf("/housing/cleaning-tasks/%d/start", f.task1ID), "")
	if w.Code != http.StatusOK {
		t.Fatalf("start task: status = %d, want 200 (body: %s)", w.Code, w.Body.String())
	}
	// Starting twice is illegal.
	w = integrationRequest(t, r, http.MethodPost, fmt.Sprintf("/housing/cleaning-tasks/%d/start", f.task1ID), "")
	if w.Code != http.StatusConflict {
		t.Fatalf("start twice: status = %d, want 409 (body: %s)", w.Code, w.Body.String())
	}
	// Complete it and check completedAt.
	w = integrationRequest(t, r, http.MethodPost, fmt.Sprintf("/housing/cleaning-tasks/%d/complete", f.task1ID), "")
	if w.Code != http.StatusOK {
		t.Fatalf("complete task: status = %d, want 200 (body: %s)", w.Code, w.Body.String())
	}
	var completed struct {
		Status      string  `json:"status"`
		CompletedAt *string `json:"completedAt"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &completed); err != nil {
		t.Fatalf("complete task: decoding body: %v", err)
	}
	if completed.Status != "done" || completed.CompletedAt == nil || *completed.CompletedAt == "" {
		t.Fatalf("complete task: unexpected body: %+v", completed)
	}
	// Starting an already in_progress task is illegal.
	w = integrationRequest(t, r, http.MethodPost, fmt.Sprintf("/housing/cleaning-tasks/%d/start", f.task2ID), "")
	if w.Code != http.StatusConflict {
		t.Fatalf("start in_progress: status = %d, want 409 (body: %s)", w.Code, w.Body.String())
	}
	// Another operator's task is 404.
	w = integrationRequest(t, r, http.MethodPost, fmt.Sprintf("/housing/cleaning-tasks/%d/start", f.task3ID), "")
	if w.Code != http.StatusNotFound {
		t.Fatalf("start other operator task: status = %d, want 404 (body: %s)", w.Code, w.Body.String())
	}

	// --- supervisor campus scope -----------------------------------------
	r = integrationRouter(pool, supervisor)
	w = integrationRequest(t, r, http.MethodGet, "/housing/cleaning-tasks", "")
	if w.Code != http.StatusOK {
		t.Fatalf("supervisor list tasks: status = %d, want 200 (body: %s)", w.Code, w.Body.String())
	}
	if err := json.Unmarshal(w.Body.Bytes(), &tasks); err != nil {
		t.Fatalf("supervisor list tasks: decoding body: %v", err)
	}
	if len(tasks) != 3 {
		t.Fatalf("supervisor list tasks: got %d, want 3", len(tasks))
	}

	// --- assignHousekeeper ------------------------------------------------
	r = integrationRouter(pool, manager)
	w = integrationRequest(t, r, http.MethodPost, "/housing/housekeeper-assignments",
		fmt.Sprintf(`{"userId":2,"residenceId":%d}`, f.residenceID))
	if w.Code != http.StatusCreated {
		t.Fatalf("assign: status = %d, want 201 (body: %s)", w.Code, w.Body.String())
	}
	w = integrationRequest(t, r, http.MethodPost, "/housing/housekeeper-assignments",
		fmt.Sprintf(`{"userId":2,"residenceId":%d}`, f.residenceID))
	if w.Code != http.StatusConflict {
		t.Fatalf("assign duplicate: status = %d, want 409 (body: %s)", w.Code, w.Body.String())
	}
	// Use a different user so the unique(user_id) constraint does not mask
	// the unknown-residence FK violation.
	w = integrationRequest(t, r, http.MethodPost, "/housing/housekeeper-assignments",
		`{"userId":3,"residenceId":999999}`)
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("assign unknown residence: status = %d, want 422 (body: %s)", w.Code, w.Body.String())
	}

	// --- role checks ------------------------------------------------------
	r = integrationRouter(pool, student)
	w = integrationRequest(t, r, http.MethodGet, "/housing/cleaning-tasks", "")
	if w.Code != http.StatusForbidden {
		t.Fatalf("student list tasks: status = %d, want 403 (body: %s)", w.Code, w.Body.String())
	}
	r = integrationRouter(pool, operator)
	w = integrationRequest(t, r, http.MethodPost, "/housing/housekeeper-assignments",
		fmt.Sprintf(`{"userId":2,"residenceId":%d}`, f.residenceID))
	if w.Code != http.StatusForbidden {
		t.Fatalf("operator assign: status = %d, want 403 (body: %s)", w.Code, w.Body.String())
	}
}
