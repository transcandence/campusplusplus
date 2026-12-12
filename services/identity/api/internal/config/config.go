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
	"strconv"
	"strings"
	"time"

	platformconfig "github.com/transcandence/campusplusplus/platform/go/config"
)

const minInternalAPITokenBytes = 32

type Config struct {
	HTTPAddr               string
	Env                    string
	DatabaseURL            string
	DBMaxConns             int
	JWTPrivateKeyPath      string
	JWTPublicKeyPath       string
	JWTAccessTTL           time.Duration
	JWTRefreshTTL          time.Duration
	CookieSecure           bool
	JWTIssuer              string
	JWTAudience            string
	InternalAPIToken       string
	RateLimitLoginPerMin   int
	MaxActiveSessions      int
	GRPCAddr               string
	InternalToken          string
	SessionRetention       time.Duration
	SessionCleanupInterval time.Duration
	LogLevel               string

	// Email verification (always on)
	SMTPHost                         string
	SMTPPort                         int
	SMTPUsername                     string
	SMTPPassword                     string
	SMTPFrom                         string
	AppVerifyEmailURL                string
	EmailVerificationTTL             time.Duration
	EmailVerificationCleanupInterval time.Duration
	EmailVerificationResendCooldown  time.Duration
	EmailVerificationDailyCap        int

	RateLimitRegisterPerMin int
	RateLimitVerifyPerMin   int
	RateLimitResendPerMin   int
	TrustedProxies          []string
}

func getenvBool(key string, fallback bool) bool {
	value := platformconfig.Getenv(key, "")

	if value == "" {
		return fallback
	}

	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return fallback
	}

	return parsed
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
		HTTPAddr:                  platformconfig.Getenv("HTTP_ADDR", ":8080"),
		Env:                       platformconfig.Getenv("ENV", "dev"),
		DatabaseURL:               os.Getenv("DATABASE_URL"),
		DBMaxConns:                platformconfig.GetenvInt("DB_MAX_CONNS", 10),
		JWTPrivateKeyPath:         platformconfig.Getenv("JWT_PRIVATE_KEY_PATH", "private.pem"),
		JWTPublicKeyPath:          platformconfig.Getenv("JWT_PUBLIC_KEY_PATH", "public.pem"),
		JWTIssuer:                 platformconfig.Getenv("JWT_ISSUER", "campus-identity"),
		GRPCAddr:                  platformconfig.Getenv("GRPC_ADDR", ":9090"),
		JWTAudience:               platformconfig.Getenv("JWT_AUDIENCE", "campus-api"),
		LogLevel:                  platformconfig.Getenv("LOG_LEVEL", "info"),
		CookieSecure:              getenvBool("COOKIE_SECURE", true),
		SMTPHost:                  platformconfig.Getenv("SMTP_HOST", ""),
		SMTPPort:                  platformconfig.GetenvInt("SMTP_PORT", 587),
		SMTPUsername:              platformconfig.Getenv("SMTP_USERNAME", ""),
		SMTPFrom:                  platformconfig.Getenv("SMTP_FROM", ""),
		AppVerifyEmailURL:         platformconfig.Getenv("APP_VERIFY_EMAIL_URL", ""),
		EmailVerificationDailyCap: platformconfig.GetenvInt("EMAIL_VERIFICATION_DAILY_CAP", 5),
		RateLimitRegisterPerMin:   platformconfig.GetenvInt("RATE_LIMIT_REGISTER_PER_MIN", 5),
		RateLimitVerifyPerMin:     platformconfig.GetenvInt("RATE_LIMIT_VERIFY_PER_MIN", 10),
		RateLimitResendPerMin:     platformconfig.GetenvInt("RATE_LIMIT_RESEND_PER_MIN", 5),
	}

	var err error
	if c.JWTAccessTTL, err = platformconfig.GetenvDuration("JWT_ACCESS_TTL", 10*time.Minute); err != nil {
		return nil, fmt.Errorf("JWT_ACCESS_TTL: %w", err)
	}
	if c.JWTRefreshTTL, err = platformconfig.GetenvDuration("JWT_REFRESH_TTL", 30*24*time.Hour); err != nil {
		return nil, fmt.Errorf("JWT_REFRESH_TTL: %w", err)
	}
	c.RateLimitLoginPerMin = platformconfig.GetenvInt("RATE_LIMIT_LOGIN_PER_MIN", 10)
	c.MaxActiveSessions = platformconfig.GetenvInt("MAX_ACTIVE_SESSIONS", 10)
	if c.SessionRetention, err = platformconfig.GetenvDuration("SESSION_RETENTION", 30*24*time.Hour); err != nil {
		return nil, fmt.Errorf("SESSION_RETENTION: %w", err)
	}
	if c.SessionCleanupInterval, err = platformconfig.GetenvDuration("SESSION_CLEANUP_INTERVAL", time.Hour); err != nil {
		return nil, fmt.Errorf("SESSION_CLEANUP_INTERVAL: %w", err)
	}

	// Required fields.
	if c.InternalAPIToken, err = platformconfig.GetenvSecret("INTERNAL_API_TOKEN"); err != nil {
		return nil, err
	}
	if c.DatabaseURL == "" {
		return nil, fmt.Errorf("DATABASE_URL is required")
	}
	if c.InternalAPIToken == "" {
		return nil, fmt.Errorf("INTERNAL_API_TOKEN_PATH (or INTERNAL_API_TOKEN) is required")
	}
	if len(c.InternalAPIToken) < minInternalAPITokenBytes {
		return nil, fmt.Errorf("internal API token must be at least %d bytes (got %d)", minInternalAPITokenBytes, len(c.InternalAPIToken))
	}
	if c.MaxActiveSessions < 1 {
		return nil, fmt.Errorf("MAX_ACTIVE_SESSIONS must be at least 1")
	}
	if c.SessionRetention <= 0 {
		return nil, fmt.Errorf("SESSION_RETENTION must be positive")
	}
	if c.SessionCleanupInterval <= 0 {
		return nil, fmt.Errorf("SESSION_CLEANUP_INTERVAL must be positive")
	}
	if c.InternalToken, err = platformconfig.GetenvSecret("INTERNAL_TOKEN"); err != nil {
		return nil, err
	}

	if c.EmailVerificationTTL, err = platformconfig.GetenvDuration("EMAIL_VERIFICATION_TTL", 24*time.Hour); err != nil {
		return nil, fmt.Errorf("EMAIL_VERIFICATION_TTL: %w", err)
	}
	if c.EmailVerificationCleanupInterval, err = platformconfig.GetenvDuration("EMAIL_VERIFICATION_CLEANUP_INTERVAL", time.Hour); err != nil {
		return nil, fmt.Errorf("EMAIL_VERIFICATION_CLEANUP_INTERVAL: %w", err)
	}
	if c.EmailVerificationResendCooldown, err = platformconfig.GetenvDuration("EMAIL_VERIFICATION_RESEND_COOLDOWN", 60*time.Second); err != nil {
		return nil, fmt.Errorf("EMAIL_VERIFICATION_RESEND_COOLDOWN: %w", err)
	}

	smtpPassword, err := platformconfig.GetenvSecret("SMTP_PASSWORD")
	if err != nil {
		return nil, err
	}
	c.SMTPPassword = smtpPassword

	rawTrustedProxies := platformconfig.Getenv("TRUSTED_PROXIES", "")
	for _, p := range strings.Split(rawTrustedProxies, ",") {
		p = strings.TrimSpace(p)
		if p != "" {
			c.TrustedProxies = append(c.TrustedProxies, p)
		}
	}

	if requireEmailVerification {
		if c.SMTPHost == "" {
			return nil, fmt.Errorf("SMTP_HOST is required")
		}
		if c.SMTPPort <= 0 || c.SMTPPort > 65535 {
			return nil, fmt.Errorf("SMTP_PORT must be a valid port")
		}
		if c.SMTPUsername == "" {
			return nil, fmt.Errorf("SMTP_USERNAME is required")
		}
		if c.SMTPPassword == "" {
			return nil, fmt.Errorf("SMTP_PASSWORD (or SMTP_PASSWORD_PATH) is required")
		}
		if c.SMTPFrom == "" {
			return nil, fmt.Errorf("SMTP_FROM is required")
		}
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
		if c.EmailVerificationCleanupInterval <= 0 {
			return nil, fmt.Errorf("EMAIL_VERIFICATION_CLEANUP_INTERVAL must be positive")
		}
		if c.EmailVerificationResendCooldown <= 0 {
			return nil, fmt.Errorf("EMAIL_VERIFICATION_RESEND_COOLDOWN must be positive")
		}
		if c.EmailVerificationDailyCap < 1 {
			return nil, fmt.Errorf("EMAIL_VERIFICATION_DAILY_CAP must be at least 1")
		}
		if c.RateLimitRegisterPerMin < 1 || c.RateLimitVerifyPerMin < 1 || c.RateLimitResendPerMin < 1 {
			return nil, fmt.Errorf("rate limits must be at least 1")
		}
		if len(c.TrustedProxies) == 0 {
			return nil, fmt.Errorf("TRUSTED_PROXIES is required (set to the gateway's real network address)")
		}
	}

	return c, nil
}
