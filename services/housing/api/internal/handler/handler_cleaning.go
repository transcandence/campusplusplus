// Package handler provides functionality for handler.
package handler

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	openapi_types "github.com/oapi-codegen/runtime/types"
	"github.com/transcandence/campusplusplus/services/housing/api/internal/model"
)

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

func (h *HousingHandler) ListCleaningRequests(c *gin.Context, params ListCleaningRequestsParams) {
	claims, ok := ClaimsFromContext(c)
	if !ok {
		RespondProblem(c, http.StatusUnauthorized, "unauthorized", "Authentication required")
		return
	}
	if !claims.IsSupervisor() && !claims.IsHousingManager() {
		RespondProblem(c, http.StatusForbidden, "forbidden", "Supervisor or housing manager only")
		return
	}

	filter := model.CleaningRequestFilter{ResidenceID: params.ResidenceId}
	if params.Date != nil {
		t := params.Date.Time
		filter.Date = &t
	}
	if params.Status != nil {
		switch *params.Status {
		case CleaningRequestStatusPending, CleaningRequestStatusScheduled,
			CleaningRequestStatusCompleted, CleaningRequestStatusCancelled,
			CleaningRequestStatusRejected:
			status := string(*params.Status)
			filter.Status = &status
		default:
			RespondValidationProblem(c, http.StatusUnprocessableEntity, "validation_failed",
				"Invalid request status", []FieldError{{
					Field: "status", Code: "invalid_status",
					Message: "status must be pending, scheduled, completed, cancelled or rejected",
				}})
			return
		}
	}

	requests, err := h.cleaning.ListCleaningRequestsForCampus(c.Request.Context(), accountFrom(c), filter)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	out := make([]CleaningRequest, 0, len(requests))
	for i := range requests {
		out = append(out, toCleaningRequestResponse(&requests[i]))
	}
	c.JSON(http.StatusOK, out)
}

func (h *HousingHandler) ListShifts(c *gin.Context, params ListShiftsParams) {
	claims, ok := ClaimsFromContext(c)
	if !ok {
		RespondProblem(c, http.StatusUnauthorized, "unauthorized", "Authentication required")
		return
	}
	if !claims.IsSupervisor() && !claims.IsHousingManager() {
		RespondProblem(c, http.StatusForbidden, "forbidden", "Supervisor or housing manager only")
		return
	}

	filter := model.CleaningShiftFilter{ResidenceID: params.ResidenceId}
	if params.Date != nil {
		t := params.Date.Time
		filter.Date = &t
	}
	shifts, err := h.cleaning.ListShiftsForCampus(c.Request.Context(), accountFrom(c), filter)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	out := make([]CleaningShift, 0, len(shifts))
	for i := range shifts {
		out = append(out, toCleaningShiftResponse(&shifts[i]))
	}
	c.JSON(http.StatusOK, out)
}

func (h *HousingHandler) AssignShiftOperator(c *gin.Context, shiftId int64) {
	claims, ok := ClaimsFromContext(c)
	if !ok {
		RespondProblem(c, http.StatusUnauthorized, "unauthorized", "Authentication required")
		return
	}
	if !claims.IsSupervisor() {
		RespondProblem(c, http.StatusForbidden, "forbidden", "Only housekeeper supervisors can assign operators")
		return
	}

	var req AssignShiftOperatorRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		RespondProblem(c, http.StatusBadRequest, "invalid_body", "Invalid request body")
		return
	}
	if req.OperatorId <= 0 {
		RespondValidationProblem(c, http.StatusUnprocessableEntity, "validation_failed",
			"Invalid operatorId", []FieldError{{
				Field:   "operatorId",
				Code:    "invalid_operator_id",
				Message: "operatorId must be positive",
			}})
		return
	}

	shift, err := h.cleaning.AssignShiftOperator(
		c.Request.Context(), accountFrom(c), shiftId, req.OperatorId,
	)
	if err != nil {
		respondShiftOperatorError(c, err)
		return
	}
	c.JSON(http.StatusOK, toCleaningShiftResponse(shift))
}

func (h *HousingHandler) UnassignShiftOperator(c *gin.Context, shiftId int64) {
	claims, ok := ClaimsFromContext(c)
	if !ok {
		RespondProblem(c, http.StatusUnauthorized, "unauthorized", "Authentication required")
		return
	}
	if !claims.IsSupervisor() {
		RespondProblem(c, http.StatusForbidden, "forbidden", "Only housekeeper supervisors can unassign operators")
		return
	}

	shift, err := h.cleaning.UnassignShiftOperator(c.Request.Context(), accountFrom(c), shiftId)
	if err != nil {
		respondShiftOperatorError(c, err)
		return
	}
	c.JSON(http.StatusOK, toCleaningShiftResponse(shift))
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

	case errors.Is(err, model.ErrOutsideBookingWindow):
		RespondValidationProblem(c, http.StatusUnprocessableEntity, "validation_failed",
			"Cleaning requests are only accepted between 20:00 and 23:59", []FieldError{{
				Field:   "scheduledDate",
				Code:    "outside_booking_window",
				Message: "requests can only be created between 20:00 and 23:59 local time",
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

	case errors.Is(err, model.ErrUnitCleanedRecently):
		RespondProblem(c, http.StatusConflict, "cleaning_too_soon",
			"This unit was cleaned less than 7 days ago")

	case errors.Is(err, model.ErrSundayNoLiving):
		RespondValidationProblem(c, http.StatusUnprocessableEntity, "validation_failed",
			"Living units are not cleaned on Sunday", []FieldError{{
				Field:   "scheduledDate",
				Code:    "sunday_no_living",
				Message: "living-unit cleaning is not scheduled on Sunday",
			}})

	case errors.Is(err, model.ErrWeeklyQuotaExceeded):
		RespondProblem(c, http.StatusConflict, "cleaning_already_requested",
			"This unit already has a live cleaning request")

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

func (h *HousingHandler) ListCleaningTasks(c *gin.Context, params ListCleaningTasksParams) {
	claims, ok := ClaimsFromContext(c)
	if !ok {
		RespondProblem(c, http.StatusUnauthorized, "unauthorized", "Authentication required")
		return
	}
	if !claims.IsOperator() && !claims.IsSupervisor() && !claims.IsHousingManager() {
		RespondProblem(c, http.StatusForbidden, "forbidden", "Only operators, supervisors and housing managers can list cleaning tasks")
		return
	}

	var status *string
	if params.Status != nil {
		switch *params.Status {
		case CleaningTaskStatusPending, CleaningTaskStatusInProgress, CleaningTaskStatusDone, CleaningTaskStatusSkipped:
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
		tasks, err = h.cleaning.ListTasksForSupervisor(c.Request.Context(), accountFrom(c), filter)
	}
	if err != nil {
		if errors.Is(err, model.ErrInvalidInput) {
			RespondValidationProblem(c, http.StatusUnprocessableEntity, "validation_failed",
				"Invalid task filter", []FieldError{{Field: "_", Code: "invalid_input"}})
			return
		}
		writeServiceError(c, err)
		return
	}

	out := make([]CleaningTask, 0, len(tasks))
	for i := range tasks {
		out = append(out, toCleaningTaskResponse(&tasks[i]))
	}
	c.JSON(http.StatusOK, out)
}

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

func (h *HousingHandler) SkipCleaningTask(c *gin.Context, taskId int64) {
	claims, ok := ClaimsFromContext(c)
	if !ok {
		RespondProblem(c, http.StatusUnauthorized, "unauthorized", "Authentication required")
		return
	}
	if !claims.IsOperator() {
		RespondProblem(c, http.StatusForbidden, "forbidden", "Only housekeeper operators can skip tasks")
		return
	}

	task, err := h.cleaning.SkipTask(c.Request.Context(), taskId, claims.UserID)
	if err != nil {
		respondTaskTransitionError(c, err)
		return
	}
	c.JSON(http.StatusOK, toCleaningTaskResponse(task))
}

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

	assignment, err := h.cleaning.AssignHousekeeper(c.Request.Context(), accountFrom(c), req.UserId, req.ResidenceId)
	if err != nil {
		respondAssignmentError(c, err)
		return
	}
	c.JSON(http.StatusCreated, toHousekeeperAssignmentResponse(assignment))
}

func (h *HousingHandler) ListHousekeeperAssignments(c *gin.Context, params ListHousekeeperAssignmentsParams) {
	claims, ok := ClaimsFromContext(c)
	if !ok {
		RespondProblem(c, http.StatusUnauthorized, "unauthorized", "Authentication required")
		return
	}
	if !claims.IsSupervisor() && !claims.IsHousingManager() {
		RespondProblem(c, http.StatusForbidden, "forbidden", "Supervisor or housing manager only")
		return
	}

	assignments, err := h.cleaning.ListHousekeeperAssignments(c.Request.Context(), accountFrom(c), params.ResidenceId)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	out := make([]HousekeeperAssignment, 0, len(assignments))
	for i := range assignments {
		out = append(out, toHousekeeperAssignmentResponse(&assignments[i]))
	}
	c.JSON(http.StatusOK, out)
}

func (h *HousingHandler) DeleteHousekeeperAssignment(c *gin.Context, assignmentId int64) {
	claims, ok := ClaimsFromContext(c)
	if !ok {
		RespondProblem(c, http.StatusUnauthorized, "unauthorized", "Authentication required")
		return
	}
	if !claims.IsHousingManager() {
		RespondProblem(c, http.StatusForbidden, "forbidden", "Only housing managers can remove assignments")
		return
	}

	if err := h.cleaning.DeleteHousekeeperAssignment(c.Request.Context(), accountFrom(c), assignmentId); err != nil {
		switch {
		case errors.Is(err, model.ErrAssignmentNotFound):
			RespondProblem(c, http.StatusNotFound, "assignment_not_found", "Housekeeper assignment not found")
		default:
			writeServiceError(c, err)
		}
		return
	}
	c.Status(http.StatusNoContent)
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

func respondShiftOperatorError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, model.ErrShiftNotFound):
		RespondProblem(c, http.StatusNotFound, "shift_not_found", "Cleaning shift not found")
	case errors.Is(err, model.ErrInvalidShiftTransition):
		RespondProblem(c, http.StatusConflict, "invalid_shift_transition",
			"Only planned shifts can be modified")
	case errors.Is(err, model.ErrShiftOperatorAlreadyAssigned):
		RespondProblem(c, http.StatusConflict, "operator_already_assigned",
			"This operator already has a shift for this date and block")
	case errors.Is(err, model.ErrShiftOperatorNotFound):
		RespondValidationProblem(c, http.StatusUnprocessableEntity, "validation_failed",
			"Unknown operator", []FieldError{{
				Field:   "operatorId",
				Code:    "unknown_operator",
				Message: "no identity user with this id",
			}})
	case errors.Is(err, model.ErrShiftOperatorNotOperator):
		RespondValidationProblem(c, http.StatusUnprocessableEntity, "validation_failed",
			"Target is not a housekeeper operator", []FieldError{{
				Field:   "operatorId",
				Code:    "invalid_operator",
				Message: "user must have role=worker and worker_role=housekeeper_operator",
			}})
	case errors.Is(err, model.ErrShiftOperatorInactive):
		RespondValidationProblem(c, http.StatusUnprocessableEntity, "validation_failed",
			"Target is not active", []FieldError{{
				Field:   "operatorId",
				Code:    "inactive_user",
				Message: "user must be active",
			}})
	case errors.Is(err, model.ErrShiftOperatorCampusMismatch):
		RespondValidationProblem(c, http.StatusUnprocessableEntity, "validation_failed",
			"Target and shift are on different campuses", []FieldError{{
				Field:   "operatorId",
				Code:    "campus_mismatch",
				Message: "operator and shift must belong to the same campus",
			}})
	case errors.Is(err, model.ErrDirectoryUnavailable), errors.Is(err, model.ErrDirectoryMisconfigured):
		RespondProblem(c, http.StatusServiceUnavailable, "identity_unavailable",
			"Cannot validate the operator against Identity right now")
	case errors.Is(err, model.ErrInvalidInput):
		RespondValidationProblem(c, http.StatusUnprocessableEntity, "validation_failed",
			"Invalid input", []FieldError{{Field: "_", Code: "invalid_input"}})
	default:
		writeServiceError(c, err)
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
	case errors.Is(err, model.ErrAssignmentUserNotFound):
		RespondValidationProblem(c, http.StatusUnprocessableEntity, "validation_failed",
			"Unknown user", []FieldError{{
				Field:   "userId",
				Code:    "unknown_user",
				Message: "no identity user with this id",
			}})
	case errors.Is(err, model.ErrAssignmentUserNotOperator):
		RespondValidationProblem(c, http.StatusUnprocessableEntity, "validation_failed",
			"Target is not a housekeeper operator", []FieldError{{
				Field:   "userId",
				Code:    "invalid_operator",
				Message: "user must have role=worker and worker_role=housekeeper_operator",
			}})
	case errors.Is(err, model.ErrAssignmentUserInactive):
		RespondValidationProblem(c, http.StatusUnprocessableEntity, "validation_failed",
			"Target is not active", []FieldError{{
				Field:   "userId",
				Code:    "inactive_user",
				Message: "user must be active",
			}})
	case errors.Is(err, model.ErrAssignmentCampusMismatch):
		RespondValidationProblem(c, http.StatusUnprocessableEntity, "validation_failed",
			"Target and residence are on different campuses", []FieldError{{
				Field:   "userId",
				Code:    "campus_mismatch",
				Message: "operator and residence must belong to the same campus",
			}})
	case errors.Is(err, model.ErrAssignmentResidenceForbidden):
		RespondProblem(c, http.StatusForbidden, "forbidden", "Residence belongs to another campus")
	case errors.Is(err, model.ErrDirectoryUnavailable), errors.Is(err, model.ErrDirectoryMisconfigured):
		RespondProblem(c, http.StatusServiceUnavailable, "identity_unavailable",
			"Cannot validate the operator against Identity right now")
	case errors.Is(err, model.ErrInvalidInput):
		RespondValidationProblem(c, http.StatusUnprocessableEntity, "validation_failed",
			"Invalid input", []FieldError{{Field: "_", Code: "invalid_input"}})
	default:
		RespondProblem(c, http.StatusInternalServerError, "internal_error", "An unexpected error occurred")
	}
}

func toCleaningRequestResponse(r *model.CleaningRequest) CleaningRequest {
	return CleaningRequest{
		Id:              r.ID,
		DormUnitId:      r.DormUnitID,
		StudentId:       r.StudentID,
		StayId:          r.StayID,
		ScheduledDate:   openapi_types.Date{Time: r.ScheduledDate},
		Slot:            CleaningSlot(r.Slot),
		Status:          CleaningRequestStatus(r.Status),
		RejectionReason: r.RejectionReason,
		RejectedAt:      r.RejectedAt,
		RejectedBy:      r.RejectedBy,
		Year:            r.Year,
		IsoWeek:         r.ISOWeek,
		CreatedAt:       r.CreatedAt,
		UpdatedAt:       r.UpdatedAt,
	}
}

func toCleaningShiftResponse(s *model.CleaningShift) CleaningShift {
	return CleaningShift{
		Id:           s.ID,
		OperatorId:   s.OperatorID,
		SupervisorId: s.SupervisorID,
		CampusId:     s.CampusID,
		ResidenceId:  s.ResidenceID,
		ShiftDate:    openapi_types.Date{Time: s.ShiftDate},
		Block:        CleaningSlot(s.Block),
		StartTime:    s.StartTime,
		EndTime:      s.EndTime,
		Status:       CleaningShiftStatus(s.Status),
		CreatedAt:    s.CreatedAt,
		UpdatedAt:    s.UpdatedAt,
	}
}

func toCleaningTaskResponse(t *model.CleaningTask) CleaningTask {
	return CleaningTask{
		Id:                    t.ID,
		ShiftId:               t.ShiftID,
		DormUnitId:            t.DormUnitID,
		DormUnitCode:          t.DormUnitCode,
		DormUnitType:          DormUnitType(t.DormUnitType),
		ResidenceName:         t.ResidenceName,
		BuildingCode:          t.BuildingCode,
		FloorNumber:           t.FloorNumber,
		CleaningRequestId:     t.CleaningRequestID,
		Block:                 CleaningSlot(t.Block),
		TaskOrder:             t.TaskOrder,
		Status:                CleaningTaskStatus(t.Status),
		PlannedStartTime:      t.PlannedStartTime,
		PlannedEndTime:        t.PlannedEndTime,
		TravelSeconds:         t.TravelSeconds,
		StartedAt:             t.StartedAt,
		CompletedAt:           t.CompletedAt,
		ActualDurationSeconds: t.ActualDurationSeconds,
		Notes:                 t.Notes,
		CreatedAt:             t.CreatedAt,
		UpdatedAt:             t.UpdatedAt,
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
