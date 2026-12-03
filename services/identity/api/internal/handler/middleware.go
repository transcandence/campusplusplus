// Package handler provides functionality for handler.
package handler

import (
	"crypto/rsa"
	"crypto/subtle"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/transcandence/campusplusplus/platform/go/httpmw"
	"github.com/transcandence/campusplusplus/platform/go/problem"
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

// InternalApiTokenMiddleware enforces X-Internal-Api-Token only on routes with InternalApiTokenScopes.
func InternalApiTokenMiddleware(expectedToken string) MiddlewareFunc {
	expectedBytes := []byte(expectedToken)

	return func(c *gin.Context) {
		if _, exists := c.Get(InternalApiTokenScopes); !exists {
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
	problem.Respond(c, statusCode, "validation_failed", err.Error())
}

func respondProblem(c *gin.Context, status int, code, detail string) {
	problem.Respond(c, status, code, detail)
}
