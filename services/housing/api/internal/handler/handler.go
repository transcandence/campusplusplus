package handler

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/transcandence/campusplusplus/services/housing/api/internal/model"
)

// CleaningService is the handler's view of the cleaning use cases. Keeping it
// narrow lets the handler tests use a fake.
type CleaningService interface {
	CreateCleaningRequest(
		ctx context.Context,
		studentID int64,
		scheduledDate *time.Time,
		slot model.CleaningSlot,
	) (*model.CleaningRequest, error)
	ListCleaningRequests(ctx context.Context, studentID int64) ([]model.CleaningRequest, error)
	ListShiftsForOperator(ctx context.Context, operatorID int64, date *time.Time) ([]model.CleaningShift, error)
	ListTasksForOperator(ctx context.Context, operatorID int64, filter model.TaskFilter) ([]model.CleaningTask, error)
	ListTasksForSupervisor(ctx context.Context, campusID int64, filter model.TaskFilter) ([]model.CleaningTask, error)
	StartTask(ctx context.Context, taskID, operatorID int64) (*model.CleaningTask, error)
	CompleteTask(ctx context.Context, taskID, operatorID int64) (*model.CleaningTask, error)
	AssignHousekeeper(ctx context.Context, userID, residenceID int64) (*model.HousekeeperAssignment, error)
}

type StayService interface {
	List(ctx context.Context, acct model.Account, f model.StayFilter) ([]model.Stay, error)
	Get(ctx context.Context, acct model.Account, id int64) (*model.Stay, error)
	GetMyStay(ctx context.Context, acct model.Account) (*model.Stay, error)
	Create(ctx context.Context, acct model.Account, in model.CreateStayParams) (*model.Stay, error)
	CheckIn(ctx context.Context, acct model.Account, id int64) (*model.Stay, error)
	CheckOut(ctx context.Context, acct model.Account, id int64) (*model.Stay, error)
	Cancel(ctx context.Context, acct model.Account, id int64, reason *string) (*model.Stay, error)
}

type InventoryService interface {
	ListResidences(ctx context.Context, campusID *int64) ([]model.Residence, error)
	ListDormUnits(ctx context.Context, f model.DormUnitFilter) ([]model.DormUnit, error)
}

// HousingHandler is the single HTTP handler for the housing service. Cleaning
// methods live in cleaning.go; stays/inventory methods live in stay.go; both
// operate on the same type, so the generated ServerInterface is implemented
// once without stubs or a delegation layer.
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

// Compile-time check that every generated endpoint is implemented.
var _ ServerInterface = (*HousingHandler)(nil)

func (h *HousingHandler) Healthz(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}
