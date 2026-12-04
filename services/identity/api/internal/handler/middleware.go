// Package handler provides functionality for handler.
package handler

import (
	"crypto/rsa"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/transcandence/campusplusplus/platform/go/httpmw"
	"github.com/transcandence/campusplusplus/platform/go/problem"
	"github.com/transcandence/campusplusplus/services/identity/api/internal/model"
	"github.com/transcandence/campusplusplus/services/identity/api/internal/service"
)

func RequestIDMiddleware() gin.HandlerFunc {
	return httpmw.RequestIDMiddleware(false)
}

func CORSMiddleware() gin.HandlerFunc {
	return httpmw.CORSMiddleware()
}

func BearerAuthMiddleware(publicKey *rsa.PublicKey) MiddlewareFunc {
	return func(c *gin.Context) {
		httpmw.BearerAuthMiddleware(publicKey)(c)
	}
}

// UserStatusMiddleware rejects requests whose access token belongs to a user
// that is no longer active: soft-deleted, suspended, or no longer present.
// It runs after BearerAuthMiddleware, so it only sees authenticated routes.
func UserStatusMiddleware(authService *service.AuthService) MiddlewareFunc {
	return func(c *gin.Context) {
		userIDVal, ok := c.Get(httpmw.ContextUserID)
		if !ok {
			// Public route (no auth scope) — nothing to check.
			return
		}
		userID, _ := userIDVal.(int64)

		_, status, deleted, err := authService.GetAuthState(c.Request.Context(), userID)
		if err != nil {
			// User no longer exists — the token references a gone account.
			respondProblem(c, http.StatusUnauthorized, model.ErrCodeUnauthorized, model.MsgUnauthorized)
			c.Abort()
			return
		}
		if deleted || status == model.StatusSuspended {
			respondProblem(c, http.StatusForbidden, model.ErrCodeAccountSuspended, model.MsgAccountSuspended)
			c.Abort()
			return
		}
	}
}

func CustomErrorHandler(c *gin.Context, err error, statusCode int) {
	problem.Respond(c, statusCode, "validation_failed", err.Error())
}

func respondProblem(c *gin.Context, status int, code, detail string) {
	problem.Respond(c, status, code, detail)
}
