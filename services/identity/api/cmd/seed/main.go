// Command seed populates the identity database with predictable dev data.
// Safe to run repeatedly (idempotent).
// Refused when ENV=prod: seeds are dev-only; production users and partner
// companies come from the admin API and cmd/partner-company.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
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

// seedGender alternates male/female so both residence policies are exercised.
func seedGender(i int) string {
	if i%2 == 0 {
		return "female"
	}
	return "male"
}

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

	if cfg.Env == "prod" {
		return fmt.Errorf("seed is refused when ENV=prod (seeds are dev-only)")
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
			Affiliation: "um6p", Role: "admin", Gender: "male",
			Password: "Admin@123456",
		},
		{
			FirstName: "Housing", LastName: "Manager",
			Email: "manager@campus.ma", Phone: "+212600000004",
			Affiliation: "um6p", Role: "worker",
			WorkerRole: strPtr("housing_manager"), Gender: "female",
			Password: "Manager@123456",
		},
		{
			FirstName: "Housekeeper", LastName: "Supervisor",
			Email: "supervisor@campus.ma", Phone: "+212600000005",
			Affiliation: "um6p", Role: "worker",
			WorkerRole: strPtr("housekeeper_supervisor"), Gender: "female",
			Password: "Supervisor@123456",
		},
		{
			FirstName: "Ahmed", LastName: "Sefrioui",
			Email: "housing@campus.ma", Phone: "+212600000006",
			Affiliation: "um6p", Role: "worker",
			WorkerRole: strPtr("housing_operator"), Gender: "male",
			Password: "housing@123456",
		},
	}

	log.Println("Seeding named identity users...")
	var partnerWorkerID int64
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
		if u.Email == "worker@campus.ma" {
			partnerWorkerID = id
		}
	}

	// 3. Seed predictable partner companies, keys, and the demo roster.
	// pgcrypto.digest is used only by this seed; the service stores and compares hashes.
	if _, err := tx.Exec(ctx, `CREATE EXTENSION IF NOT EXISTS pgcrypto`); err != nil {
		return fmt.Errorf("ensuring pgcrypto: %w", err)
	}

	var partnerCompanyID int64
	if err := tx.QueryRow(ctx, `
		SELECT id FROM partner_companies WHERE name = 'Demo Cleaning Co'
	`).Scan(&partnerCompanyID); err == pgx.ErrNoRows {
		if err := tx.QueryRow(ctx, `
			INSERT INTO partner_companies (name, campus_id, status)
			VALUES ('Demo Cleaning Co', $1, 'active')
			RETURNING id
		`, campusID).Scan(&partnerCompanyID); err != nil {
			return fmt.Errorf("inserting demo partner company: %w", err)
		}
	} else if err != nil {
		return fmt.Errorf("looking up demo partner company: %w", err)
	} else {
		if _, err := tx.Exec(ctx, `
			UPDATE partner_companies SET campus_id = $1, status = 'active'
			WHERE id = $2
		`, campusID, partnerCompanyID); err != nil {
			return fmt.Errorf("updating demo partner company: %w", err)
		}
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO partner_api_keys (company_id, key_hash, label)
		VALUES ($1, digest('demo-partner-key', 'sha256'), 'demo-partner-key')
		ON CONFLICT (key_hash) DO UPDATE SET
			company_id = EXCLUDED.company_id,
			revoked_at = NULL,
			label = EXCLUDED.label
	`, partnerCompanyID); err != nil {
		return fmt.Errorf("upserting demo partner key: %w", err)
	}

	if partnerWorkerID == 0 {
		return fmt.Errorf("demo partner operator was not seeded")
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO partner_operators (user_id, company_id, offboarded_at)
		VALUES ($1, $2, NULL)
		ON CONFLICT (user_id) DO UPDATE SET
			company_id = EXCLUDED.company_id,
			offboarded_at = NULL
	`, partnerWorkerID, partnerCompanyID); err != nil {
		return fmt.Errorf("upserting demo partner roster: %w", err)
	}

	log.Printf("✔ partner company %d: Demo Cleaning Co, key: demo-partner-key, operator_id: %d",
		partnerCompanyID, partnerWorkerID)

	// 4. Seed a second company/key to make cross-tenant shift isolation explicit.
	var otherCompanyID int64
	if err := tx.QueryRow(ctx, `
		SELECT id FROM partner_companies WHERE name = 'Other Cleaning Co'
	`).Scan(&otherCompanyID); err == pgx.ErrNoRows {
		if err := tx.QueryRow(ctx, `
			INSERT INTO partner_companies (name, campus_id, status)
			VALUES ('Other Cleaning Co', $1, 'active')
			RETURNING id
		`, campusID).Scan(&otherCompanyID); err != nil {
			return fmt.Errorf("inserting other partner company: %w", err)
		}
	} else if err != nil {
		return fmt.Errorf("looking up other partner company: %w", err)
	} else {
		if _, err := tx.Exec(ctx, `
			UPDATE partner_companies SET campus_id = $1, status = 'active'
			WHERE id = $2
		`, campusID, otherCompanyID); err != nil {
			return fmt.Errorf("updating other partner company: %w", err)
		}
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO partner_api_keys (company_id, key_hash, label)
		VALUES ($1, digest('other-partner-key', 'sha256'), 'other-partner-key')
		ON CONFLICT (key_hash) DO UPDATE SET
			company_id = EXCLUDED.company_id,
			revoked_at = NULL,
			label = EXCLUDED.label
	`, otherCompanyID); err != nil {
		return fmt.Errorf("upserting other partner key: %w", err)
	}

	// 5. Bulk dev students. SEED_STUDENT_COUNT overrides the default.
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
				Gender:      seedGender(i),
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
				Gender:      seedGender(i),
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
