package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func (h *StaysHandler) CreateCleaningRequest(c *gin.Context) { notImplemented(c) }
func (h *StaysHandler) ListCleaningTasks(c *gin.Context, _ ListCleaningTasksParams) {
	notImplemented(c)
}
func (h *StaysHandler) StartCleaningTask(c *gin.Context, _ int64)    { notImplemented(c) }
func (h *StaysHandler) CompleteCleaningTask(c *gin.Context, _ int64) { notImplemented(c) }
func (h *StaysHandler) AssignHousekeeper(c *gin.Context)             { notImplemented(c) }
func (h *StaysHandler) ListMyCleaningRequests(c *gin.Context)        { notImplemented(c) }
func (h *StaysHandler) ListMyShifts(c *gin.Context, _ ListMyShiftsParams) {
	notImplemented(c)
}

func notImplemented(c *gin.Context) {
	respondProblem(c, http.StatusNotImplemented, "not_implemented", "Cleaning operations are not implemented yet")
}
