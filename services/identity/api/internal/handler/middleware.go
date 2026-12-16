// Package handler provides functionality for handler.
package handler

import (
	"context"
	"crypto/rsa"
	"crypto/subtle"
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

func CORSMiddleware(origins ...string) gin.HandlerFunc {
	return httpmw.CORSMiddleware(origins...)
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

// InternalApiTokenMiddleware enforces X-Internal-Api-Token only on routes with InternalApiTokenScopes.
func InternalApiTokenMiddleware(expectedToken string) MiddlewareFunc {
	expectedBytes := []byte(expectedToken)

	return func(c *gin.Context) {
		// generated.go stores this scope under the string form of the key.
		if _, exists := c.Get(string(InternalApiTokenScopes)); !exists {
			c.Next()
			return
		}

		provided := c.GetHeader("X-Internal-Api-Token")
		if provided == "" || subtle.ConstantTimeCompare([]byte(provided), expectedBytes) != 1 {
			respondProblem(c, http.StatusUnauthorized, "invalid_internal_api_token", "Missing or invalid X-Internal-Api-Token header")
			c.Abort()
			return
		}

		c.Next()
	}
}

// CustomErrorHandler formats framework and binding errors as RFC 9457 Problem Details.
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
