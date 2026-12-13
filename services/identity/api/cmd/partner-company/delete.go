package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/transcandence/campusplusplus/services/identity/api/internal/repository"
)

func runDelete(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("partner-company delete", flag.ContinueOnError)
	flags.SetOutput(stderr)
	name := flags.String("name", "", "exact company name (required)")
	yes := flags.Bool("yes", false, "confirm permanent deletion")
	offboard := flags.Bool("offboard-operators", false,
		"offboard remaining active operators before deleting (suspends users and revokes sessions)")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("delete does not accept positional arguments")
	}
	*name = strings.TrimSpace(*name)
	if *name == "" {
		return errors.New("--name is required")
	}
	if !*yes {
		return errors.New("deleting a company is permanent and purges its operator roster; pass --yes to confirm")
	}

	pool, err := openDatabase(ctx)
	if err != nil {
		return err
	}
	defer pool.Close()

	result, err := deleteCompany(ctx, pool, *name, *offboard)
	if err != nil {
		return err
	}
	if *offboard {
		_, err = fmt.Fprintf(stdout, "Deleted company (id=%d, name=%q); offboarded %d active operator(s); purged %d roster row(s).\n",
			result.ID, *name, result.OperatorsOffboarded, result.RosterPurged)
	} else {
		_, err = fmt.Fprintf(stdout, "Deleted company (id=%d, name=%q); purged %d roster row(s).\n",
			result.ID, *name, result.RosterPurged)
	}
	if err != nil {
		return fmt.Errorf("writing output: %w", err)
	}
	return nil
}

type deleteCompanyResult struct {
	ID                  int64
	OperatorsOffboarded int64
	RosterPurged        int64
}

func deleteCompany(ctx context.Context, pool *pgxpool.Pool, name string, offboardActive bool) (deleteCompanyResult, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return deleteCompanyResult{}, fmt.Errorf("starting transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	companyID, err := resolveCompanyID(ctx, tx, name, true)
	if err != nil {
		return deleteCompanyResult{}, err
	}

	// The company row is locked FOR UPDATE above, so concurrent onboarding
	// cannot add a roster row between the check, the offboarding, and the
	// purge. Active operators are refused by default; --offboard-operators
	// applies the same suspension, session revocation, and outbox event as the
	// partner API before the roster is removed.
	var active int
	if err := tx.QueryRow(ctx, `
		SELECT count(*)
		FROM partner_operators
		WHERE company_id = $1
		  AND offboarded_at IS NULL`, companyID).Scan(&active); err != nil {
		return deleteCompanyResult{}, fmt.Errorf("counting active operators for company %q: %w", name, err)
	}
	if active > 0 && !offboardActive {
		return deleteCompanyResult{}, fmt.Errorf(
			"company %q has %d active operator(s); offboard them first or pass --offboard-operators to suspend and delete in one step",
			name, active)
	}

	var offboarded int64
	if active > 0 {
		offboarded, err = repository.OffboardCompanyOperators(ctx, tx, companyID)
		if err != nil {
			return deleteCompanyResult{}, fmt.Errorf("offboarding active operators for company %q: %w", name, err)
		}
	}

	purged, err := tx.Exec(ctx, `DELETE FROM partner_operators WHERE company_id = $1`, companyID)
	if err != nil {
		return deleteCompanyResult{}, fmt.Errorf("purging operator roster for company %q: %w", name, err)
	}

	if _, err := tx.Exec(ctx, `DELETE FROM partner_companies WHERE id = $1`, companyID); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return deleteCompanyResult{}, fmt.Errorf("deleting company %q: it is still referenced by other records", name)
		}
		return deleteCompanyResult{}, fmt.Errorf("deleting company %q: %w", name, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return deleteCompanyResult{}, fmt.Errorf("committing company deletion: %w", err)
	}
	return deleteCompanyResult{
		ID:                  companyID,
		OperatorsOffboarded: offboarded,
		RosterPurged:        purged.RowsAffected(),
	}, nil
}
