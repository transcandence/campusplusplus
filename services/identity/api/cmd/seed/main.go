// Command seed populates the identity database with predictable dev data.
// Safe to run repeatedly (idempotent).
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/transcandence/campusplusplus/platform/go/auth"
	"github.com/transcandence/campusplusplus/services/identity/api/internal/config"
)

type seedUser struct {
	FirstName   string
	LastName    string
	Email       string
	Phone       string
	Affiliation string
	Role        string
	WorkerRole  *string
	Gender      string
	Password    string
}

func strPtr(s string) *string { return &s }

func envInt(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "seed error: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("connecting to database: %w", err)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		return fmt.Errorf("pinging database: %w", err)
	}

	// 1. Resolve default campus ID (rabat)
	var campusID int64
	err = pool.QueryRow(ctx, "SELECT id FROM campuses WHERE code = 'rabat'").Scan(&campusID)
	if err != nil {
		return fmt.Errorf("resolving rabat campus id: %w", err)
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin seed tx: %w", err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	const upsertUserQuery = `
		INSERT INTO users (
			first_name, last_name, email, phone_number,
			affiliation, role, worker_role, gender, password_hash,
			status, campus_id
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, 'active', $10)
		ON CONFLICT (email) DO UPDATE SET
			first_name    = EXCLUDED.first_name,
			last_name     = EXCLUDED.last_name,
			phone_number  = EXCLUDED.phone_number,
			affiliation   = EXCLUDED.affiliation,
			role          = EXCLUDED.role,
			worker_role   = EXCLUDED.worker_role,
			gender        = EXCLUDED.gender,
			password_hash = EXCLUDED.password_hash,
			status        = 'active',
			campus_id     = EXCLUDED.campus_id,
			updated_at    = now()
		RETURNING id;
	`

	upsert := func(u seedUser, hash string) (int64, error) {
		var id int64
		err := tx.QueryRow(ctx, upsertUserQuery,
			u.FirstName,
			u.LastName,
			u.Email,
			u.Phone,
			u.Affiliation,
			u.Role,
			u.WorkerRole,
			u.Gender,
			hash,
			campusID,
		).Scan(&id)
		return id, err
	}

	// 2. Named users used by the identity and housing manuals/tests.
	// Phone numbers live in the +2126000000xx range; generated students use
	// +2127000000xx so the two sets can never collide on the unique phone.
	namedUsers := []seedUser{
		{
			FirstName: "Sara", LastName: "Benali",
			Email: "sara.benali@campus.ma", Phone: "+212600000001",
			Affiliation: "1337", Role: "student", Gender: "female",
			Password: "Sara@benali1234",
		},
		{
			FirstName: "Karim", LastName: "Alami",
			Email: "worker@campus.ma", Phone: "+212600000002",
			Affiliation: "um6p", Role: "worker",
			WorkerRole: strPtr("housekeeper_operator"), Gender: "male",
			Password: "Worker@123456",
		},
		{
			FirstName: "Admin", LastName: "System",
			Email: "admin@campus.ma", Phone: "+212600000003",
			Affiliation: "um6p", Role: "admin", Gender: "other",
			Password: "Admin@123456",
		},
		{
			FirstName: "Housing", LastName: "Manager",
			Email: "manager@campus.ma", Phone: "+212600000004",
			Affiliation: "um6p", Role: "worker",
			WorkerRole: strPtr("housing_manager"), Gender: "other",
			Password: "Manager@123456",
		},
		{
			FirstName: "Housekeeper", LastName: "Supervisor",
			Email: "supervisor@campus.ma", Phone: "+212600000005",
			Affiliation: "um6p", Role: "worker",
			WorkerRole: strPtr("housekeeper_supervisor"), Gender: "other",
			Password: "Supervisor@123456",
		},
		{
			FirstName: "Ahmed", LastName: "Sefrioui",
			Email: "housing@campus.ma", Phone: "+212600000006",
			Affiliation: "um6p", Role: "worker",
			WorkerRole: strPtr("housing_operator"), Gender: "other",
			Password: "housing@123456",
		},
	}

	log.Println("Seeding named identity users...")
	for _, u := range namedUsers {
		hash, err := auth.HashPassword(u.Password)
		if err != nil {
			return fmt.Errorf("hashing password for %s: %w", u.Email, err)
		}
		id, err := upsert(u, hash)
		if err != nil {
			return fmt.Errorf("upserting user %s: %w", u.Email, err)
		}
		wr := "-"
		if u.WorkerRole != nil {
			wr = *u.WorkerRole
		}
		log.Printf("✔ [%s] %s (id: %d, worker_role: %s, password: %s)",
			u.Role, u.Email, id, wr, u.Password)
	}

	// 3. Bulk dev students. SEED_STUDENT_COUNT overrides the default.
	// They all share the same password, so one bcrypt hash is enough: hashing
	// 1000 times would exceed any reasonable seed timeout.
	studentCount := envInt("SEED_STUDENT_COUNT", 1000)
	if studentCount < 0 {
		studentCount = 0
	}

	if studentCount > 0 {
		studentHash, err := auth.HashPassword("Student@123456")
		if err != nil {
			return fmt.Errorf("hashing student password: %w", err)
		}

		log.Printf("Seeding %d students...", studentCount)
		for i := 1; i <= studentCount; i++ {
			u := seedUser{
				FirstName:   fmt.Sprintf("student%d", i),
				LastName:    fmt.Sprintf("student%d", i),
				Email:       fmt.Sprintf("student%d@campus.ma", i),
				Phone:       fmt.Sprintf("+212700%06d", i),
				Affiliation: "1337",
				Role:        "student",
				Gender:      "other",
				Password:    "Student@123456",
			}
			if _, err := upsert(u, studentHash); err != nil {
				return fmt.Errorf("upserting user %s: %w", u.Email, err)
			}
			if i%100 == 0 {
				log.Printf("  ... %d/%d students", i, studentCount)
			}
		}
	}

	// 4. Bulk dev housekeeper operators. SEED_OPERATOR_COUNT overrides the
	// default (113 = the scheduler's N_MAX). One shared hash: hashing 113 times
	// would slow the seed for no benefit. Phones use the +212710 range so they
	// never collide with named (+212600) or student (+212700) numbers.
	operatorCount := envInt("SEED_OPERATOR_COUNT", 113)
	if operatorCount < 0 {
		operatorCount = 0
	}

	if operatorCount > 0 {
		operatorHash, err := auth.HashPassword("Operator@123456")
		if err != nil {
			return fmt.Errorf("hashing operator password: %w", err)
		}

		log.Printf("Seeding %d housekeeper operators...", operatorCount)
		for i := 1; i <= operatorCount; i++ {
			u := seedUser{
				FirstName:   fmt.Sprintf("operator%d", i),
				LastName:    fmt.Sprintf("operator%d", i),
				Email:       fmt.Sprintf("operator%d@campus.ma", i),
				Phone:       fmt.Sprintf("+212710%06d", i),
				Affiliation: "um6p",
				Role:        "worker",
				WorkerRole:  strPtr("housekeeper_operator"),
				Gender:      "other",
				Password:    "Operator@123456",
			}
			if _, err := upsert(u, operatorHash); err != nil {
				return fmt.Errorf("upserting operator %s: %w", u.Email, err)
			}
			if i%50 == 0 {
				log.Printf("  ... %d/%d operators", i, operatorCount)
			}
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit seed tx: %w", err)
	}

	log.Printf("Seeding completed: %d named users, %d students, %d operators.",
		len(namedUsers), studentCount, operatorCount)
	return nil
}
