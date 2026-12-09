// Package handler provides functionality for handler.
package handler

import (
	"context"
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

func UserStatusMiddleware(authService *service.AuthService) MiddlewareFunc {
	mw := httpmw.UserStatusMiddleware(func(ctx context.Context, userID int64) (bool, bool, error) {
		_, status, deleted, err := authService.GetAuthState(ctx, userID)
		return status == model.StatusSuspended, deleted, err
	})
	return func(c *gin.Context) {
		mw(c)
	}
}

func CustomErrorHandler(c *gin.Context, err error, statusCode int) {
	code := "validation_failed"
	if statusCode == http.StatusBadRequest {
		code = "bad_request"
	}
	problem.Respond(c, statusCode, code, err.Error())
}

func respondProblem(c *gin.Context, status int, code, detail string) {
	problem.Respond(c, status, code, detail)
}
