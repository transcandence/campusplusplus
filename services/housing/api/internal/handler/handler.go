// Package handler provides functionality for handler.
package handler

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/transcandence/campusplusplus/services/housing/api/internal/model"
)

type CleaningService interface {
	CreateCleaningRequest(
		ctx context.Context,
		studentID int64,
		scheduledDate *time.Time,
		slot model.CleaningSlot,
	) (*model.CleaningRequest, error)
	ListCleaningRequests(ctx context.Context, studentID int64) ([]model.CleaningRequest, error)
	ListCleaningRequestsForCampus(ctx context.Context, acct model.Account, filter model.CleaningRequestFilter) ([]model.CleaningRequest, error)
	ListShiftsForOperator(ctx context.Context, operatorID int64, date *time.Time) ([]model.CleaningShift, error)
	ListShiftsForCampus(ctx context.Context, acct model.Account, filter model.CleaningShiftFilter) ([]model.CleaningShift, error)
	AssignShiftOperator(ctx context.Context, acct model.Account, shiftID, operatorID int64) (*model.CleaningShift, error)
	UnassignShiftOperator(ctx context.Context, acct model.Account, shiftID int64) (*model.CleaningShift, error)
	ListTasksForOperator(ctx context.Context, operatorID int64, filter model.TaskFilter) ([]model.CleaningTask, error)
	ListTasksForSupervisor(ctx context.Context, acct model.Account, filter model.TaskFilter) ([]model.CleaningTask, error)
	StartTask(ctx context.Context, taskID, operatorID int64) (*model.CleaningTask, error)
	CompleteTask(ctx context.Context, taskID, operatorID int64) (*model.CleaningTask, error)
	SkipTask(ctx context.Context, taskID, operatorID int64) (*model.CleaningTask, error)
	AssignHousekeeper(ctx context.Context, acct model.Account, userID, residenceID int64) (*model.HousekeeperAssignment, error)
	ListHousekeeperAssignments(ctx context.Context, acct model.Account, residenceID *int64) ([]model.HousekeeperAssignment, error)
	DeleteHousekeeperAssignment(ctx context.Context, acct model.Account, assignmentID int64) error
}

type StayService interface {
	List(ctx context.Context, acct model.Account, f model.StayFilter) ([]model.Stay, error)
	Get(ctx context.Context, acct model.Account, id int64) (*model.Stay, error)
	GetMyStay(ctx context.Context, acct model.Account) (*model.Stay, error)
	Create(ctx context.Context, acct model.Account, in model.CreateStayParams) (*model.Stay, error)
	CheckIn(ctx context.Context, acct model.Account, id int64) (*model.Stay, error)
	CheckOut(ctx context.Context, acct model.Account, id int64) (*model.Stay, error)
	Cancel(ctx context.Context, acct model.Account, id int64, reason *string) (*model.Stay, error)
	LookupUserByEmail(ctx context.Context, acct model.Account, email string) (*model.DirectoryUserProfile, error)
}

type InventoryService interface {
	ListResidences(ctx context.Context, acct model.Account, campusID *int64) ([]model.Residence, error)
	ListDormUnits(ctx context.Context, acct model.Account, f model.DormUnitFilter) ([]model.DormUnit, error)
}

type HousingHandler struct {
	cleaning  CleaningService
	stays     StayService
	inventory InventoryService
}

func NewHousingHandler(cleaning CleaningService, stays StayService, inventory InventoryService) *HousingHandler {
	return &HousingHandler{
		cleaning:  cleaning,
		stays:     stays,
		inventory: inventory,
	}
}

var _ ServerInterface = (*HousingHandler)(nil)

func (h *HousingHandler) Healthz(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}
