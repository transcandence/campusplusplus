package middleware

import (
	"crypto/rsa"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/transcandence/campusplusplus/platform/go/auth"
)

var logger = slog.New(slog.NewJSONHandler(os.Stdout, nil))

type ProblemDetails struct {
	Type      string `json:"type"`
	Title     string `json:"title"`
	Status    int    `json:"status"`
	Code      string `json:"code"`
	Detail    string `json:"detail"`
	Instance  string `json:"instance,omitempty"`
	RequestID string `json:"requestId"`
}

func isPublicRoute(Method, Path string) bool {
	switch {
	case Method == http.MethodPost && Path == "/api/v1/identity/auth/logout":
		return true
	case Method == http.MethodPost && Path == "/api/v1/identity/auth/login":
		return true
	case Method == http.MethodPost && Path == "/api/v1/identity/auth/refresh":
		return true
	case Method == http.MethodPost && Path == "/api/v1/identity/auth/register":
		return true
	case Method == http.MethodPost && Path == "/api/v1/identity/auth/verify-email":
		return true
	case Method == http.MethodPost && Path == "/api/v1/identity/auth/resend-verification":
		return true
	case Method == http.MethodGet && Path == "/healthz":
		return true
	case Method == http.MethodGet && Path == "/api/v1/housing/healthz":
		return true
	default:
		return false
	}
}

func isPartnerPath(Path string) bool {
	return Path == "/api/v1/partner" || strings.HasPrefix(Path, "/api/v1/partner/")
}

func isInternalPath(Path string) bool {
	for _, svc := range []string{"/api/v1/identity/internal", "/api/v1/housing/internal"} {
		if Path == svc || strings.HasPrefix(Path, svc+"/") {
			return true
		}
	}
	return false
}

func writeProblem401(w http.ResponseWriter, r *http.Request, detail string) {
	requestID := r.Header.Get("X-Request-Id")

	if requestID == "" {
		requestID = "unknown"
	}

	problem := ProblemDetails{
		Type:      "https://api.campus.ma/errors/unauthorized",
		Title:     "Unauthorized",
		Status:    http.StatusUnauthorized,
		Code:      "invalid_token",
		Detail:    detail,
		Instance:  r.URL.Path,
		RequestID: requestID,
	}

	w.Header().Set("Content-Type", "application/problem+json")
	w.Header().Set("X-Request-Id", requestID)
	w.Header().Set("WWW-Authenticate", `Bearer realm="campus-api"`)

	w.WriteHeader(http.StatusUnauthorized)
	json.NewEncoder(w).Encode(problem)
}

func JwtAuth(publicKey *rsa.PublicKey, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Del("X-User-Id")
		r.Header.Del("X-User-Role")
		r.Header.Del("X-Campus-Id")
		r.Header.Del("X-Session-Id")

		if isInternalPath(r.URL.Path) {
			logger.Warn("internal path blocked at the edge", "method", r.Method, "path", r.URL.Path,
				"remote_addr", r.RemoteAddr,
			)
			writeProblem(w, r, http.StatusNotFound, "not_found", "No upstream route matches the requested path")
			return
		}

		// Partner routes authenticate with X-API-Key in PartnerAuth, which
		// wraps this handler.
		if isPartnerPath(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}

		if isPublicRoute(r.Method, r.URL.Path) {
			logger.Info("auth bypassed for public route", "method", r.Method, "path", r.URL.Path,
				"remote_addr", r.RemoteAddr,
			)
			next.ServeHTTP(w, r)
			return
		}
		authHeader := r.Header.Get("Authorization")
		parts := strings.Fields(authHeader)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			logger.Warn("unauthorized request: missing or malformed bearer header",
				"method", r.Method,
				"path", r.URL.Path,
				"remote_addr", r.RemoteAddr,
			)
			writeProblem401(w, r, "Missing or malformed Authorization header.")
			return
		}
		claims, err := auth.VerifyAccessToken(parts[1], publicKey)
		if err != nil {
			logger.Warn("unauthorized request: token verification failed",
				"method", r.Method,
				"path", r.URL.Path,
				"remote_addr", r.RemoteAddr,
				"error", err.Error(),
			)
			writeProblem401(w, r, "Access token is invalid or expired.")
			return
		}
		userID := strconv.FormatInt(claims.UserID, 10)
		campusID := strconv.FormatInt(claims.CampusID, 10)
		sessionID := strconv.FormatInt(claims.SessionID, 10)

		r.Header.Set("X-User-Id", userID)
		r.Header.Set("X-User-Role", claims.Role)
		r.Header.Set("X-Campus-Id", campusID)
		r.Header.Set("X-Session-Id", sessionID)

		logger.Info("request authenticated",
			"method", r.Method,
			"path", r.URL.Path,
			"user_id", userID,
			"role", claims.Role,
			"campus_id", campusID,
			"session_id", sessionID,
		)
		next.ServeHTTP(w, r)
	})
}
