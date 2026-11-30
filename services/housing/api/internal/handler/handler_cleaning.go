package handler

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	openapi_types "github.com/oapi-codegen/runtime/types"
	"github.com/transcandence/campusplusplus/services/housing/api/internal/model"
)

// CreateCleaningRequest implements POST /housing/cleaning-requests.
//
// Authorization is checked before reading the body: only an authenticated
// student can book a cleaning for their own active stay.
func (h *HousingHandler) CreateCleaningRequest(c *gin.Context) {
	claims, ok := ClaimsFromContext(c)
	if !ok {
		c.Header("WWW-Authenticate", `Bearer realm="campus-api"`)
		RespondProblem(c, http.StatusUnauthorized, "unauthorized", "Authentication required")
		return
	}
	if claims.Role != "student" {
		RespondProblem(c, http.StatusForbidden, "forbidden", "Only students can create cleaning requests")
		return
	}

	var req CleaningRequestInput
	if err := c.ShouldBindJSON(&req); err != nil {
		RespondProblem(c, http.StatusBadRequest, "invalid_body", "Invalid request body")
		return
	}

	var scheduled *time.Time
	if req.ScheduledDate != nil {
		t := req.ScheduledDate.Time
		scheduled = &t
	}

	result, err := h.cleaning.CreateCleaningRequest(
		c.Request.Context(),
		claims.UserID,
		scheduled,
		model.CleaningSlot(req.Slot),
	)
	if err != nil {
		respondCreateCleaningError(c, err)
		return
	}

	c.JSON(http.StatusCreated, toCleaningRequestResponse(result))
}

func respondCreateCleaningError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, model.ErrInvalidSlot):
		RespondValidationProblem(c, http.StatusUnprocessableEntity, "validation_failed",
			"Invalid cleaning slot", []FieldError{{
				Field:   "slot",
				Code:    "invalid_slot",
				Message: "slot must be morning or afternoon",
			}})

	case errors.Is(err, model.ErrNotTomorrow):
		RespondValidationProblem(c, http.StatusUnprocessableEntity, "validation_failed",
			"Scheduled date must be tomorrow", []FieldError{{
				Field:   "scheduledDate",
				Code:    "not_tomorrow",
				Message: "scheduledDate must be exactly tomorrow",
			}})

	case errors.Is(err, model.ErrNoActiveStay):
		RespondValidationProblem(c, http.StatusUnprocessableEntity, "no_active_stay",
			"The caller has no active stay", []FieldError{{
				Field:   "stay",
				Code:    "no_active_stay",
				Message: "an active stay is required to book a cleaning",
			}})

	case errors.Is(err, model.ErrWeeklyQuotaExceeded):
		RespondProblem(c, http.StatusConflict, "weekly_quota_exceeded",
			"This unit already has a cleaning request for that ISO week")

	case errors.Is(err, model.ErrInvalidInput):
		RespondValidationProblem(c, http.StatusUnprocessableEntity, "validation_failed",
			"Invalid input", []FieldError{{
				Field: "_",
				Code:  "invalid_input",
			}})

	default:
		RespondProblem(c, http.StatusInternalServerError, "internal_error",
			"An unexpected error occurred")
	}
}

// ListMyCleaningRequests implements GET /housing/me/cleaning-requests.
func (h *HousingHandler) ListMyCleaningRequests(c *gin.Context) {
	claims, ok := ClaimsFromContext(c)
	if !ok {
		RespondProblem(c, http.StatusUnauthorized, "unauthorized", "Authentication required")
		return
	}
	if !claims.IsStudent() {
		RespondProblem(c, http.StatusForbidden, "forbidden", "Only students can list their cleaning requests")
		return
	}

	requests, err := h.cleaning.ListCleaningRequests(c.Request.Context(), claims.UserID)
	if err != nil {
		RespondProblem(c, http.StatusInternalServerError, "internal_error", "An unexpected error occurred")
		return
	}

	out := make([]CleaningRequest, 0, len(requests))
	for i := range requests {
		out = append(out, toCleaningRequestResponse(&requests[i]))
	}
	c.JSON(http.StatusOK, out)
}

// ListMyShifts implements GET /housing/me/shifts.
func (h *HousingHandler) ListMyShifts(c *gin.Context, params ListMyShiftsParams) {
	claims, ok := ClaimsFromContext(c)
	if !ok {
		RespondProblem(c, http.StatusUnauthorized, "unauthorized", "Authentication required")
		return
	}
	if !claims.IsOperator() {
		RespondProblem(c, http.StatusForbidden, "forbidden", "Only housekeeper operators can list their shifts")
		return
	}

	var date *time.Time
	if params.Date != nil {
		t := params.Date.Time
		date = &t
	}

	shifts, err := h.cleaning.ListShiftsForOperator(c.Request.Context(), claims.UserID, date)
	if err != nil {
		RespondProblem(c, http.StatusInternalServerError, "internal_error", "An unexpected error occurred")
		return
	}

	out := make([]CleaningShift, 0, len(shifts))
	for i := range shifts {
		out = append(out, toCleaningShiftResponse(&shifts[i]))
	}
	c.JSON(http.StatusOK, out)
}

// ListCleaningTasks implements GET /housing/cleaning-tasks. The scope is
// decided by the caller's worker_role: operators see their own shifts,
// supervisors see their campus.
func (h *HousingHandler) ListCleaningTasks(c *gin.Context, params ListCleaningTasksParams) {
	claims, ok := ClaimsFromContext(c)
	if !ok {
		RespondProblem(c, http.StatusUnauthorized, "unauthorized", "Authentication required")
		return
	}
	if !claims.IsOperator() && !claims.IsSupervisor() {
		RespondProblem(c, http.StatusForbidden, "forbidden", "Only operators and supervisors can list cleaning tasks")
		return
	}

	var status *string
	if params.Status != nil {
		switch *params.Status {
		case Pending, InProgress, Done, Skipped:
			s := string(*params.Status)
			status = &s
		default:
			RespondValidationProblem(c, http.StatusUnprocessableEntity, "validation_failed",
				"Invalid task status", []FieldError{{
					Field:   "status",
					Code:    "invalid_status",
					Message: "status must be pending, in_progress, done or skipped",
				}})
			return
		}
	}
	filter := model.TaskFilter{
		ShiftID:    params.ShiftId,
		Status:     status,
		DormUnitID: params.DormUnitId,
	}

	var (
		tasks []model.CleaningTask
		err   error
	)
	if claims.IsOperator() {
		tasks, err = h.cleaning.ListTasksForOperator(c.Request.Context(), claims.UserID, filter)
	} else {
		tasks, err = h.cleaning.ListTasksForSupervisor(c.Request.Context(), claims.CampusID, filter)
	}
	if err != nil {
		if errors.Is(err, model.ErrInvalidInput) {
			RespondValidationProblem(c, http.StatusUnprocessableEntity, "validation_failed",
				"Invalid task filter", []FieldError{{Field: "_", Code: "invalid_input"}})
			return
		}
		RespondProblem(c, http.StatusInternalServerError, "internal_error", "An unexpected error occurred")
		return
	}

	out := make([]CleaningTask, 0, len(tasks))
	for i := range tasks {
		out = append(out, toCleaningTaskResponse(&tasks[i]))
	}
	c.JSON(http.StatusOK, out)
}

// StartCleaningTask implements POST /housing/cleaning-tasks/{taskId}/start.
func (h *HousingHandler) StartCleaningTask(c *gin.Context, taskId int64) {
	claims, ok := ClaimsFromContext(c)
	if !ok {
		RespondProblem(c, http.StatusUnauthorized, "unauthorized", "Authentication required")
		return
	}
	if !claims.IsOperator() {
		RespondProblem(c, http.StatusForbidden, "forbidden", "Only housekeeper operators can start tasks")
		return
	}

	task, err := h.cleaning.StartTask(c.Request.Context(), taskId, claims.UserID)
	if err != nil {
		respondTaskTransitionError(c, err)
		return
	}
	c.JSON(http.StatusOK, toCleaningTaskResponse(task))
}

// CompleteCleaningTask implements POST /housing/cleaning-tasks/{taskId}/complete.
func (h *HousingHandler) CompleteCleaningTask(c *gin.Context, taskId int64) {
	claims, ok := ClaimsFromContext(c)
	if !ok {
		RespondProblem(c, http.StatusUnauthorized, "unauthorized", "Authentication required")
		return
	}
	if !claims.IsOperator() {
		RespondProblem(c, http.StatusForbidden, "forbidden", "Only housekeeper operators can complete tasks")
		return
	}

	task, err := h.cleaning.CompleteTask(c.Request.Context(), taskId, claims.UserID)
	if err != nil {
		respondTaskTransitionError(c, err)
		return
	}
	c.JSON(http.StatusOK, toCleaningTaskResponse(task))
}

// AssignHousekeeper implements POST /housing/housekeeper-assignments.
func (h *HousingHandler) AssignHousekeeper(c *gin.Context) {
	claims, ok := ClaimsFromContext(c)
	if !ok {
		RespondProblem(c, http.StatusUnauthorized, "unauthorized", "Authentication required")
		return
	}
	if !claims.IsHousingManager() {
		RespondProblem(c, http.StatusForbidden, "forbidden", "Only housing managers can assign operators")
		return
	}

	var req CreateHousekeeperAssignmentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		RespondProblem(c, http.StatusBadRequest, "invalid_body", "Invalid request body")
		return
	}
	if req.UserId <= 0 {
		RespondValidationProblem(c, http.StatusUnprocessableEntity, "validation_failed",
			"Invalid userId", []FieldError{{
				Field:   "userId",
				Code:    "invalid_user_id",
				Message: "userId must be positive",
			}})
		return
	}
	if req.ResidenceId <= 0 {
		RespondValidationProblem(c, http.StatusUnprocessableEntity, "validation_failed",
			"Invalid residenceId", []FieldError{{
				Field:   "residenceId",
				Code:    "invalid_residence_id",
				Message: "residenceId must be positive",
			}})
		return
	}

	assignment, err := h.cleaning.AssignHousekeeper(c.Request.Context(), req.UserId, req.ResidenceId)
	if err != nil {
		respondAssignmentError(c, err)
		return
	}
	c.JSON(http.StatusCreated, toHousekeeperAssignmentResponse(assignment))
}

func respondTaskTransitionError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, model.ErrTaskNotFound):
		RespondProblem(c, http.StatusNotFound, "task_not_found", "Cleaning task not found")
	case errors.Is(err, model.ErrInvalidTaskTransition):
		RespondProblem(c, http.StatusConflict, "invalid_task_transition", "Invalid task state transition")
	default:
		RespondProblem(c, http.StatusInternalServerError, "internal_error", "An unexpected error occurred")
	}
}

func respondAssignmentError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, model.ErrAssignmentExists):
		RespondProblem(c, http.StatusConflict, "assignment_exists", "This operator is already assigned to a residence")
	case errors.Is(err, model.ErrResidenceNotFound):
		RespondValidationProblem(c, http.StatusUnprocessableEntity, "unknown_residence",
			"Unknown residence", []FieldError{{
				Field:   "residenceId",
				Code:    "unknown_residence",
				Message: "residence does not exist",
			}})
	case errors.Is(err, model.ErrInvalidInput):
		RespondValidationProblem(c, http.StatusUnprocessableEntity, "validation_failed",
			"Invalid input", []FieldError{{Field: "_", Code: "invalid_input"}})
	default:
		RespondProblem(c, http.StatusInternalServerError, "internal_error", "An unexpected error occurred")
	}
}

func toCleaningRequestResponse(r *model.CleaningRequest) CleaningRequest {
	return CleaningRequest{
		Id:            r.ID,
		DormUnitId:    r.DormUnitID,
		StudentId:     r.StudentID,
		StayId:        r.StayID,
		ScheduledDate: openapi_types.Date{Time: r.ScheduledDate},
		Slot:          CleaningSlot(r.Slot),
		Status:        CleaningRequestStatus(r.Status),
		Year:          r.Year,
		IsoWeek:       r.ISOWeek,
		CreatedAt:     r.CreatedAt,
		UpdatedAt:     r.UpdatedAt,
	}
}

func toCleaningShiftResponse(s *model.CleaningShift) CleaningShift {
	return CleaningShift{
		Id:           s.ID,
		OperatorId:   s.OperatorID,
		SupervisorId: s.SupervisorID,
		CampusId:     s.CampusID,
		ShiftDate:    openapi_types.Date{Time: s.ShiftDate},
		StartTime:    s.StartTime,
		EndTime:      s.EndTime,
		Status:       CleaningShiftStatus(s.Status),
		CreatedAt:    s.CreatedAt,
		UpdatedAt:    s.UpdatedAt,
	}
}

func toCleaningTaskResponse(t *model.CleaningTask) CleaningTask {
	return CleaningTask{
		Id:                t.ID,
		ShiftId:           t.ShiftID,
		DormUnitId:        t.DormUnitID,
		CleaningRequestId: t.CleaningRequestID,
		TaskOrder:         t.TaskOrder,
		Status:            CleaningTaskStatus(t.Status),
		CompletedAt:       t.CompletedAt,
		Notes:             t.Notes,
		CreatedAt:         t.CreatedAt,
		UpdatedAt:         t.UpdatedAt,
	}
}

func toHousekeeperAssignmentResponse(a *model.HousekeeperAssignment) HousekeeperAssignment {
	return HousekeeperAssignment{
		Id:          a.ID,
		UserId:      a.UserID,
		ResidenceId: a.ResidenceID,
		CreatedAt:   a.CreatedAt,
	}
}
