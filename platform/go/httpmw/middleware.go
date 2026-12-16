// Package httpmw provides reusable Gin middleware for HTTP services.
package httpmw

import (
	"context"
	"crypto/rsa"
	"errors"
	"log/slog"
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

const BearerAuthScopes = "bearerAuth.Scopes"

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

func CORSMiddleware(allowedOrigins ...string) gin.HandlerFunc {
	allow := make(map[string]struct{}, len(allowedOrigins))
	for _, o := range allowedOrigins {
		allow[o] = struct{}{}
	}

	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if _, ok := allow[origin]; ok {
			c.Header("Access-Control-Allow-Origin", origin)
			c.Header("Vary", "Origin")
			c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			c.Header("Access-Control-Allow-Headers", "Origin, Content-Type, Accept, Authorization, X-Request-Id")
			c.Header("Access-Control-Expose-Headers", "X-Request-Id, Content-Length")
		}

		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

func MaxBodyMiddleware(maxBytes int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		if maxBytes > 0 && c.Request.Body != nil {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes)
		}
		c.Next()
	}
}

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

var ErrStatusCheckUnavailable = errors.New("user status check unavailable")

type UserStatusChecker func(ctx context.Context, userID int64) (suspended bool, deleted bool, err error)

func UserStatusMiddleware(check UserStatusChecker) gin.HandlerFunc {
	return func(c *gin.Context) {
		userIDVal, ok := c.Get(ContextUserID)
		if !ok {
			c.Next()
			return
		}
		userID, ok := userIDVal.(int64)
		if !ok {
			problem.Respond(c, http.StatusUnauthorized, "unauthorized", "Authentication required")
			c.Abort()
			return
		}

		suspended, deleted, err := check(c.Request.Context(), userID)
		if err != nil {
			if errors.Is(err, ErrStatusCheckUnavailable) {
				problem.Respond(c, http.StatusServiceUnavailable, "service_unavailable", "Authentication status check is temporarily unavailable")
				c.Abort()
				return
			}
			problem.Respond(c, http.StatusInternalServerError, "internal_error", "An unexpected error occurred")
			c.Abort()
			return
		}
		if deleted || suspended {
			problem.Respond(c, http.StatusForbidden, "account_suspended", "This account is suspended. Contact the administration.")
			c.Abort()
			return
		}
		c.Next()
	}
}

func RecoveryMiddleware() gin.HandlerFunc {
	return gin.CustomRecovery(func(c *gin.Context, recovered any) {
		slog.Error("panic recovered",
			"panic", recovered,
			"request_id", c.GetString(ContextRequestID),
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
		)
		problem.Respond(c, http.StatusInternalServerError, "internal_error", "An unexpected error occurred")
		c.Abort()
	})
}

func NoRouteHandler() gin.HandlerFunc {
	return func(c *gin.Context) {
		problem.Respond(c, http.StatusNotFound, "not_found", "Route not found")
	}
}

func NoMethodHandler(router *gin.Engine) gin.HandlerFunc {
	return func(c *gin.Context) {
		allow := make([]string, 0, 4)
		seen := make(map[string]struct{})
		for _, route := range router.Routes() {
			if route.Path == c.Request.URL.Path {
				if _, ok := seen[route.Method]; ok {
					continue
				}
				seen[route.Method] = struct{}{}
				allow = append(allow, route.Method)
			}
		}
		if len(allow) > 0 {
			c.Header("Allow", strings.Join(allow, ", "))
		}
		problem.Respond(c, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed")
	}
}
