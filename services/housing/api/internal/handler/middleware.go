package handler

import (
	"crypto/rsa"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"
	"github.com/transcandence/campusplusplus/platform/go/auth"
	"github.com/transcandence/campusplusplus/platform/go/grpcx"
)

const (
	contextRequestID  = "requestId"
	ContextUserID     = "userID"
	ContextSessionID  = "sessionID"
	ContextCampusID   = "campusID"
	ContextRole       = "role"
	ContextWorkerRole = "workerRole"
)

func RequestIDMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		reqID := c.GetHeader("X-Request-Id")
		if _, err := uuid.Parse(reqID); err != nil {
			reqID = uuid.NewString()
		}
		c.Header("X-Request-Id", reqID)
		c.Set(contextRequestID, reqID)
		// Carry the same id on any outgoing gRPC call (service -> identity).
		c.Request = c.Request.WithContext(grpcx.WithRequestID(c.Request.Context(), reqID))
		c.Next()
	}
}

func CORSMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Origin, Content-Type, Accept, Authorization, X-Request-Id")
		c.Header("Access-Control-Expose-Headers", "X-Request-Id, Content-Length")

		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

func BearerAuthMiddleware(publicKey *rsa.PublicKey) MiddlewareFunc {
	return func(c *gin.Context) {
		if _, required := c.Get(BearerAuthScopes); !required {
			c.Next()
			return
		}

		parts := strings.Fields(c.GetHeader("Authorization"))
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			respondProblem(c, http.StatusUnauthorized, "unauthorized", "Missing or malformed Authorization header")
			c.Abort()
			return
		}

		claims, err := auth.VerifyAccessToken(parts[1], publicKey)
		if err != nil {
			respondProblem(c, http.StatusUnauthorized, "unauthorized", "Invalid or expired access token")
			c.Abort()
			return
		}

		c.Set(ContextUserID, claims.UserID)
		c.Set(ContextSessionID, claims.SessionID)
		c.Set(ContextCampusID, claims.CampusID)
		c.Set(ContextRole, claims.Role)
		c.Set(ContextWorkerRole, string(claims.WorkerRole))
		c.Next()
	}
}

func CustomErrorHandler(c *gin.Context, err error, statusCode int) {
	respondProblem(c, statusCode, "validation_failed", err.Error())
}

func requestID(c *gin.Context) *openapi_types.UUID {
	parsed, err := uuid.Parse(c.GetString(contextRequestID))
	if err != nil {
		return nil
	}
	return &parsed
}

func writeBody(c *gin.Context, status int, body any) {
	c.Header("Content-Type", "application/problem+json")
	if id := c.GetString(contextRequestID); id != "" {
		c.Header("X-Request-Id", id)
	}
	if status == http.StatusUnauthorized {
		c.Header("WWW-Authenticate", `Bearer realm="campus-api"`)
	}
	c.JSON(status, body)
}

func respondProblem(c *gin.Context, status int, code, detail string) {
	writeBody(c, status, Problem{
		Type:      "about:blank",
		Title:     http.StatusText(status),
		Status:    status,
		Code:      &code,
		Detail:    &detail,
		RequestId: requestID(c),
	})
}

func respondValidationProblem(c *gin.Context, code, detail, field, fieldCode string) {
	message := detail
	body := ValidationProblem{
		Type:      "about:blank",
		Title:     http.StatusText(http.StatusUnprocessableEntity),
		Status:    http.StatusUnprocessableEntity,
		Code:      &code,
		Detail:    &detail,
		RequestId: requestID(c),
	}
	body.Errors = append(body.Errors, struct {
		Code    string  `json:"code"`
		Field   string  `json:"field"`
		Message *string `json:"message,omitempty"`
	}{Code: fieldCode, Field: field, Message: &message})
	writeBody(c, http.StatusUnprocessableEntity, body)
}
