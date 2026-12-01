// Package handler provides functionality for handler.
package handler

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/transcandence/campusplusplus/platform/go/auth"
	"github.com/transcandence/campusplusplus/services/housing/api/internal/model"
)

func writeServiceError(c *gin.Context, err error) {
	var appErr *model.AppError
	if !errors.As(err, &appErr) {
		respondProblem(c, http.StatusInternalServerError, "internal_error", "An unexpected error occurred")
		return
	}
	if appErr.Status == http.StatusUnprocessableEntity && appErr.Field != "" {
		respondValidationProblem(c, appErr.Code, appErr.Detail, appErr.Field, appErr.Code)
		return
	}
	respondProblem(c, appErr.Status, appErr.Code, appErr.Detail)
}

func accountFrom(c *gin.Context) model.Account {
	uid, _ := c.Get(ContextUserID)
	cid, _ := c.Get(ContextCampusID)
	userID, _ := uid.(int64)
	campusID, _ := cid.(int64)

	return model.Account{
		UserID:     userID,
		CampusID:   campusID,
		Role:       c.GetString(ContextRole),
		WorkerRole: auth.WorkerRole(c.GetString(ContextWorkerRole)),
	}
}
