// Package config loads and validates the identity service's runtime
// configuration from the environment.
//
// It is the single place .env is loaded: cmd/server, cmd/migrate, and tests
// all go through Load(), so the behavior is identical in every entry point.
package config

import (
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"

	platformconfig "github.com/transcandence/campusplusplus/platform/go/config"
)

const minInternalAPITokenBytes = 32

type Config struct {
	// Server and runtime
	// The environment, listen addresses and log verbosity.
	Env      string
	HTTPAddr string
	GRPCAddr string
	LogLevel string

	// Network trust
	TrustedProxies []string

	// CORS
	// Browser origins allowed to call this API cross-origin. Empty means
	// no cross-origin browser access (fail closed); same-origin traffic is
	// unaffected. Dev sets the Next.js dev server origin; prod must set
	// the frontend's real origin(s) if they differ from the API origin.
	CORSAllowedOrigins []string

	// Database
	DatabaseURL string
	DBMaxConns  int

	// Internal service authentication
	InternalAPIToken string
	InternalToken    string

	// JWT
	JWTPrivateKeyPath string
	JWTPublicKeyPath  string
	JWTIssuer         string
	JWTAudience       string
	JWTAccessTTL      time.Duration
	JWTRefreshTTL     time.Duration

	// Sessions and cookies
	CookieSecure           bool
	MaxActiveSessions      int
	SessionRetention       time.Duration
	SessionCleanupInterval time.Duration

	// SMTP
	SMTPHost        string
	SMTPPort        int
	SMTPRequireAuth bool
	SMTPUseTLS      bool
	SMTPUsername    string
	SMTPPassword    string
	SMTPFrom        string

	// Email verification
	AppVerifyEmailURL                string
	EmailVerificationTTL             time.Duration
	EmailVerificationResendCooldown  time.Duration
	EmailVerificationDailyCap        int
	EmailVerificationCleanupInterval time.Duration

	// Rate limiting
	RateLimitRegisterPerMin int
	RateLimitVerifyPerMin   int
	RateLimitResendPerMin   int
	RateLimitLoginPerMin    int
	RateLimitRefreshPerMin  int
}

func Load() (*Config, error) {
	return load(false)
}

func LoadServer() (*Config, error) {
	return load(true)
}

func load(requireEmailVerification bool) (*Config, error) {
	if err := platformconfig.LoadDotenv(); err != nil {
		return nil, err
	}

	c := &Config{
		// Server and runtime
		Env:      platformconfig.Getenv("ENV", "dev"),
		HTTPAddr: platformconfig.Getenv("HTTP_ADDR", ":8080"),
		GRPCAddr: platformconfig.Getenv("GRPC_ADDR", ":9090"),
		LogLevel: platformconfig.Getenv("LOG_LEVEL", "info"),

		// Database
		DatabaseURL: os.Getenv("DATABASE_URL"),
		DBMaxConns:  platformconfig.GetenvInt("DB_MAX_CONNS", 10),

		// JWT
		JWTPrivateKeyPath: platformconfig.Getenv("JWT_PRIVATE_KEY_PATH", "private.pem"),
		JWTPublicKeyPath:  platformconfig.Getenv("JWT_PUBLIC_KEY_PATH", "public.pem"),
		JWTIssuer:         platformconfig.Getenv("JWT_ISSUER", "campus-identity"),
		JWTAudience:       platformconfig.Getenv("JWT_AUDIENCE", "campus-api"),

		// Sessions and cookies
		CookieSecure:      platformconfig.GetenvBool("COOKIE_SECURE", true),
		MaxActiveSessions: platformconfig.GetenvInt("MAX_ACTIVE_SESSIONS", 10),

		// SMTP
		SMTPHost:        platformconfig.Getenv("SMTP_HOST", ""),
		SMTPPort:        platformconfig.GetenvInt("SMTP_PORT", 587),
		SMTPRequireAuth: platformconfig.GetenvBool("SMTP_REQUIRE_AUTH", false),
		SMTPUseTLS:      platformconfig.GetenvBool("SMTP_USE_TLS", true),
		SMTPUsername:    platformconfig.Getenv("SMTP_USERNAME", ""),
		SMTPFrom:        platformconfig.Getenv("SMTP_FROM", ""),

		// Email verification
		AppVerifyEmailURL:         platformconfig.Getenv("APP_VERIFY_EMAIL_URL", ""),
		EmailVerificationDailyCap: platformconfig.GetenvInt("EMAIL_VERIFICATION_DAILY_CAP", 5),

		// Rate limiting
		RateLimitRegisterPerMin: platformconfig.GetenvInt("RATE_LIMIT_REGISTER_PER_MIN", 5),
		RateLimitVerifyPerMin:   platformconfig.GetenvInt("RATE_LIMIT_VERIFY_PER_MIN", 10),
		RateLimitResendPerMin:   platformconfig.GetenvInt("RATE_LIMIT_RESEND_PER_MIN", 5),
		RateLimitLoginPerMin:    platformconfig.GetenvInt("RATE_LIMIT_LOGIN_PER_MIN", 10),
		RateLimitRefreshPerMin:  platformconfig.GetenvInt("RATE_LIMIT_REFRESH_PER_MIN", 30),
	}

	var err error

	// TRUSTED_PROXIES
	for _, p := range strings.Split(platformconfig.Getenv("TRUSTED_PROXIES", ""), ",") {
		if p = strings.TrimSpace(p); p != "" {
			c.TrustedProxies = append(c.TrustedProxies, p)
		}
	}

	// CORS_ALLOWED_ORIGINS
	for _, o := range strings.Split(platformconfig.Getenv("CORS_ALLOWED_ORIGINS", ""), ",") {
		if o = strings.TrimSpace(o); o != "" {
			c.CORSAllowedOrigins = append(c.CORSAllowedOrigins, o)
		}
	}

	// Secrets for service-to-service calls.
	if c.InternalAPIToken, err = platformconfig.GetenvSecret("INTERNAL_API_TOKEN"); err != nil {
		return nil, err
	}
	if c.InternalToken, err = platformconfig.GetenvSecret("INTERNAL_TOKEN"); err != nil {
		return nil, err
	}

	// JWT lifetimes
	if c.JWTAccessTTL, err = platformconfig.GetenvDuration("JWT_ACCESS_TTL", 10*time.Minute); err != nil {
		return nil, fmt.Errorf("JWT_ACCESS_TTL: %w", err)
	}
	if c.JWTRefreshTTL, err = platformconfig.GetenvDuration("JWT_REFRESH_TTL", 30*24*time.Hour); err != nil {
		return nil, fmt.Errorf("JWT_REFRESH_TTL: %w", err)
	}

	// Session cleanup
	if c.SessionRetention, err = platformconfig.GetenvDuration("SESSION_RETENTION", 30*24*time.Hour); err != nil {
		return nil, fmt.Errorf("SESSION_RETENTION: %w", err)
	}
	if c.SessionCleanupInterval, err = platformconfig.GetenvDuration("SESSION_CLEANUP_INTERVAL", time.Hour); err != nil {
		return nil, fmt.Errorf("SESSION_CLEANUP_INTERVAL: %w", err)
	}

	// SMTP password
	if c.SMTPPassword, err = platformconfig.GetenvSecret("SMTP_PASSWORD"); err != nil {
		return nil, err
	}

	// Email verification timings
	if c.EmailVerificationTTL, err = platformconfig.GetenvDuration("EMAIL_VERIFICATION_TTL", 24*time.Hour); err != nil {
		return nil, fmt.Errorf("EMAIL_VERIFICATION_TTL: %w", err)
	}
	if c.EmailVerificationResendCooldown, err = platformconfig.GetenvDuration("EMAIL_VERIFICATION_RESEND_COOLDOWN", 60*time.Second); err != nil {
		return nil, fmt.Errorf("EMAIL_VERIFICATION_RESEND_COOLDOWN: %w", err)
	}
	if c.EmailVerificationCleanupInterval, err = platformconfig.GetenvDuration("EMAIL_VERIFICATION_CLEANUP_INTERVAL", time.Hour); err != nil {
		return nil, fmt.Errorf("EMAIL_VERIFICATION_CLEANUP_INTERVAL: %w", err)
	}

	// Validation: always enforced

	// Database
	if c.DatabaseURL == "" {
		return nil, fmt.Errorf("DATABASE_URL is required")
	}

	// Internal API token
	if c.InternalAPIToken == "" {
		return nil, fmt.Errorf("INTERNAL_API_TOKEN_PATH (or INTERNAL_API_TOKEN) is required")
	}
	if len(c.InternalAPIToken) < minInternalAPITokenBytes {
		return nil, fmt.Errorf("internal API token must be at least %d bytes (got %d)", minInternalAPITokenBytes, len(c.InternalAPIToken))
	}

	// Sessions
	if c.MaxActiveSessions < 1 {
		return nil, fmt.Errorf("MAX_ACTIVE_SESSIONS must be at least 1")
	}
	if c.SessionRetention <= 0 {
		return nil, fmt.Errorf("SESSION_RETENTION must be positive")
	}
	if c.SessionCleanupInterval <= 0 {
		return nil, fmt.Errorf("SESSION_CLEANUP_INTERVAL must be positive")
	}

	// Validation: only when email verification is required
	if requireEmailVerification {
		// Network trust
		if len(c.TrustedProxies) == 0 {
			return nil, fmt.Errorf("TRUSTED_PROXIES is required (set to the gateway's real network address)")
		}

		// SMTP
		if c.SMTPHost == "" {
			return nil, fmt.Errorf("SMTP_HOST is required")
		}
		if c.SMTPPort <= 0 || c.SMTPPort > 65535 {
			return nil, fmt.Errorf("SMTP_PORT must be a valid port")
		}
		if c.Env == "prod" && !c.SMTPUseTLS {
			return nil, fmt.Errorf("SMTP_USE_TLS must be true in prod")
		}
		// Credentials are mandatory in prod or when auth is explicitly required.
		if c.Env == "prod" || c.SMTPRequireAuth {
			if c.SMTPUsername == "" {
				return nil, fmt.Errorf("SMTP_USERNAME is required")
			}
			if c.SMTPPassword == "" {
				return nil, fmt.Errorf("SMTP_PASSWORD (or SMTP_PASSWORD_PATH) is required")
			}
		}
		if c.SMTPFrom == "" {
			return nil, fmt.Errorf("SMTP_FROM is required")
		}

		// Email verification
		if c.AppVerifyEmailURL == "" {
			return nil, fmt.Errorf("APP_VERIFY_EMAIL_URL is required")
		}
		parsedVerifyURL, err := url.Parse(c.AppVerifyEmailURL)
		if err != nil || !parsedVerifyURL.IsAbs() || parsedVerifyURL.Scheme == "" || parsedVerifyURL.Host == "" {
			return nil, fmt.Errorf("APP_VERIFY_EMAIL_URL must be an absolute URL")
		}
		if c.EmailVerificationTTL <= 0 {
			return nil, fmt.Errorf("EMAIL_VERIFICATION_TTL must be positive")
		}
		if c.EmailVerificationResendCooldown <= 0 {
			return nil, fmt.Errorf("EMAIL_VERIFICATION_RESEND_COOLDOWN must be positive")
		}
		if c.EmailVerificationCleanupInterval <= 0 {
			return nil, fmt.Errorf("EMAIL_VERIFICATION_CLEANUP_INTERVAL must be positive")
		}
		if c.EmailVerificationDailyCap < 1 {
			return nil, fmt.Errorf("EMAIL_VERIFICATION_DAILY_CAP must be at least 1")
		}

		// Rate limiting
		if c.RateLimitRegisterPerMin < 1 || c.RateLimitVerifyPerMin < 1 || c.RateLimitResendPerMin < 1 ||
			c.RateLimitLoginPerMin < 1 || c.RateLimitRefreshPerMin < 1 {
			return nil, fmt.Errorf("rate limits must be at least 1")
		}
	}

	return c, nil
}
