package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeRoutesFile(t *testing.T, content string) string {
	t.Helper()

	filename := filepath.Join(t.TempDir(), "routes.yaml")

	if err := os.WriteFile(filename, []byte(content), 0600); err != nil {
		t.Fatalf("failed to write routes file: %v", err)
	}

	return filename
}

func TestLoadRoutes(t *testing.T) {
	tests := []struct {
		name        string
		content     string
		wantErr     bool
		errContains string
	}{
		{
			name: "valid routes",
			content: `
routes:
  - id: identity
    prefix: /api/v1/identity
    upstream: http://identity:8080
    strip_prefix: /api/v1
  - id: housing
    prefix: /api/v1/housing
    upstream: http://housing:8080
    strip_prefix: /api/v1
  - id: health
    prefix: /healthz
    upstream: http://identity:8080
    strip_prefix: ""
`,
			wantErr: false,
		},
		{
			name: "empty routes",
			content: `
routes: []
`,
			wantErr:     true,
			errContains: "at least one route is required",
		},
		{
			name: "missing route id",
			content: `
routes:
  - prefix: /api/v1/identity
    upstream: http://identity:8080
`,
			wantErr:     true,
			errContains: "id is required",
		},
		{
			name: "duplicate route id",
			content: `
routes:
  - id: identity
    prefix: /api/v1/identity
    upstream: http://identity:8080
  - id: identity
    prefix: /api/v1/housing
    upstream: http://housing:8080
`,
			wantErr:     true,
			errContains: "duplicate id",
		},
		{
			name: "duplicate route prefix",
			content: `
routes:
  - id: identity
    prefix: /api/v1
    upstream: http://identity:8080
  - id: housing
    prefix: /api/v1
    upstream: http://housing:8080
`,
			wantErr:     true,
			errContains: "duplicate prefix",
		},
		{
			name: "prefix without leading slash",
			content: `
routes:
  - id: identity
    prefix: api/v1/identity
    upstream: http://identity:8080
`,
			wantErr:     true,
			errContains: "must start with /",
		},
		{
			name: "prefix containing query",
			content: `
routes:
  - id: identity
    prefix: /api/v1/identity?admin=true
    upstream: http://identity:8080
`,
			wantErr:     true,
			errContains: "query or fragment",
		},
		{
			name: "prefix containing unclean path",
			content: `
routes:
  - id: identity
    prefix: /api/v1/../identity
    upstream: http://identity:8080
`,
			wantErr:     true,
			errContains: "clean path",
		},
		{
			name: "empty strip prefix is valid",
			content: `
routes:
  - id: health
    prefix: /healthz
    upstream: http://identity:8080
    strip_prefix: ""
`,
			wantErr: false,
		},
		{
			name: "invalid upstream scheme",
			content: `
routes:
  - id: identity
    prefix: /api/v1/identity
    upstream: ftp://identity:8080
`,
			wantErr:     true,
			errContains: "scheme must be http or https",
		},
		{
			name: "upstream without hostname",
			content: `
routes:
  - id: identity
    prefix: /api/v1/identity
    upstream: http://
`,
			wantErr:     true,
			errContains: "hostname is required",
		},
		{
			name: "upstream containing path",
			content: `
routes:
  - id: identity
    prefix: /api/v1/identity
    upstream: http://identity:8080/api/v1
`,
			wantErr:     true,
			errContains: "without a path",
		},
		{
			name: "upstream containing credentials",
			content: `
routes:
  - id: identity
    prefix: /api/v1/identity
    upstream: http://user:password@identity:8080
`,
			wantErr:     true,
			errContains: "credentials are not allowed",
		},
		{
			name: "unknown YAML field",
			content: `
routes:
  - id: identity
    prefix: /api/v1/identity
    upstream: http://identity:8080
    strip_prefx: /api/v1
`,
			wantErr:     true,
			errContains: "field strip_prefx not found",
		},
		{
			name: "malformed YAML",
			content: `
routes:
  - id: identity
    prefix: [invalid
`,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			filename := writeRoutesFile(t, tt.content)

			got, err := LoadRoutes(filename)

			if tt.wantErr {
				if err == nil {
					t.Fatal("expected an error, got nil")
				}

				if tt.errContains != "" &&
					!strings.Contains(err.Error(), tt.errContains) {
					t.Fatalf(
						"expected error containing %q, got %q",
						tt.errContains,
						err.Error(),
					)
				}

				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if len(got.Routes) == 0 {
				t.Fatal("expected routes, got none")
			}
		})
	}
}

func TestLoadRoutesFileNotFound(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "missing.yaml")

	_, err := LoadRoutes(filename)

	if err == nil {
		t.Fatal("expected an error for missing file, got nil")
	}

	if !strings.Contains(err.Error(), "read routes config") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestValidateRouteConfig(t *testing.T) {
	tests := []struct {
		name    string
		route   RouteConfig
		wantErr bool
	}{
		{
			name: "valid route",
			route: RouteConfig{
				ID:          "identity",
				Prefix:      "/api/v1/identity",
				Upstream:    "http://identity:8080",
				StripPrefix: "/api/v1",
			},
		},
		{
			name: "valid route with empty strip prefix",
			route: RouteConfig{
				ID:       "health",
				Prefix:   "/healthz",
				Upstream: "http://identity:8080",
			},
		},
		{
			name: "empty route id",
			route: RouteConfig{
				Prefix:   "/api/v1/identity",
				Upstream: "http://identity:8080",
			},
			wantErr: true,
		},
		{
			name: "empty route prefix",
			route: RouteConfig{
				ID:       "identity",
				Upstream: "http://identity:8080",
			},
			wantErr: true,
		},
		{
			name: "empty upstream",
			route: RouteConfig{
				ID:     "identity",
				Prefix: "/api/v1/identity",
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := RoutesConfig{
				Routes: []RouteConfig{tt.route},
			}

			err := config.Validate()

			if tt.wantErr && err == nil {
				t.Fatal("expected validation error, got nil")
			}

			if !tt.wantErr && err != nil {
				t.Fatalf("unexpected validation error: %v", err)
			}
		})
	}
}
