// Package config loads and validates the housing service's runtime
// configuration from the environment.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	platformconfig "github.com/transcandence/campusplusplus/platform/go/config"
)

// Default booking window (Africa/Casablanca local time), in minutes since
// midnight, and the default timezone.
const (
	defaultBookingStartMinutes = 20 * 60    // 20:00
	defaultBookingEndMinutes   = 23*60 + 59 // 23:59, inclusive
	defaultTimezone            = "Africa/Casablanca"
)

// Config holds the housing service's runtime settings.
type Config struct {
	// Server and runtime
	// Environment, listen address, log verbosity and the local timezone
	// used for the scheduler and booking dates.
	Env      string
	HTTPAddr string
	LogLevel string
	Timezone string

	// Database
	// Connection string, pool limit and the directory of migration files.
	DatabaseURL   string
	DBMaxConns    int
	MigrationsDir string

	// Identity service
	// How this service reaches the identity service over gRPC and
	// authenticates to it, plus the public key used to verify its JWTs.
	IdentityGRPCAddr string
	IdentityTimeout  time.Duration
	InternalToken    string
	JWTPublicKeyPath string

	// CORS
	// Browser origins allowed to call this API cross-origin. Empty means
	// no cross-origin browser access (fail closed); same-origin traffic is
	// unaffected. Dev sets the Next.js dev server origin; prod must set
	// the frontend's real origin(s) if they differ from the API origin.
	CORSAllowedOrigins []string

	// Scheduler
	// Turns the background scheduler on or off.
	SchedulerEnabled bool

	// Booking window
	// Hours during which booking is open. The minutes fields are parsed
	// from the HH:MM strings. BookingWindowWarning is set when the window
	// is invalid and defaults were used instead (only allowed while the
	// scheduler is disabled).
	BookingWindowStart   string
	BookingWindowEnd     string
	BookingStartMinutes  int
	BookingEndMinutes    int
	BookingWindowWarning string

	// Booking date
	// BookingDateOffsetDays shifts the booking target date relative to
	// today (local TIMEZONE): 1 = production (bookings are for tomorrow),
	// 0 = demo same-day booking. Same-day booking is refused in prod.
	BookingDateOffsetDays int
}

// Load reads the configuration from the environment and validates it.
func Load() (*Config, error) {
	// Load .env first so the lookups below can see its values.
	if err := platformconfig.LoadDotenv(); err != nil {
		return nil, err
	}

	// Plain values: these lookups return no error here.
	c := &Config{
		// Server and runtime
		Env:      platformconfig.Getenv("ENV", "dev"),
		HTTPAddr: platformconfig.Getenv("HTTP_ADDR", ":8080"),
		LogLevel: platformconfig.Getenv("LOG_LEVEL", "info"),
		Timezone: platformconfig.Getenv("TIMEZONE", defaultTimezone),

		// Database
		DatabaseURL:   os.Getenv("DATABASE_URL"),
		DBMaxConns:    platformconfig.GetenvInt("DB_MAX_CONNS", 10),
		MigrationsDir: platformconfig.Getenv("MIGRATIONS_DIR", "migrations"),

		// Identity service
		IdentityGRPCAddr: platformconfig.Getenv("IDENTITY_GRPC_ADDR", ":9090"),
		JWTPublicKeyPath: platformconfig.Getenv("JWT_PUBLIC_KEY_PATH", "public.pem"),
	}

	// CORS_ALLOWED_ORIGINS
	for _, o := range strings.Split(platformconfig.Getenv("CORS_ALLOWED_ORIGINS", ""), ",") {
		if o = strings.TrimSpace(o); o != "" {
			c.CORSAllowedOrigins = append(c.CORSAllowedOrigins, o)
		}
	}

	var err error

	// Database
	if c.DatabaseURL == "" {
		return nil, fmt.Errorf("DATABASE_URL is required")
	}

	// Identity service
	// Call timeout and the shared secret used to talk to it.
	if c.IdentityTimeout, err = platformconfig.GetenvDuration("IDENTITY_GRPC_TIMEOUT", 2*time.Second); err != nil {
		return nil, fmt.Errorf("IDENTITY_GRPC_TIMEOUT: %w", err)
	}
	if c.InternalToken, err = platformconfig.GetenvSecret("INTERNAL_TOKEN"); err != nil {
		return nil, err
	}

	// Scheduler
	// Optional; stays disabled unless SCHEDULER_ENABLED is set.
	if raw := strings.TrimSpace(platformconfig.Getenv("SCHEDULER_ENABLED", "")); raw != "" {
		enabled, err := strconv.ParseBool(raw)
		if err != nil {
			return nil, fmt.Errorf("SCHEDULER_ENABLED=%q: must be true or false: %w", raw, err)
		}
		c.SchedulerEnabled = enabled
	}

	// Booking window
	// An invalid window is fatal when the scheduler is enabled. Otherwise
	// fall back to the defaults and record a warning.
	c.BookingWindowStart = platformconfig.Getenv("BOOKING_WINDOW_START", "20:00")
	c.BookingWindowEnd = platformconfig.Getenv("BOOKING_WINDOW_END", "23:59")
	startMinutes, endMinutes, windowErr := parseBookingWindow(c.BookingWindowStart, c.BookingWindowEnd)
	if windowErr != nil {
		if c.SchedulerEnabled {
			return nil, windowErr
		}
		c.BookingWindowWarning = fmt.Sprintf(
			"invalid booking window (%v); using defaults 20:00-23:59", windowErr)
		startMinutes, endMinutes = defaultBookingStartMinutes, defaultBookingEndMinutes
	}
	c.BookingStartMinutes = startMinutes
	c.BookingEndMinutes = endMinutes

	// Booking date
	// Same-day booking (offset 0) is a demo mode and is refused in prod.
	offset, offsetErr := parseBookingDateOffset()
	if offsetErr != nil {
		return nil, offsetErr
	}
	if c.Env == "prod" && offset == 0 {
		return nil, fmt.Errorf("BOOKING_DATE_OFFSET_DAYS=0 (demo same-day booking) is refused when ENV=prod")
	}
	c.BookingDateOffsetDays = offset

	return c, nil
}

func parseBookingDateOffset() (int, error) {
	raw := strings.TrimSpace(os.Getenv("BOOKING_DATE_OFFSET_DAYS"))
	if raw == "" {
		return 1, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 || n > 7 {
		return 0, fmt.Errorf("BOOKING_DATE_OFFSET_DAYS=%q: must be an integer between 0 and 7", raw)
	}
	return n, nil
}

func parseBookingWindow(start, end string) (startMinutes, endMinutes int, err error) {
	startMinutes, err = parseHHMM("BOOKING_WINDOW_START", start)
	if err != nil {
		return 0, 0, err
	}
	endMinutes, err = parseHHMM("BOOKING_WINDOW_END", end)
	if err != nil {
		return 0, 0, err
	}
	if startMinutes >= endMinutes {
		return 0, 0, fmt.Errorf(
			"BOOKING_WINDOW_START=%q must be before BOOKING_WINDOW_END=%q (same-day window only)",
			start, end)
	}
	return startMinutes, endMinutes, nil
}

func parseHHMM(name, value string) (int, error) {
	parts := strings.Split(strings.TrimSpace(value), ":")
	if len(parts) != 2 || len(parts[0]) != 2 || len(parts[1]) != 2 {
		return 0, fmt.Errorf("%s=%q: must be HH:MM (e.g. 20:00)", name, value)
	}
	hour, err := strconv.Atoi(parts[0])
	if err != nil || hour < 0 || hour > 23 {
		return 0, fmt.Errorf("%s=%q: hour must be 00-23", name, value)
	}
	minute, err := strconv.Atoi(parts[1])
	if err != nil || minute < 0 || minute > 59 {
		return 0, fmt.Errorf("%s=%q: minute must be 00-59", name, value)
	}
	return hour*60 + minute, nil
}
