package handler

import "github.com/gin-gonic/gin"

// APIHandler combines the cleaning handlers and the stay/inventory handlers
// into the single ServerInterface used by cmd/server. Each method is an
// explicit delegation: embedding both handlers would make the cleaning and
// healthz methods ambiguous.
type APIHandler struct {
	cleaning *Handler
	stays    *StaysHandler
}

func NewAPIHandler(cleaning *Handler, stays *StaysHandler) *APIHandler {
	return &APIHandler{cleaning: cleaning, stays: stays}
}

var _ ServerInterface = (*APIHandler)(nil)

// --- Cleaning ----------------------------------------------------------

func (h *APIHandler) CreateCleaningRequest(c *gin.Context) {
	h.cleaning.CreateCleaningRequest(c)
}

func (h *APIHandler) ListCleaningTasks(c *gin.Context, params ListCleaningTasksParams) {
	h.cleaning.ListCleaningTasks(c, params)
}

func (h *APIHandler) StartCleaningTask(c *gin.Context, taskId int64) {
	h.cleaning.StartCleaningTask(c, taskId)
}

func (h *APIHandler) CompleteCleaningTask(c *gin.Context, taskId int64) {
	h.cleaning.CompleteCleaningTask(c, taskId)
}

func (h *APIHandler) AssignHousekeeper(c *gin.Context) {
	h.cleaning.AssignHousekeeper(c)
}

func (h *APIHandler) ListMyCleaningRequests(c *gin.Context) {
	h.cleaning.ListMyCleaningRequests(c)
}

func (h *APIHandler) ListMyShifts(c *gin.Context, params ListMyShiftsParams) {
	h.cleaning.ListMyShifts(c, params)
}

// --- Stays / inventory -------------------------------------------------

func (h *APIHandler) ListStays(c *gin.Context, params ListStaysParams) {
	h.stays.ListStays(c, params)
}

func (h *APIHandler) CreateStay(c *gin.Context) {
	h.stays.CreateStay(c)
}

func (h *APIHandler) GetStay(c *gin.Context, stayId int64) {
	h.stays.GetStay(c, stayId)
}

func (h *APIHandler) CheckInStay(c *gin.Context, stayId int64) {
	h.stays.CheckInStay(c, stayId)
}

func (h *APIHandler) CheckOutStay(c *gin.Context, stayId int64) {
	h.stays.CheckOutStay(c, stayId)
}

func (h *APIHandler) CancelStay(c *gin.Context, stayId int64) {
	h.stays.CancelStay(c, stayId)
}

func (h *APIHandler) GetMyStay(c *gin.Context) {
	h.stays.GetMyStay(c)
}

func (h *APIHandler) ListResidences(c *gin.Context, params ListResidencesParams) {
	h.stays.ListResidences(c, params)
}

func (h *APIHandler) ListDormUnits(c *gin.Context, params ListDormUnitsParams) {
	h.stays.ListDormUnits(c, params)
}

func (h *APIHandler) Healthz(c *gin.Context) {
	h.stays.Healthz(c)
}
