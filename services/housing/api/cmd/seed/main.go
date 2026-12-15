// Command seed creates the housing inventory used by the campus.
// Refused when ENV=prod: seeds are dev-only; the production inventory comes
// from migration 0015_seed_layout_inventory.
//
// It is idempotent: residences, buildings, floors and units are upserted by
// their natural keys, so running it again updates the existing rows instead of
// duplicating them. It never deletes operational data (stays, requests, tasks).
//
// Layout:
//   - R1-R4: apartments (capacity 4), buildings A-H;
//   - R5-R8: rooms, buildings A-H;
//   - R9-R20: rooms, buildings A-C;
//   - 5 floors per building, 15 rooms or 4 apartments per floor;
//   - common areas per building: one corridor per floor, 3 kitchens
//     (floors 0, 2, 4) and 1 laundry (floor 0).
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
	Code      string
	Name      string
	Gender    string
	Layout    layout
	Buildings []string
}

var (
	buildingsAH = []string{"A", "B", "C", "D", "E", "F", "G", "H"}
	buildingsAC = []string{"A", "B", "C"}
)

// R1-R4: only apartment residences, buildings A-H.
// R5-R8: rooms, buildings A-H.
// R9-R20: rooms, buildings A-C.
//
// R13 is not explicitly specified in the source ticket; female_only is used
// here to keep R9-R13 balanced. Change only that line if it should be male.
var residences = []residenceSpec{
	{Code: "1", Name: "R1", Gender: "male_only", Layout: layoutApartments, Buildings: buildingsAH},
	{Code: "2", Name: "R2", Gender: "female_only", Layout: layoutApartments, Buildings: buildingsAH},
	{Code: "3", Name: "R3", Gender: "male_only", Layout: layoutApartments, Buildings: buildingsAH},
	{Code: "4", Name: "R4", Gender: "female_only", Layout: layoutApartments, Buildings: buildingsAH},

	{Code: "5", Name: "R5", Gender: "female_only", Layout: layoutRooms, Buildings: buildingsAH},
	{Code: "6", Name: "R6", Gender: "male_only", Layout: layoutRooms, Buildings: buildingsAH},
	{Code: "7", Name: "R7", Gender: "female_only", Layout: layoutRooms, Buildings: buildingsAH},
	{Code: "8", Name: "R8", Gender: "male_only", Layout: layoutRooms, Buildings: buildingsAH},

	{Code: "9", Name: "R9", Gender: "male_only", Layout: layoutRooms, Buildings: buildingsAC},
	{Code: "10", Name: "R10", Gender: "male_only", Layout: layoutRooms, Buildings: buildingsAC},
	{Code: "11", Name: "R11", Gender: "female_only", Layout: layoutRooms, Buildings: buildingsAC},
	{Code: "12", Name: "R12", Gender: "male_only", Layout: layoutRooms, Buildings: buildingsAC},
	{Code: "13", Name: "R13", Gender: "female_only", Layout: layoutRooms, Buildings: buildingsAC},

	{Code: "14", Name: "R14", Gender: "male_only", Layout: layoutRooms, Buildings: buildingsAC},
	{Code: "15", Name: "R15", Gender: "female_only", Layout: layoutRooms, Buildings: buildingsAC},
	{Code: "16", Name: "R16", Gender: "male_only", Layout: layoutRooms, Buildings: buildingsAC},
	{Code: "17", Name: "R17", Gender: "female_only", Layout: layoutRooms, Buildings: buildingsAC},
	{Code: "18", Name: "R18", Gender: "male_only", Layout: layoutRooms, Buildings: buildingsAC},
	{Code: "19", Name: "R19", Gender: "female_only", Layout: layoutRooms, Buildings: buildingsAC},
	{Code: "20", Name: "R20", Gender: "male_only", Layout: layoutRooms, Buildings: buildingsAC},
}

const (
	floorCount         = 5  // floors 0..4 per building
	roomsPerFloor      = 15 // rooms per floor per building
	apartmentsPerFloor = 4
	apartmentCapacity  = 4 // four students share one apartment
)

func envInt64(key string, fallback int64) int64 {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return fallback
	}
	return n
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "housing seed error: %v\n", err)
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

		for _, buildingCode := range spec.Buildings {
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

				// One laundry room per residence, on the ground floor of the
				// first building (the algorithm assumes one laundry per
				// residence, not per building).
				if floor == 0 && buildingCode == spec.Buildings[0] {
					if err := upsertUnit(ctx, tx, floorID, "LAUND", "laundry", 0); err != nil {
						return fmt.Errorf("laundry residence %s: %w", spec.Name, err)
					}
					units++
				}
			}
		}

		log.Printf("✔ %s (%s, %s, %d buildings, floor 0..%d)",
			spec.Name, spec.Gender, layoutName(spec.Layout), len(spec.Buildings), floorCount-1)
	}

	if err := deleteExtraLaundries(ctx, tx); err != nil {
		return fmt.Errorf("removing extra laundries: %w", err)
	}

	// Partner-shifts seed data. The operator and supervisor IDs come from the
	// identity seed; the external partner company ID is carried explicitly.
	partnerCompanyID := envInt64("SEED_PARTNER_COMPANY_ID", 0)
	partnerOperatorID := envInt64("SEED_PARTNER_OPERATOR_ID", 0)
	partnerSupervisorID := envInt64("SEED_PARTNER_SUPERVISOR_ID", 0)

	if identityURL := os.Getenv("IDENTITY_DATABASE_URL"); identityURL != "" && (partnerCompanyID == 0 || partnerOperatorID == 0 || partnerSupervisorID == 0) {
		identityPool, err := pgxpool.New(ctx, identityURL)
		if err != nil {
			return fmt.Errorf("connecting to identity database: %w", err)
		}
		defer identityPool.Close()
		if partnerCompanyID == 0 {
			if err := identityPool.QueryRow(ctx, `SELECT id FROM partner_companies WHERE name = 'Demo Cleaning Co'`).Scan(&partnerCompanyID); err != nil {
				return fmt.Errorf("resolving demo partner company ID: %w", err)
			}
		}
		if partnerOperatorID == 0 {
			if err := identityPool.QueryRow(ctx, `SELECT id FROM users WHERE email = 'worker@campus.ma'`).Scan(&partnerOperatorID); err != nil {
				return fmt.Errorf("resolving demo partner operator ID: %w", err)
			}
		}
		if partnerSupervisorID == 0 {
			if err := identityPool.QueryRow(ctx, `SELECT id FROM users WHERE email = 'supervisor@campus.ma'`).Scan(&partnerSupervisorID); err != nil {
				return fmt.Errorf("resolving partner supervisor ID: %w", err)
			}
		}
	}
	if partnerCompanyID == 0 || partnerOperatorID == 0 || partnerSupervisorID == 0 {
		return fmt.Errorf("partner seed IDs are required: set SEED_PARTNER_COMPANY_ID, SEED_PARTNER_OPERATOR_ID, SEED_PARTNER_SUPERVISOR_ID or IDENTITY_DATABASE_URL")
	}

	var residenceID int64
	if err := tx.QueryRow(ctx, `
		SELECT r.id
		FROM residences r
		WHERE r.campus_id = $1 AND r.code = '1'
	`, campusID).Scan(&residenceID); err != nil {
		return fmt.Errorf("resolving demo partner residence: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO housekeeper_assignments (user_id, residence_id, partner_company_id)
		VALUES ($1, $2, $3)
		ON CONFLICT (user_id) DO UPDATE SET
			residence_id = EXCLUDED.residence_id,
			partner_company_id = EXCLUDED.partner_company_id
	`, partnerOperatorID, residenceID, partnerCompanyID); err != nil {
		return fmt.Errorf("upserting demo partner assignment: %w", err)
	}

	for _, seedShift := range []struct {
		operatorID   int64
		supervisorID int64
		start        string
		end          string
	}{
		{partnerOperatorID, partnerSupervisorID, "08:00:00", "12:00:00"},
	} {
		if _, err := tx.Exec(ctx, `
			INSERT INTO cleaning_shifts (
				operator_id, supervisor_id, campus_id, shift_date,
				start_time, end_time, status, residence_id, block
			)
			SELECT $1, $2, $3, (CURRENT_DATE AT TIME ZONE 'Africa/Casablanca')::date,
				$4::time, $5::time, 'planned', $6, 'morning'::cleaning_slot
			WHERE NOT EXISTS (
				SELECT 1 FROM cleaning_shifts
				WHERE operator_id = $1
				  AND shift_date = (CURRENT_DATE AT TIME ZONE 'Africa/Casablanca')::date
				  AND block = 'morning'::cleaning_slot
			)
		`, seedShift.operatorID, seedShift.supervisorID, campusID, seedShift.start, seedShift.end, residenceID); err != nil {
			return fmt.Errorf("inserting demo partner shift: %w", err)
		}
	}

	log.Printf("✔ partner shifts seed: company=%d operator=%d supervisor=%d residence=%d",
		partnerCompanyID, partnerOperatorID, partnerSupervisorID, residenceID)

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

// deleteExtraLaundries removes laundry units that are not in the first
// building of their residence. Older seeds created one laundry per building;
// the algorithm expects one per residence. Runs in the same transaction, so a
// failure rolls the whole seed back.
func deleteExtraLaundries(ctx context.Context, tx pgx.Tx) error {
	const q = `
		DELETE FROM dorm_units du
		USING floors fl, buildings b
		WHERE du.floor_id = fl.id
		  AND fl.building_id = b.id
		  AND du.unit_type = 'laundry'
		  AND b.id <> (
		      SELECT b2.id FROM buildings b2
		      WHERE b2.residence_id = b.residence_id
		      ORDER BY b2.code
		      LIMIT 1
		  );`
	if _, err := tx.Exec(ctx, q); err != nil {
		return err
	}
	return nil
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
