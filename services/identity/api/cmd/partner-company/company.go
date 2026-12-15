package main

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// companyQuerier is satisfied by both *pgxpool.Pool and pgx.Tx.
type companyQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// resolveCompanyID returns the single company with the exact name. Names are
// unique (partner_companies_name_key) and compared case-sensitively; the
// ambiguity guard remains for rows created before the constraint existed.
func resolveCompanyID(ctx context.Context, q companyQuerier, name string, forUpdate bool) (int64, error) {
	query := `SELECT id FROM partner_companies WHERE name = $1`
	if forUpdate {
		query += ` FOR UPDATE`
	}
	rows, err := q.Query(ctx, query, name)
	if err != nil {
		return 0, fmt.Errorf("finding company %q: %w", name, err)
	}
	defer rows.Close()

	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return 0, fmt.Errorf("reading company %q: %w", name, err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("reading company %q: %w", name, err)
	}
	switch len(ids) {
	case 0:
		return 0, fmt.Errorf("company %q was not found", name)
	case 1:
		return ids[0], nil
	default:
		return 0, fmt.Errorf("company name %q is ambiguous (matching IDs: %v); use a unique company name", name, ids)
	}
}
