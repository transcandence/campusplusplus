// Package handler provides functionality for handler.
package handler

import (
	"crypto/rsa"

	"github.com/gin-gonic/gin"
	"github.com/transcandence/campusplusplus/platform/go/httpmw"
	"github.com/transcandence/campusplusplus/platform/go/problem"
)

const (
	contextRequestID  = httpmw.ContextRequestID
	ContextUserID     = httpmw.ContextUserID
	ContextSessionID  = httpmw.ContextSessionID
	ContextCampusID   = httpmw.ContextCampusID
	ContextRole       = httpmw.ContextRole
	ContextWorkerRole = httpmw.ContextWorkerRole
)

func RequestIDMiddleware() gin.HandlerFunc {
	return httpmw.RequestIDMiddleware(true)
}

func CORSMiddleware() gin.HandlerFunc {
	return httpmw.CORSMiddleware()
}

func BearerAuthMiddleware(publicKey *rsa.PublicKey) MiddlewareFunc {
	return func(c *gin.Context) {
		httpmw.BearerAuthMiddleware(publicKey)(c)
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
