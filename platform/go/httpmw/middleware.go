// Package httpmw provides reusable Gin middleware for HTTP services.
package httpmw

import (
	"crypto/rsa"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/transcandence/campusplusplus/platform/go/auth"
	"github.com/transcandence/campusplusplus/platform/go/grpcx"
	"github.com/transcandence/campusplusplus/platform/go/problem"
)

const ContextRequestID = "requestId"

const (
	ContextUserID     = "userID"
	ContextSessionID  = "sessionID"
	ContextCampusID   = "campusID"
	ContextRole       = "role"
	ContextWorkerRole = "workerRole"
)

// BearerAuthScopes is the gin context key used by generated handlers to
// indicate that a route requires Bearer authentication.
const BearerAuthScopes = "bearerAuth.Scopes"

// RequestIDMiddleware injects an RFC 4122 UUID into the X-Request-Id header
// and context. When bridgeGRPC is true, the ID is also attached to the
// request context as outgoing gRPC metadata (for services that call identity).
func RequestIDMiddleware(bridgeGRPC bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		reqID := c.GetHeader("X-Request-Id")
		if _, err := uuid.Parse(reqID); err != nil {
			reqID = uuid.NewString()
		}
		c.Header("X-Request-Id", reqID)
		c.Set(ContextRequestID, reqID)
		if bridgeGRPC {
			c.Request = c.Request.WithContext(grpcx.WithRequestID(c.Request.Context(), reqID))
		}
		c.Next()
	}
}

// CORSMiddleware handles CORS headers and preflight OPTIONS requests.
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

// BearerAuthMiddleware validates Bearer JWT access tokens for protected routes.
func BearerAuthMiddleware(publicKey *rsa.PublicKey) gin.HandlerFunc {
	return func(c *gin.Context) {
		if _, required := c.Get(BearerAuthScopes); !required {
			c.Next()
			return
		}

		parts := strings.Fields(c.GetHeader("Authorization"))
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			problem.Respond(c, http.StatusUnauthorized, "unauthorized", "Missing or malformed Authorization header")
			c.Abort()
			return
		}

		claims, err := auth.VerifyAccessToken(parts[1], publicKey)
		if err != nil {
			problem.Respond(c, http.StatusUnauthorized, "unauthorized", "Invalid or expired access token")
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
