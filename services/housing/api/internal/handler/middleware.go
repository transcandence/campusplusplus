// Package handler provides functionality for handler.
package handler

import (
	"context"
	"crypto/rsa"
	"errors"

	"github.com/gin-gonic/gin"
	"github.com/transcandence/campusplusplus/platform/go/httpmw"
	"github.com/transcandence/campusplusplus/platform/go/problem"
	"github.com/transcandence/campusplusplus/services/housing/api/internal/client"
	"github.com/transcandence/campusplusplus/services/housing/api/internal/model"
)

const (
	ContextUserID     = httpmw.ContextUserID
	ContextSessionID  = httpmw.ContextSessionID
	ContextCampusID   = httpmw.ContextCampusID
	ContextRole       = httpmw.ContextRole
	ContextWorkerRole = httpmw.ContextWorkerRole
)

func RequestIDMiddleware() gin.HandlerFunc {
	return httpmw.RequestIDMiddleware(true)
}

func CORSMiddleware(origins ...string) gin.HandlerFunc {
	return httpmw.CORSMiddleware(origins...)
}

func BearerAuthMiddleware(publicKey *rsa.PublicKey) MiddlewareFunc {
	return func(c *gin.Context) {
		httpmw.BearerAuthMiddleware(publicKey)(c)
	}
}

func UserStatusMiddleware(identity *client.Identity) MiddlewareFunc {
	mw := httpmw.UserStatusMiddleware(func(ctx context.Context, userID int64) (bool, bool, error) {
		user, err := identity.Lookup(ctx, userID)
		if err != nil {
			if errors.Is(err, model.ErrDirectoryUnavailable) || errors.Is(err, model.ErrDirectoryMisconfigured) {
				return false, false, httpmw.ErrStatusCheckUnavailable
			}
			return false, false, err
		}
		return user.Status == "suspended", user.Deleted, nil
	})
	return func(c *gin.Context) {
		mw(c)
	}
}

func CustomErrorHandler(c *gin.Context, err error, statusCode int) {
	problem.Respond(c, statusCode, "validation_failed", err.Error())
}

func respondProblem(c *gin.Context, status int, code, detail string) {
	problem.Respond(c, status, code, detail)
}

func respondValidationProblem(c *gin.Context, code, detail, field, fieldCode string) {
	problem.RespondValidation(c, code, detail, field, fieldCode)
}
