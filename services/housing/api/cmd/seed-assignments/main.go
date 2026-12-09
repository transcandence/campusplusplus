// Command seed-assignments links the seeded housekeeper operators to
// residences. It is a development convenience: in production the operator
// provisioning API (create/delete operator) creates these assignments.
//
// It reads the operator ids from the identity database (IDENTITY_DATABASE_URL)
// and the residences from the housing database (DATABASE_URL), then distributes
// the operators proportionally to each residence's workload (living units +
// common areas), using the same alpha rule as the scheduler.
//
// Safe to run repeatedly: it upserts by user_id.
package main

import (
	"context"
	"fmt"
	"os"
	"sort"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	platformconfig "github.com/transcandence/campusplusplus/platform/go/config"
	"github.com/transcandence/campusplusplus/services/housing/api/internal/scheduler"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "seed-assignments error: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	if err := platformconfig.LoadDotenv(); err != nil {
		return fmt.Errorf("loading dotenv: %w", err)
	}
	housingURL := os.Getenv("DATABASE_URL")
	identityURL := os.Getenv("IDENTITY_DATABASE_URL")
	if housingURL == "" {
		return fmt.Errorf("DATABASE_URL is required")
	}
	if identityURL == "" {
		return fmt.Errorf("IDENTITY_DATABASE_URL is required")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	housing, err := pgxpool.New(ctx, housingURL)
	if err != nil {
		return fmt.Errorf("connecting housing: %w", err)
	}
	defer housing.Close()

	identity, err := pgxpool.New(ctx, identityURL)
	if err != nil {
		return fmt.Errorf("connecting identity: %w", err)
	}
	defer identity.Close()

	operators, err := loadOperators(ctx, identity)
	if err != nil {
		return err
	}
	if len(operators) == 0 {
		return fmt.Errorf("no active housekeeper_operator found in identity")
	}

	campusID, err := campusID(ctx, housing)
	if err != nil {
		return err
	}

	due, common, order, err := loadWorkload(ctx, housing, campusID)
	if err != nil {
		return err
	}

	alloc := scheduler.AllocateAlpha(due, common, len(operators))

	// Distribute the operators, residence by residence, in id order.
	assigned := 0
	opIndex := 0
	for _, resID := range order {
		want := alloc[resID]
		if want > len(operators)-opIndex {
			want = len(operators) - opIndex
		}
		for i := 0; i < want; i++ {
			if err := upsertAssignment(ctx, housing, operators[opIndex], resID); err != nil {
				return err
			}
			opIndex++
			assigned++
		}
	}

	fmt.Printf("Assigned %d/%d operators across %d residences.\n", assigned, len(operators), len(order))
	return nil
}

func loadOperators(ctx context.Context, pool *pgxpool.Pool) ([]int64, error) {
	const q = `
		SELECT id FROM users
		WHERE role = 'worker'
		  AND worker_role = 'housekeeper_operator'
		  AND status = 'active'
		ORDER BY id`
	rows, err := pool.Query(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("load operators: %w", err)
	}
	defer rows.Close()

	ids := make([]int64, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan operator: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func campusID(ctx context.Context, pool *pgxpool.Pool) (int64, error) {
	code := os.Getenv("SEED_CAMPUS_CODE")
	if code == "" {
		code = "rabat"
	}
	var id int64
	if err := pool.QueryRow(ctx, `SELECT id FROM campuses WHERE code = $1`, code).Scan(&id); err != nil {
		return 0, fmt.Errorf("resolve campus %q: %w", code, err)
	}
	return id, nil
}

// loadWorkload returns, per residence, the living minutes (as backlog) and the
// common minutes, plus the residence ids sorted.
func loadWorkload(ctx context.Context, pool *pgxpool.Pool, campusID int64) (map[int64]int, map[int64]int, []int64, error) {
	const q = `
		SELECT b.residence_id, du.unit_type::text, count(*)
		FROM dorm_units du
		JOIN floors fl    ON fl.id = du.floor_id
		JOIN buildings b  ON b.id = fl.building_id
		JOIN residences r ON r.id = b.residence_id
		WHERE r.campus_id = $1
		GROUP BY b.residence_id, du.unit_type`
	rows, err := pool.Query(ctx, q, campusID)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("load workload: %w", err)
	}
	defer rows.Close()

	due := make(map[int64]int)
	common := make(map[int64]int)
	seen := make(map[int64]struct{})
	for rows.Next() {
		var (
			resID    int64
			unitType string
			count    int
		)
		if err := rows.Scan(&resID, &unitType, &count); err != nil {
			return nil, nil, nil, fmt.Errorf("scan workload: %w", err)
		}
		minutes := count * scheduler.DurationFor(scheduler.UnitType(unitType))
		if scheduler.UnitType(unitType).IsCommon() {
			common[resID] += minutes
		} else {
			due[resID] += minutes
		}
		seen[resID] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return nil, nil, nil, err
	}

	order := make([]int64, 0, len(seen))
	for id := range seen {
		order = append(order, id)
	}
	sort.Slice(order, func(i, j int) bool { return order[i] < order[j] })
	return due, common, order, nil
}

func upsertAssignment(ctx context.Context, pool *pgxpool.Pool, userID, residenceID int64) error {
	const q = `
		INSERT INTO housekeeper_assignments (user_id, residence_id)
		VALUES ($1, $2)
		ON CONFLICT (user_id) DO UPDATE
		   SET residence_id = EXCLUDED.residence_id`
	if _, err := pool.Exec(ctx, q, userID, residenceID); err != nil {
		return fmt.Errorf("assign operator %d to residence %d: %w", userID, residenceID, err)
	}
	return nil
}
