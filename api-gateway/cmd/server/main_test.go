// Package main provides functionality for server.
package main

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/transcandence/campusplusplus/api-gateway/internal/config"
	"github.com/transcandence/campusplusplus/api-gateway/internal/middleware"
	"github.com/transcandence/campusplusplus/api-gateway/internal/proxy"
)

// -----------------------------------------------------------------------------
// Test environment
// -----------------------------------------------------------------------------

type gatewayTestEnv struct {
	gatewayURL  string
	privKey     *rsa.PrivateKey
	identitySrv *httptest.Server
	housingSrv  *httptest.Server
	gatewaySrv  *httptest.Server
}

type capturedUpstreamReq struct {
	Method string
	Path   string
	Query  string
	Header http.Header
	Body   string
}

func setupGatewayTestEnv(
	t *testing.T,
	onIdentity http.HandlerFunc,
	onHousing http.HandlerFunc,
) *gatewayTestEnv {
	t.Helper()

	privKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("failed to generate test RSA key: %v", err)
	}

	defaultHandler := func(serviceName string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)

			_ = json.NewEncoder(w).Encode(map[string]string{
				"service": serviceName,
				"path":    r.URL.Path,
			})
		}
	}

	if onIdentity == nil {
		onIdentity = defaultHandler("identity")
	}
	if onHousing == nil {
		onHousing = defaultHandler("housing")
	}

	identitySrv := httptest.NewServer(onIdentity)
	housingSrv := httptest.NewServer(onHousing)

	routes := []config.RouteConfig{
		{
			ID:          "identity",
			Prefix:      "/api/v1/identity",
			Upstream:    identitySrv.URL,
			StripPrefix: "/api/v1",
		},
		{
			ID:          "housing",
			Prefix:      "/api/v1/housing",
			Upstream:    housingSrv.URL,
			StripPrefix: "/api/v1",
		},
		{
			ID:          "health",
			Prefix:      "/healthz",
			Upstream:    identitySrv.URL,
			StripPrefix: "",
		},
	}

	gatewayProxy, err := proxy.NewProxy(routes)
	if err != nil {
		identitySrv.Close()
		housingSrv.Close()
		t.Fatalf("failed to construct proxy: %v", err)
	}

	mux := http.NewServeMux()

	// This test handles health locally, preserving the original test behavior.
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})

	mux.Handle("/", gatewayProxy)

	protectedHandler := middleware.JwtAuth(&privKey.PublicKey, mux)
	gatewaySrv := httptest.NewServer(protectedHandler)

	t.Cleanup(func() {
		gatewaySrv.Close()
		identitySrv.Close()
		housingSrv.Close()
	})

	return &gatewayTestEnv{
		gatewayURL:  gatewaySrv.URL,
		privKey:     privKey,
		identitySrv: identitySrv,
		housingSrv:  housingSrv,
		gatewaySrv:  gatewaySrv,
	}
}

// -----------------------------------------------------------------------------
// JWT helpers
// -----------------------------------------------------------------------------

func signTestJWT(
	t *testing.T,
	priv *rsa.PrivateKey,
	claims map[string]any,
) string {
	t.Helper()

	headerBytes, err := json.Marshal(map[string]string{
		"alg": "RS256",
		"typ": "JWT",
	})
	if err != nil {
		t.Fatalf("marshal header: %v", err)
	}

	claimsBytes, err := json.Marshal(claims)
	if err != nil {
		t.Fatalf("marshal claims: %v", err)
	}

	unsigned := base64.RawURLEncoding.EncodeToString(headerBytes) + "." +
		base64.RawURLEncoding.EncodeToString(claimsBytes)

	digest := sha256.Sum256([]byte(unsigned))

	sig, err := rsa.SignPKCS1v15(
		rand.Reader,
		priv,
		crypto.SHA256,
		digest[:],
	)
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}

	return unsigned + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func validTestToken(t *testing.T, priv *rsa.PrivateKey) string {
	t.Helper()

	return signTestJWT(t, priv, map[string]any{
		"user_id":   int64(42),
		"role":      "student",
		"campus_id": int64(3),
		"sid":       int64(8801),
		"exp":       time.Now().Add(15 * time.Minute).Unix(),
	})
}

// -----------------------------------------------------------------------------
// Problem JSON helper
// -----------------------------------------------------------------------------

func assertProblemJSON(
	t *testing.T,
	resp *http.Response,
	expectedStatus int,
) map[string]any {
	t.Helper()

	if resp.StatusCode != expectedStatus {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf(
			"expected HTTP status %d, got %d (body: %s)",
			expectedStatus,
			resp.StatusCode,
			string(body),
		)
	}

	if ct := resp.Header.Get("Content-Type"); ct != "application/problem+json" {
		t.Errorf(
			"expected Content-Type %q, got %q",
			"application/problem+json",
			ct,
		)
	}

	var problem map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&problem); err != nil {
		t.Fatalf("failed to decode problem+json body: %v", err)
	}

	if statusVal, ok := problem["status"].(float64); !ok ||
		int(statusVal) != expectedStatus {
		t.Errorf(
			"expected problem.status = %d, got %v",
			expectedStatus,
			problem["status"],
		)
	}

	if title, ok := problem["title"].(string); !ok || title == "" {
		t.Errorf("expected non-empty problem.title, got %v", problem["title"])
	}

	if detail, ok := problem["detail"].(string); !ok || detail == "" {
		t.Errorf("expected non-empty problem.detail, got %v", problem["detail"])
	}

	return problem
}

// -----------------------------------------------------------------------------
// Scenario 1: Public login pass-through
// -----------------------------------------------------------------------------

func TestIntegration_PublicPassThrough_Login(t *testing.T) {
	var captured capturedUpstreamReq

	env := setupGatewayTestEnv(t, func(w http.ResponseWriter, r *http.Request) {
		rawBody, _ := io.ReadAll(r.Body)

		captured = capturedUpstreamReq{
			Method: r.Method,
			Path:   r.URL.Path,
			Query:  r.URL.RawQuery,
			Header: r.Header.Clone(),
			Body:   string(rawBody),
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"access_token":"jwt-abc","token_type":"Bearer"}`))
	}, nil)

	payload := `{"email":"student@um6p.ma","password":"secret"}`

	req, err := http.NewRequest(
		http.MethodPost,
		env.gatewayURL+"/api/v1/identity/auth/login",
		bytes.NewBufferString(payload),
	)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}

	req.Header.Set("Content-Type", "application/json")

	// Client-supplied identity headers must not be trusted.
	req.Header.Set("X-User-Id", "999")
	req.Header.Set("X-User-Role", "admin")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", resp.StatusCode)
	}

	body, _ := io.ReadAll(resp.Body)
	expectedBody := `{"access_token":"jwt-abc","token_type":"Bearer"}`

	if string(body) != expectedBody {
		t.Errorf("unexpected response body: %s", string(body))
	}

	if captured.Method != http.MethodPost {
		t.Errorf("expected upstream POST, got %s", captured.Method)
	}

	if captured.Path != "/identity/auth/login" {
		t.Errorf("expected upstream path /identity/auth/login, got %s", captured.Path)
	}

	if captured.Body != payload {
		t.Errorf("expected upstream body %s, got %s", payload, captured.Body)
	}

	if got := captured.Header.Get("X-User-Id"); got != "" {
		t.Errorf("expected spoofed X-User-Id stripped, got %q", got)
	}

	if got := captured.Header.Get("X-User-Role"); got != "" {
		t.Errorf("expected spoofed X-User-Role stripped, got %q", got)
	}
}

// -----------------------------------------------------------------------------
// Scenario 2: Health check is public
// -----------------------------------------------------------------------------

func TestIntegration_HealthCheck_Public(t *testing.T) {
	env := setupGatewayTestEnv(t, nil, nil)

	req, err := http.NewRequest(
		http.MethodGet,
		env.gatewayURL+"/healthz",
		nil,
	)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response body: %v", err)
	}

	if string(body) != `{"status":"ok"}` {
		t.Errorf("unexpected health response: %s", string(body))
	}
}

// -----------------------------------------------------------------------------
// Scenario 3: Protected route, valid JWT, injected headers
// -----------------------------------------------------------------------------

func TestIntegration_ProtectedRoute_ValidTokenInjectsHeadersAndProxies(t *testing.T) {
	var captured capturedUpstreamReq

	env := setupGatewayTestEnv(t, nil, func(w http.ResponseWriter, r *http.Request) {
		captured = capturedUpstreamReq{
			Method: r.Method,
			Path:   r.URL.Path,
			Query:  r.URL.RawQuery,
			Header: r.Header.Clone(),
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"rooms":[{"id":101,"building":"Atlas"}]}`))
	})

	token := validTestToken(t, env.privKey)

	req, err := http.NewRequest(
		http.MethodGet,
		env.gatewayURL+"/api/v1/housing/rooms",
		nil,
	)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}

	req.Header.Set("Authorization", "Bearer "+token)

	// Attempt spoofing identity headers from the client.
	req.Header.Set("X-User-Id", "1")
	req.Header.Set("X-User-Role", "superadmin")
	req.Header.Set("X-Campus-Id", "99")
	req.Header.Set("X-Session-Id", "1")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", resp.StatusCode)
	}

	if captured.Path != "/housing/rooms" {
		t.Errorf("expected stripped upstream path /housing/rooms, got %s", captured.Path)
	}

	expectedHeaders := map[string]string{
		"X-User-Id":    "42",
		"X-User-Role":  "student",
		"X-Campus-Id":  "3",
		"X-Session-Id": "8801",
	}

	for k, want := range expectedHeaders {
		if got := captured.Header.Get(k); got != want {
			t.Errorf("upstream header %s = %q, want %q", k, got, want)
		}
	}

	if captured.Header.Get("X-Request-Id") == "" {
		t.Error("expected X-Request-Id to be injected by gateway director")
	}

	if got := captured.Header.Get("Authorization"); got != "Bearer "+token {
		t.Errorf("expected Authorization preserved upstream")
	}
}

// -----------------------------------------------------------------------------
// Scenario 4: Query parameters survive proxying
// -----------------------------------------------------------------------------

func TestIntegration_ProtectedRoute_PreservesQueryParameters(t *testing.T) {
	var captured capturedUpstreamReq

	env := setupGatewayTestEnv(t, nil, func(w http.ResponseWriter, r *http.Request) {
		captured = capturedUpstreamReq{
			Method: r.Method,
			Path:   r.URL.Path,
			Query:  r.URL.RawQuery,
			Header: r.Header.Clone(),
		}
		w.WriteHeader(http.StatusOK)
	})

	token := validTestToken(t, env.privKey)

	req, err := http.NewRequest(
		http.MethodGet,
		env.gatewayURL+"/api/v1/housing/rooms?building=Atlas&page=2",
		nil,
	)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}

	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", resp.StatusCode)
	}

	if captured.Path != "/housing/rooms" {
		t.Errorf("expected upstream path /housing/rooms, got %s", captured.Path)
	}

	if captured.Query != "building=Atlas&page=2" {
		t.Errorf("expected query building=Atlas&page=2, got %q", captured.Query)
	}
}

// -----------------------------------------------------------------------------
// Scenario 5: Token rejections
// -----------------------------------------------------------------------------

func TestIntegration_TokenRejections_Return401ProblemJSON(t *testing.T) {
	upstreamHit := false

	env := setupGatewayTestEnv(t, nil, func(w http.ResponseWriter, r *http.Request) {
		upstreamHit = true
		w.WriteHeader(http.StatusOK)
	})

	otherKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate secondary RSA key: %v", err)
	}

	expiredToken := signTestJWT(t, env.privKey, map[string]any{
		"user_id":   int64(42),
		"role":      "student",
		"campus_id": int64(3),
		"sid":       int64(8801),
		"exp":       time.Now().Add(-5 * time.Minute).Unix(),
	})

	tamperedSigToken := signTestJWT(t, otherKey, map[string]any{
		"user_id":   int64(42),
		"role":      "student",
		"campus_id": int64(3),
		"sid":       int64(8801),
		"exp":       time.Now().Add(15 * time.Minute).Unix(),
	})

	cases := []struct {
		name       string
		authHeader string
	}{
		{
			name:       "missing token",
			authHeader: "",
		},
		{
			name:       "expired token",
			authHeader: "Bearer " + expiredToken,
		},
		{
			name:       "tampered signature",
			authHeader: "Bearer " + tamperedSigToken,
		},
		{
			name:       "malformed token",
			authHeader: "Bearer abc.def.xyz",
		},
		{
			name:       "wrong authorization scheme",
			authHeader: "Basic abc123",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			upstreamHit = false

			req, err := http.NewRequest(
				http.MethodGet,
				env.gatewayURL+"/api/v1/housing/rooms",
				nil,
			)
			if err != nil {
				t.Fatalf("new request: %v", err)
			}

			if tc.authHeader != "" {
				req.Header.Set("Authorization", tc.authHeader)
			}

			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatalf("request failed: %v", err)
			}
			defer resp.Body.Close()

			assertProblemJSON(t, resp, http.StatusUnauthorized)

			if upstreamHit {
				t.Fatal("upstream service must not be contacted on 401 rejection")
			}
		})
	}
}

// -----------------------------------------------------------------------------
// Scenario 6: Public registration pass-through
// -----------------------------------------------------------------------------

func TestIntegration_PublicPassThrough_Register(t *testing.T) {
	var captured capturedUpstreamReq

	env := setupGatewayTestEnv(t, func(w http.ResponseWriter, r *http.Request) {
		rawBody, _ := io.ReadAll(r.Body)

		captured = capturedUpstreamReq{
			Method: r.Method,
			Path:   r.URL.Path,
			Query:  r.URL.RawQuery,
			Header: r.Header.Clone(),
			Body:   string(rawBody),
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"registered":true}`))
	}, nil)

	payload := `{"fullName":"Test User","email":"test@example.com","password":"secret"}`

	req, err := http.NewRequest(
		http.MethodPost,
		env.gatewayURL+"/api/v1/identity/auth/register",
		bytes.NewBufferString(payload),
	)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-User-Id", "999")
	req.Header.Set("X-User-Role", "admin")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201 Created, got %d", resp.StatusCode)
	}

	if captured.Method != http.MethodPost {
		t.Errorf("expected upstream POST, got %s", captured.Method)
	}

	if captured.Path != "/identity/auth/register" {
		t.Errorf("expected upstream path /identity/auth/register, got %s", captured.Path)
	}

	if captured.Body != payload {
		t.Errorf("expected upstream body %s, got %s", payload, captured.Body)
	}

	if got := captured.Header.Get("X-User-Id"); got != "" {
		t.Errorf("expected spoofed X-User-Id stripped, got %q", got)
	}

	if got := captured.Header.Get("X-User-Role"); got != "" {
		t.Errorf("expected spoofed X-User-Role stripped, got %q", got)
	}
}

// -----------------------------------------------------------------------------
// Scenario 7: Routing errors (404 and 502)
// -----------------------------------------------------------------------------

func TestIntegration_RoutingErrors(t *testing.T) {
	t.Run("non-existent route returns 404 Problem JSON", func(t *testing.T) {
		env := setupGatewayTestEnv(t, nil, nil)

		token := validTestToken(t, env.privKey)

		req, err := http.NewRequest(
			http.MethodGet,
			env.gatewayURL+"/api/v1/nonexistent/resource",
			nil,
		)
		if err != nil {
			t.Fatalf("new request: %v", err)
		}

		req.Header.Set("Authorization", "Bearer "+token)

		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("request failed: %v", err)
		}
		defer resp.Body.Close()

		assertProblemJSON(t, resp, http.StatusNotFound)
	})

	t.Run("downstream unavailable returns 502 Problem JSON and request ID", func(t *testing.T) {
		env := setupGatewayTestEnv(t, nil, nil)

		// Shut down Housing upstream to simulate connection refused.
		env.housingSrv.Close()

		token := validTestToken(t, env.privKey)

		req, err := http.NewRequest(
			http.MethodGet,
			env.gatewayURL+"/api/v1/housing/rooms",
			nil,
		)
		if err != nil {
			t.Fatalf("new request: %v", err)
		}

		req.Header.Set("Authorization", "Bearer "+token)

		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("request failed: %v", err)
		}
		defer resp.Body.Close()

		problem := assertProblemJSON(t, resp, http.StatusBadGateway)

		headerReqID := resp.Header.Get("X-Request-Id")
		if headerReqID == "" {
			t.Error("expected non-empty X-Request-Id response header on 502")
		}

		bodyReqID, ok := problem["requestId"].(string)
		if !ok || bodyReqID == "" {
			t.Error("expected non-empty requestId field in Problem JSON body")
		}

		if headerReqID != bodyReqID {
			t.Errorf(
				"X-Request-Id header (%q) does not match body requestId (%q)",
				headerReqID,
				bodyReqID,
			)
		}
	})
}
