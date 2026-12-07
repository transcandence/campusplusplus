package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/transcandence/campusplusplus/services/housing/api/internal/scheduler"
)

// CampusIDByCode resolves a campus code (e.g. "rabat") to its id.
func (r *CleaningRepository) CampusIDByCode(ctx context.Context, code string) (int64, error) {
	const query = `SELECT id FROM campuses WHERE code = $1`

	var id int64
	if err := r.pool.QueryRow(ctx, query, code).Scan(&id); err != nil {
		return 0, fmt.Errorf("resolve campus %q: %w", code, err)
	}
	return id, nil
}

// LoadPlanInput reads everything the scheduler needs for one campus and day:
// the spatial units (with their 7-day due flag) and the pending requests.
// NMax is left to the caller (it is configuration, not database state).
func (r *CleaningRepository) LoadPlanInput(
	ctx context.Context,
	campusID int64,
	date time.Time,
) (scheduler.PlanInput, error) {
	input := scheduler.PlanInput{Date: date}

	units, err := r.loadUnits(ctx, campusID)
	if err != nil {
		return input, err
	}
	input.Residences = units

	requests, err := r.loadPendingRequests(ctx, date)
	if err != nil {
		return input, err
	}
	input.Requests = requests

	return input, nil
}

func (r *CleaningRepository) loadUnits(ctx context.Context, campusID int64) ([]scheduler.ResidenceInput, error) {
	const query = `
		SELECT du.id, du.code, du.unit_type::text, b.code,
		       fl.floor_number, b.residence_id,
		       (du.last_cleaned_at IS NULL
		        OR du.last_cleaned_at <= now() - interval '7 days') AS due
		FROM dorm_units du
		JOIN floors fl    ON fl.id = du.floor_id
		JOIN buildings b  ON b.id = fl.building_id
		JOIN residences r ON r.id = b.residence_id
		WHERE r.campus_id = $1
		ORDER BY b.residence_id, b.code, fl.floor_number, du.unit_number
	`
	rows, err := r.pool.Query(ctx, query, campusID)
	if err != nil {
		return nil, fmt.Errorf("load campus units: %w", err)
	}
	defer rows.Close()

	byResidence := make(map[int64][]scheduler.UnitInput)
	order := make([]int64, 0)

	for rows.Next() {
		var (
			id       int64
			code     string
			unitType string
			building string
			floor    int
			resID    int64
			due      bool
		)
		if err := rows.Scan(&id, &code, &unitType, &building, &floor, &resID, &due); err != nil {
			return nil, fmt.Errorf("scan unit: %w", err)
		}
		if _, ok := byResidence[resID]; !ok {
			order = append(order, resID)
		}
		byResidence[resID] = append(byResidence[resID], scheduler.UnitInput{
			ID:       id,
			Code:     code,
			Building: building,
			Floor:    floor,
			Type:     scheduler.UnitType(unitType),
			Due:      due,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate units: %w", err)
	}

	residences := make([]scheduler.ResidenceInput, 0, len(order))
	for _, resID := range order {
		residences = append(residences, scheduler.ResidenceInput{
			ID:    resID,
			Units: byResidence[resID],
		})
	}
	return residences, nil
}

func (r *CleaningRepository) loadPendingRequests(ctx context.Context, date time.Time) ([]scheduler.RequestInput, error) {
	const query = `
		SELECT id, dorm_unit_id, slot::text
		FROM cleaning_requests
		WHERE status = 'pending'
		  AND scheduled_date = $1::date
		ORDER BY id
	`
	rows, err := r.pool.Query(ctx, query, date.Format("2006-01-02"))
	if err != nil {
		return nil, fmt.Errorf("load pending requests: %w", err)
	}
	defer rows.Close()

	requests := make([]scheduler.RequestInput, 0)
	for rows.Next() {
		var (
			id     int64
			unitID int64
			slot   string
		)
		if err := rows.Scan(&id, &unitID, &slot); err != nil {
			return nil, fmt.Errorf("scan pending request: %w", err)
		}
		requests = append(requests, scheduler.RequestInput{
			RequestID: id,
			UnitID:    unitID,
			Block:     scheduler.Block(slot),
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate pending requests: %w", err)
	}
	return requests, nil
}
