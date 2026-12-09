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

// CountAssignedOperators returns how many distinct housekeeper operators are
// assigned to at least one residence of the campus. It is the default operator
// budget (N) of the scheduler; absences are not modelled yet.
func (r *CleaningRepository) CountAssignedOperators(ctx context.Context, campusID int64) (int, error) {
	const query = `
		SELECT count(DISTINCT ha.user_id)
		FROM housekeeper_assignments ha
		JOIN residences res ON res.id = ha.residence_id
		WHERE res.campus_id = $1
	`
	var count int
	if err := r.pool.QueryRow(ctx, query, campusID).Scan(&count); err != nil {
		return 0, fmt.Errorf("count assigned operators: %w", err)
	}
	return count, nil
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

	requests, err := r.loadPendingRequests(ctx, campusID, date)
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

func (r *CleaningRepository) loadPendingRequests(ctx context.Context, campusID int64, date time.Time) ([]scheduler.RequestInput, error) {
	const query = `
		SELECT cr.id, cr.dorm_unit_id, cr.slot::text, cr.scheduled_date,
		       s.status::text, s.end_date,
		       (cr.scheduled_date < $1::date) AS expired,
		       (s.status <> 'active' OR s.end_date < $1::date) AS stay_ended
		FROM cleaning_requests cr
		JOIN stays s        ON s.id = cr.stay_id
		JOIN dorm_units du  ON du.id = cr.dorm_unit_id
		JOIN floors fl      ON fl.id = du.floor_id
		JOIN buildings b    ON b.id = fl.building_id
		JOIN residences r   ON r.id = b.residence_id
		WHERE cr.status = 'pending'
		  AND cr.scheduled_date <= $1::date
		  AND r.campus_id = $2
		ORDER BY cr.id
	`
	rows, err := r.pool.Query(ctx, query, date.Format("2006-01-02"), campusID)
	if err != nil {
		return nil, fmt.Errorf("load pending requests: %w", err)
	}
	defer rows.Close()

	requests := make([]scheduler.RequestInput, 0)
	for rows.Next() {
		var (
			id            int64
			unitID        int64
			slot          string
			scheduledDate time.Time
			stayStatus    string
			stayEndDate   time.Time
			expired       bool
			stayEnded     bool
		)
		if err := rows.Scan(
			&id, &unitID, &slot, &scheduledDate,
			&stayStatus, &stayEndDate, &expired, &stayEnded,
		); err != nil {
			return nil, fmt.Errorf("scan pending request: %w", err)
		}

		reason := ""
		switch {
		case expired:
			reason = scheduler.RejectExpired
		case stayEnded:
			reason = scheduler.RejectStayEnded
		}

		requests = append(requests, scheduler.RequestInput{
			RequestID:    id,
			UnitID:       unitID,
			Block:        scheduler.Block(slot),
			RejectReason: reason,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate pending requests: %w", err)
	}
	return requests, nil
}
