package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/transcandence/campusplusplus/services/housing/api/internal/model"
)

// housingRouter registers the full generated ServerInterface, so path/query
// parameter binding is exercised like in production. A fake middleware injects
// the claims; the real Bearer middleware is the teammate's responsibility.
func housingRouter(svc CleaningService, claims *Claims) *gin.Engine {
	gin.SetMode(gin.TestMode)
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
	RegisterHandlers(r, NewHousingHandler(svc, nil, nil))
	return r
}

func doGet(t *testing.T, r http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func doPost(t *testing.T, r http.Handler, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func sampleShift() model.CleaningShift {
	return model.CleaningShift{
		ID:           1,
		OperatorID:   42,
		SupervisorID: 3,
		CampusID:     7,
		ShiftDate:    time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC),
		StartTime:    "08:00:00",
		EndTime:      "17:00:00",
		Status:       "planned",
	}
}

func sampleTask() model.CleaningTask {
	return model.CleaningTask{
		ID:         1,
		ShiftID:    5,
		DormUnitID: 7,
		TaskOrder:  1,
		Status:     model.CleaningTaskStatusInProgress,
	}
}

func TestListMyCleaningRequests(t *testing.T) {
	svc := &fakeCleaningService{requests: []model.CleaningRequest{*sampleRequest()}}
	r := housingRouter(svc, &Claims{UserID: 42, Role: "student"})

	w := doGet(t, r, "/housing/me/cleaning-requests")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body: %s)", w.Code, w.Body.String())
	}
	if svc.gotStudentID != 42 {
		t.Errorf("student id = %d, want 42", svc.gotStudentID)
	}

	var body []struct {
		Slot   string `json:"slot"`
		Status string `json:"status"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("decoding body: %v", err)
	}
	if len(body) != 1 || body[0].Slot != "morning" || body[0].Status != "pending" {
		t.Errorf("unexpected body: %+v", body)
	}
}

func TestListMyCleaningRequestsForbidden(t *testing.T) {
	svc := &fakeCleaningService{}
	r := housingRouter(svc, &Claims{UserID: 2, Role: "worker", WorkerRole: "housekeeper_operator"})

	w := doGet(t, r, "/housing/me/cleaning-requests")
	assertProblem(t, w, http.StatusForbidden, "forbidden")
}

func TestListMyShifts(t *testing.T) {
	svc := &fakeCleaningService{shifts: []model.CleaningShift{sampleShift()}}
	r := housingRouter(svc, &Claims{UserID: 42, Role: "worker", WorkerRole: "housekeeper_operator"})

	w := doGet(t, r, "/housing/me/shifts")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body: %s)", w.Code, w.Body.String())
	}
	if svc.gotOperatorID != 42 {
		t.Errorf("operator id = %d, want 42", svc.gotOperatorID)
	}
	if svc.gotDate != nil {
		t.Errorf("date = %v, want nil (service defaults to today)", svc.gotDate)
	}

	var body []struct {
		ShiftDate string `json:"shiftDate"`
		StartTime string `json:"startTime"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("decoding body: %v", err)
	}
	if len(body) != 1 || body[0].ShiftDate != "2027-01-01" || body[0].StartTime != "08:00:00" {
		t.Errorf("unexpected body: %+v", body)
	}
}

func TestListMyShiftsWithDate(t *testing.T) {
	svc := &fakeCleaningService{shifts: []model.CleaningShift{sampleShift()}}
	r := housingRouter(svc, &Claims{UserID: 42, Role: "worker", WorkerRole: "housekeeper_operator"})

	w := doGet(t, r, "/housing/me/shifts?date=2027-01-10")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body: %s)", w.Code, w.Body.String())
	}
	if svc.gotDate == nil || !svc.gotDate.Equal(time.Date(2027, time.January, 10, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("date = %v, want 2027-01-10", svc.gotDate)
	}
}

func TestListMyShiftsForbidden(t *testing.T) {
	svc := &fakeCleaningService{}
	r := housingRouter(svc, &Claims{UserID: 42, Role: "student"})

	w := doGet(t, r, "/housing/me/shifts")
	assertProblem(t, w, http.StatusForbidden, "forbidden")
}

func TestListCleaningTasksOperatorScope(t *testing.T) {
	svc := &fakeCleaningService{tasks: []model.CleaningTask{sampleTask()}}
	r := housingRouter(svc, &Claims{UserID: 42, Role: "worker", WorkerRole: "housekeeper_operator"})

	w := doGet(t, r, "/housing/cleaning-tasks?shiftId=5&status=pending&dormUnitId=9")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body: %s)", w.Code, w.Body.String())
	}
	if svc.gotOperatorID != 42 {
		t.Errorf("operator id = %d, want 42", svc.gotOperatorID)
	}
	if svc.gotFilter.ShiftID == nil || *svc.gotFilter.ShiftID != 5 {
		t.Errorf("shiftId filter = %v, want 5", svc.gotFilter.ShiftID)
	}
	if svc.gotFilter.Status == nil || *svc.gotFilter.Status != "pending" {
		t.Errorf("status filter = %v, want pending", svc.gotFilter.Status)
	}
	if svc.gotFilter.DormUnitID == nil || *svc.gotFilter.DormUnitID != 9 {
		t.Errorf("dormUnitId filter = %v, want 9", svc.gotFilter.DormUnitID)
	}
}

func TestListCleaningTasksSupervisorScope(t *testing.T) {
	svc := &fakeCleaningService{tasks: []model.CleaningTask{sampleTask()}}
	r := housingRouter(svc, &Claims{UserID: 3, Role: "worker", WorkerRole: "housekeeper_supervisor", CampusID: 7})

	w := doGet(t, r, "/housing/cleaning-tasks")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body: %s)", w.Code, w.Body.String())
	}
	if svc.gotCampusID != 7 {
		t.Errorf("campus id = %d, want 7", svc.gotCampusID)
	}
}

func TestListCleaningTasksInvalidStatus(t *testing.T) {
	svc := &fakeCleaningService{}
	r := housingRouter(svc, &Claims{UserID: 42, Role: "worker", WorkerRole: "housekeeper_operator"})

	w := doGet(t, r, "/housing/cleaning-tasks?status=evening")
	body := assertProblem(t, w, http.StatusUnprocessableEntity, "validation_failed")
	field, code := firstFieldError(t, body)
	if field != "status" || code != "invalid_status" {
		t.Errorf("first field error = %q/%q, want status/invalid_status", field, code)
	}
	if svc.gotOperatorID != 0 {
		t.Error("service must not be called for an invalid status filter")
	}
}

func TestListCleaningTasksForbidden(t *testing.T) {
	svc := &fakeCleaningService{}
	r := housingRouter(svc, &Claims{UserID: 42, Role: "student"})

	w := doGet(t, r, "/housing/cleaning-tasks")
	assertProblem(t, w, http.StatusForbidden, "forbidden")
}

func TestStartCleaningTask(t *testing.T) {
	svc := &fakeCleaningService{task: &model.CleaningTask{ID: 123, ShiftID: 5, Status: model.CleaningTaskStatusInProgress}}
	r := housingRouter(svc, &Claims{UserID: 42, Role: "worker", WorkerRole: "housekeeper_operator"})

	w := doPost(t, r, "/housing/cleaning-tasks/123/start", "")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body: %s)", w.Code, w.Body.String())
	}
	if svc.gotTaskID != 123 || svc.gotOperatorID != 42 {
		t.Errorf("task/operator = %d/%d, want 123/42", svc.gotTaskID, svc.gotOperatorID)
	}
}

func TestStartCleaningTaskNotFound(t *testing.T) {
	svc := &fakeCleaningService{taskErr: model.ErrTaskNotFound}
	r := housingRouter(svc, &Claims{UserID: 42, Role: "worker", WorkerRole: "housekeeper_operator"})

	w := doPost(t, r, "/housing/cleaning-tasks/999/start", "")
	assertProblem(t, w, http.StatusNotFound, "task_not_found")
}

func TestStartCleaningTaskInvalidTransition(t *testing.T) {
	svc := &fakeCleaningService{taskErr: model.ErrInvalidTaskTransition}
	r := housingRouter(svc, &Claims{UserID: 42, Role: "worker", WorkerRole: "housekeeper_operator"})

	w := doPost(t, r, "/housing/cleaning-tasks/123/start", "")
	assertProblem(t, w, http.StatusConflict, "invalid_task_transition")
}

func TestStartCleaningTaskForbidden(t *testing.T) {
	svc := &fakeCleaningService{}
	r := housingRouter(svc, &Claims{UserID: 42, Role: "student"})

	w := doPost(t, r, "/housing/cleaning-tasks/123/start", "")
	assertProblem(t, w, http.StatusForbidden, "forbidden")
}

func TestCompleteCleaningTask(t *testing.T) {
	done := time.Date(2027, time.January, 1, 12, 0, 0, 0, time.UTC)
	svc := &fakeCleaningService{task: &model.CleaningTask{
		ID: 123, ShiftID: 5, Status: model.CleaningTaskStatusDone, CompletedAt: &done,
	}}
	r := housingRouter(svc, &Claims{UserID: 42, Role: "worker", WorkerRole: "housekeeper_operator"})

	w := doPost(t, r, "/housing/cleaning-tasks/123/complete", "")
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body: %s)", w.Code, w.Body.String())
	}

	var body struct {
		Status      string `json:"status"`
		CompletedAt string `json:"completedAt"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("decoding body: %v", err)
	}
	if body.Status != "done" || body.CompletedAt == "" {
		t.Errorf("unexpected body: %+v", body)
	}
}

func TestCompleteCleaningTaskInvalidTransition(t *testing.T) {
	svc := &fakeCleaningService{taskErr: model.ErrInvalidTaskTransition}
	r := housingRouter(svc, &Claims{UserID: 42, Role: "worker", WorkerRole: "housekeeper_operator"})

	w := doPost(t, r, "/housing/cleaning-tasks/123/complete", "")
	assertProblem(t, w, http.StatusConflict, "invalid_task_transition")
}

func TestAssignHousekeeper(t *testing.T) {
	svc := &fakeCleaningService{assignment: &model.HousekeeperAssignment{ID: 1, UserID: 2, ResidenceID: 12}}
	r := housingRouter(svc, &Claims{UserID: 3, Role: "worker", WorkerRole: "housing_manager"})

	w := doPost(t, r, "/housing/housekeeper-assignments", `{"userId":2,"residenceId":12}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (body: %s)", w.Code, w.Body.String())
	}
	if svc.gotUserID != 2 || svc.gotResidence != 12 {
		t.Errorf("user/residence = %d/%d, want 2/12", svc.gotUserID, svc.gotResidence)
	}
}

func TestAssignHousekeeperDuplicate(t *testing.T) {
	svc := &fakeCleaningService{assignmentErr: model.ErrAssignmentExists}
	r := housingRouter(svc, &Claims{UserID: 3, Role: "worker", WorkerRole: "housing_manager"})

	w := doPost(t, r, "/housing/housekeeper-assignments", `{"userId":2,"residenceId":12}`)
	assertProblem(t, w, http.StatusConflict, "assignment_exists")
}

func TestAssignHousekeeperUnknownResidence(t *testing.T) {
	svc := &fakeCleaningService{assignmentErr: model.ErrResidenceNotFound}
	r := housingRouter(svc, &Claims{UserID: 3, Role: "worker", WorkerRole: "housing_manager"})

	w := doPost(t, r, "/housing/housekeeper-assignments", `{"userId":2,"residenceId":999}`)
	body := assertProblem(t, w, http.StatusUnprocessableEntity, "unknown_residence")
	field, code := firstFieldError(t, body)
	if field != "residenceId" || code != "unknown_residence" {
		t.Errorf("first field error = %q/%q, want residenceId/unknown_residence", field, code)
	}
}

func TestAssignHousekeeperInvalidUserID(t *testing.T) {
	svc := &fakeCleaningService{}
	r := housingRouter(svc, &Claims{UserID: 3, Role: "worker", WorkerRole: "housing_manager"})

	w := doPost(t, r, "/housing/housekeeper-assignments", `{"userId":0,"residenceId":12}`)
	body := assertProblem(t, w, http.StatusUnprocessableEntity, "validation_failed")
	field, code := firstFieldError(t, body)
	if field != "userId" || code != "invalid_user_id" {
		t.Errorf("first field error = %q/%q, want userId/invalid_user_id", field, code)
	}
	if svc.gotUserID != 0 {
		t.Error("service must not be called for an invalid userId")
	}
}

func TestAssignHousekeeperInvalidResidenceID(t *testing.T) {
	svc := &fakeCleaningService{}
	r := housingRouter(svc, &Claims{UserID: 3, Role: "worker", WorkerRole: "housing_manager"})

	w := doPost(t, r, "/housing/housekeeper-assignments", `{"userId":2,"residenceId":0}`)
	body := assertProblem(t, w, http.StatusUnprocessableEntity, "validation_failed")
	field, code := firstFieldError(t, body)
	if field != "residenceId" || code != "invalid_residence_id" {
		t.Errorf("first field error = %q/%q, want residenceId/invalid_residence_id", field, code)
	}
}

func TestAssignHousekeeperForbidden(t *testing.T) {
	svc := &fakeCleaningService{}
	r := housingRouter(svc, &Claims{UserID: 42, Role: "student"})

	w := doPost(t, r, "/housing/housekeeper-assignments", `{"userId":2,"residenceId":12}`)
	assertProblem(t, w, http.StatusForbidden, "forbidden")
}
