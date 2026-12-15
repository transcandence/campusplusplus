package repository

import (
	"context"
	"fmt"
)

func (r *UserRepository) CountActiveHousekeeperOperators(ctx context.Context, campusID int64) (int64, error) {
	const query = `
		SELECT count(*)
		FROM users
		WHERE role = 'worker'
		  AND worker_role = 'housekeeper_operator'
		  AND status = 'active'
		  AND deleted_at IS NULL
		  AND campus_id = $1`
	var count int64
	if err := r.pool.QueryRow(ctx, query, campusID).Scan(&count); err != nil {
		return 0, fmt.Errorf("count housekeeper operators: %w", err)
	}
	return count, nil
}

func (r *UserRepository) ListActiveHousekeeperSupervisors(ctx context.Context, campusID int64) ([]int64, error) {
	const query = `
		SELECT id
		FROM users
		WHERE role = 'worker'
		  AND worker_role = 'housekeeper_supervisor'
		  AND status = 'active'
		  AND deleted_at IS NULL
		  AND campus_id = $1
		ORDER BY id ASC`
	rows, err := r.pool.Query(ctx, query, campusID)
	if err != nil {
		return nil, fmt.Errorf("list housekeeper supervisors: %w", err)
	}
	defer rows.Close()

	ids := make([]int64, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan supervisor id: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
