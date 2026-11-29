// Command seed creates the housing inventory used by the campus.
//
// It is idempotent: residences, buildings, floors and units are upserted by
// their natural keys, so running it again updates the existing rows instead of
// duplicating them. It never deletes operational data (stays, requests, tasks).
//
// Layout based on docs/domain-model.md:
//   - 5 floors per building, building A per residence;
//   - room residences: 9 rooms per floor (45 rooms per residence);
//   - apartment residences: 4 apartments per floor, capacity 4 each;
//   - common areas: one corridor per floor, 3 kitchens, 1 laundry per
//     residence.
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
	"github.com/transcandence/campusplusplus/services/housing/api/internal/config"
)

type layout int

const (
	layoutRooms layout = iota
	layoutApartments
)

type residenceSpec struct {
	Code   string
	Name   string
	Gender string
	Layout layout
}

// R11 is explicitly female_only. If the intended policy is male_only, change
// only this line: the rest of the layout is unchanged.
var residences = []residenceSpec{
	{Code: "1", Name: "R1", Gender: "male_only", Layout: layoutApartments},
	{Code: "2", Name: "R2", Gender: "female_only", Layout: layoutApartments},
	{Code: "9", Name: "R9", Gender: "male_only", Layout: layoutRooms},
	{Code: "10", Name: "R10", Gender: "male_only", Layout: layoutRooms},
	{Code: "11", Name: "R11", Gender: "female_only", Layout: layoutRooms},
	{Code: "12", Name: "R12", Gender: "male_only", Layout: layoutRooms},
}

// Each residence has three buildings, A, B and C.
var buildingCodes = []string{"A", "B", "C"}

const (
	floorCount         = 5  // floors 0..4 per building
	roomsPerFloor      = 15 // rooms per floor per building
	apartmentsPerFloor = 4
	apartmentCapacity  = 4 // four students share one apartment
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "housing seed error: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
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

	campusCode := os.Getenv("SEED_CAMPUS_CODE")
	if campusCode == "" {
		campusCode = "rabat"
	}

	var campusID int64
	if err := pool.QueryRow(ctx, `SELECT id FROM campuses WHERE code = $1`, campusCode).Scan(&campusID); err != nil {
		if err == pgx.ErrNoRows {
			return fmt.Errorf("campus %q does not exist; run migrations first", campusCode)
		}
		return fmt.Errorf("resolving campus %q: %w", campusCode, err)
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin seed tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var (
		buildings int
		floors    int
		units     int
	)

	for _, spec := range residences {
		residenceID, err := upsertResidence(ctx, tx, campusID, spec)
		if err != nil {
			return fmt.Errorf("residence %s: %w", spec.Name, err)
		}

		for _, buildingCode := range buildingCodes {
			buildingID, err := upsertBuilding(ctx, tx, residenceID, buildingCode)
			if err != nil {
				return fmt.Errorf("building %s for %s: %w", buildingCode, spec.Name, err)
			}
			buildings++

			for floor := 0; floor < floorCount; floor++ {
				floorID, err := upsertFloor(ctx, tx, buildingID, floor)
				if err != nil {
					return fmt.Errorf("floor %d building %s for %s: %w", floor, buildingCode, spec.Name, err)
				}
				floors++

				switch spec.Layout {
				case layoutApartments:
					for n := 1; n <= apartmentsPerFloor; n++ {
						if err := upsertUnit(ctx, tx, floorID, strconv.Itoa(n), "apart", apartmentCapacity); err != nil {
							return fmt.Errorf("apartment %d on floor %d building %s of %s: %w", n, floor, buildingCode, spec.Name, err)
						}
						units++
					}
				case layoutRooms:
					for n := 1; n <= roomsPerFloor; n++ {
						if err := upsertUnit(ctx, tx, floorID, strconv.Itoa(n), "room", 1); err != nil {
							return fmt.Errorf("room %d on floor %d building %s of %s: %w", n, floor, buildingCode, spec.Name, err)
						}
						units++
					}
				}

				// Common areas, per building/floor.
				if err := upsertUnit(ctx, tx, floorID, "CORR", "corridor", 0); err != nil {
					return fmt.Errorf("corridor on floor %d building %s of %s: %w", floor, buildingCode, spec.Name, err)
				}
				units++

				// Three kitchens per building: floors 0, 2 and 4.
				if floor == 0 || floor == 2 || floor == 4 {
					if err := upsertUnit(ctx, tx, floorID, "KITCH", "kitchen", 0); err != nil {
						return fmt.Errorf("kitchen on floor %d building %s of %s: %w", floor, buildingCode, spec.Name, err)
					}
					units++
				}

				// One laundry room per building, on the ground floor.
				if floor == 0 {
					if err := upsertUnit(ctx, tx, floorID, "LAUND", "laundry", 0); err != nil {
						return fmt.Errorf("laundry building %s of %s: %w", buildingCode, spec.Name, err)
					}
					units++
				}
			}
		}

		log.Printf("✔ %s (%s, %s, buildings A/B/C, floor 0..%d)", spec.Name, spec.Gender, layoutName(spec.Layout), floorCount-1)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit seed tx: %w", err)
	}

	log.Printf("Housing seed completed: %d residences, %d buildings, %d floors, %d units processed.",
		len(residences), buildings, floors, units)
	return nil
}

func layoutName(l layout) string {
	if l == layoutApartments {
		return fmt.Sprintf("apartments capacity %d", apartmentCapacity)
	}
	return "rooms"
}

func upsertResidence(ctx context.Context, tx pgx.Tx, campusID int64, spec residenceSpec) (int64, error) {
	const q = `
		INSERT INTO residences (campus_id, code, name, gender_policy)
		VALUES ($1, $2, $3, $4::residence_gender_policy)
		ON CONFLICT (campus_id, code) DO UPDATE
		   SET name          = EXCLUDED.name,
		       gender_policy = EXCLUDED.gender_policy,
		       updated_at    = now()
		RETURNING id;`

	var id int64
	if err := tx.QueryRow(ctx, q, campusID, spec.Code, spec.Name, spec.Gender).Scan(&id); err != nil {
		return 0, err
	}
	return id, nil
}

func upsertBuilding(ctx context.Context, tx pgx.Tx, residenceID int64, code string) (int64, error) {
	const q = `
		INSERT INTO buildings (residence_id, code, name)
		VALUES ($1, $2, $3)
		ON CONFLICT (residence_id, code) DO UPDATE
		   SET name       = EXCLUDED.name,
		       updated_at = now()
		RETURNING id;`

	var id int64
	if err := tx.QueryRow(ctx, q, residenceID, code, "Building "+code).Scan(&id); err != nil {
		return 0, err
	}
	return id, nil
}

func upsertFloor(ctx context.Context, tx pgx.Tx, buildingID int64, floor int) (int64, error) {
	const q = `
		INSERT INTO floors (building_id, floor_number)
		VALUES ($1, $2)
		ON CONFLICT (building_id, floor_number) DO UPDATE
		   SET floor_number = EXCLUDED.floor_number
		RETURNING id;`

	var id int64
	if err := tx.QueryRow(ctx, q, buildingID, floor).Scan(&id); err != nil {
		return 0, err
	}
	return id, nil
}

func upsertUnit(ctx context.Context, tx pgx.Tx, floorID int64, unitNumber, unitType string, capacity int) error {
	const q = `
		INSERT INTO dorm_units (floor_id, unit_number, unit_type, capacity)
		VALUES ($1, $2, $3::dorm_unit_type, $4)
		ON CONFLICT (floor_id, unit_number) DO UPDATE
		   SET unit_type  = EXCLUDED.unit_type,
		       capacity   = EXCLUDED.capacity,
		       updated_at = now();`

	_, err := tx.Exec(ctx, q, floorID, unitNumber, unitType, capacity)
	return err
}
