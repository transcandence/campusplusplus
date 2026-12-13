// Command partner-company provisions a partner company and its first API key.
// Run it only from a trusted environment with database write access.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	platformconfig "github.com/transcandence/campusplusplus/platform/go/config"
	"github.com/transcandence/campusplusplus/services/identity/api/internal/partneradmin"
	"github.com/transcandence/campusplusplus/services/identity/api/internal/repository"
)

func main() {
	if err := run(context.Background(), os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		printUsage(stdout)
		return nil
	}
	switch args[0] {
	case "list":
		return runList(ctx, args[1:], stdout, stderr)
	case "delete":
		return runDelete(ctx, args[1:], stdout, stderr)
	case "create":
		return runCreate(ctx, args[1:], stdout, stderr)
	default:
		if strings.HasPrefix(args[0], "-") {
			// Preserve the original invocation style: partner-company --name ...
			return runCreate(ctx, args, stdout, stderr)
		}
		return fmt.Errorf("unknown command %q; see --help", args[0])
	}
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage:")
	fmt.Fprintln(w, "  partner-company create --name COMPANY --campus CAMPUS [--label KEY_LABEL]")
	fmt.Fprintln(w, "  partner-company list")
	fmt.Fprintln(w, "  partner-company delete --name COMPANY --yes [--offboard-operators]")
}

func runCreate(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("partner-company", flag.ContinueOnError)
	flags.SetOutput(stderr)
	name := flags.String("name", "", "company name (required)")
	campus := flags.String("campus", "", "campus code, e.g. rabat (required)")
	label := flags.String("label", "", "optional label for the API key")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "Usage: partner-company --name COMPANY --campus CAMPUS [--label KEY_LABEL]")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("unexpected positional arguments; see --help")
	}
	*name = strings.TrimSpace(*name)
	*campus = strings.TrimSpace(*campus)
	*label = strings.TrimSpace(*label)
	if *name == "" {
		return errors.New("--name is required")
	}
	if *campus == "" {
		return errors.New("--campus is required")
	}

	key, err := partneradmin.GenerateAPIKey()
	if err != nil {
		return fmt.Errorf("generating API key: %w", err)
	}
	pool, err := openDatabase(ctx)
	if err != nil {
		return err
	}
	defer pool.Close()

	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("starting transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var campusID int32
	err = tx.QueryRow(ctx, `SELECT id FROM campuses WHERE code = $1`, *campus).Scan(&campusID)
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("campus %q does not exist", *campus)
	}
	if err != nil {
		return fmt.Errorf("looking up campus %q: %w", *campus, err)
	}

	var companyID int64
	err = tx.QueryRow(ctx, `
		INSERT INTO partner_companies (name, campus_id)
		VALUES ($1, $2)
		RETURNING id`, *name, campusID).Scan(&companyID)
	if err != nil {
		return fmt.Errorf("creating company: %w", err)
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO partner_api_keys (company_id, key_hash, label)
		VALUES ($1, $2, NULLIF($3, ''))`, companyID, partneradmin.HashAPIKey(key), *label)
	if err != nil {
		return fmt.Errorf("creating API key: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("committing company and API key: %w", err)
	}

	// This is the only time the raw key is displayed. The database contains
	// only its SHA-256 hash, so make sure the operator saves this output now.
	_, err = fmt.Fprintf(stdout, "Company created (id=%d, name=%q, campus=%s)\nAPI key (shown once): %s\n", companyID, *name, *campus, key)
	if err != nil {
		return fmt.Errorf("writing output: %w", err)
	}
	return nil
}

func runList(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("partner-company list", flag.ContinueOnError)
	flags.SetOutput(stderr)
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("list does not accept positional arguments")
	}

	pool, err := openDatabase(ctx)
	if err != nil {
		return err
	}
	defer pool.Close()

	rows, err := pool.Query(ctx, `
		SELECT c.id, c.name, campus.code, c.status,
		       COUNT(k.id) FILTER (WHERE k.revoked_at IS NULL), c.created_at
		FROM partner_companies c
		JOIN campuses campus ON campus.id = c.campus_id
		LEFT JOIN partner_api_keys k ON k.company_id = c.id
		GROUP BY c.id, campus.code
		ORDER BY c.name, c.id`)
	if err != nil {
		return fmt.Errorf("listing companies: %w", err)
	}
	defer rows.Close()

	w := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
	if _, err := fmt.Fprintln(w, "ID\tNAME\tCAMPUS\tSTATUS\tUNREVOKED KEYS\tCREATED"); err != nil {
		return fmt.Errorf("writing company list: %w", err)
	}
	count := 0
	for rows.Next() {
		var (
			id        int64
			name      string
			campus    string
			status    string
			activeKey int64
			createdAt time.Time
		)
		if err := rows.Scan(&id, &name, &campus, &status, &activeKey, &createdAt); err != nil {
			return fmt.Errorf("reading company list: %w", err)
		}
		if _, err := fmt.Fprintf(w, "%d\t%q\t%s\t%s\t%d\t%s\n", id, name, campus, status, activeKey, createdAt.Format(time.RFC3339)); err != nil {
			return fmt.Errorf("writing company list: %w", err)
		}
		count++
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("reading company list: %w", err)
	}
	if err := w.Flush(); err != nil {
		return fmt.Errorf("writing company list: %w", err)
	}
	if count == 0 {
		_, err := fmt.Fprintln(stdout, "No partner companies found.")
		return err
	}
	return nil
}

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

	rows, err := tx.Query(ctx, `SELECT id FROM partner_companies WHERE name = $1 FOR UPDATE`, name)
	if err != nil {
		return deleteCompanyResult{}, fmt.Errorf("finding company %q: %w", name, err)
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return deleteCompanyResult{}, fmt.Errorf("reading company %q: %w", name, err)
		}
		ids = append(ids, id)
	}
	rowsErr := rows.Err()
	rows.Close()
	if rowsErr != nil {
		return deleteCompanyResult{}, fmt.Errorf("reading company %q: %w", name, rowsErr)
	}
	switch len(ids) {
	case 0:
		return deleteCompanyResult{}, fmt.Errorf("company %q was not found", name)
	case 1:
	default:
		return deleteCompanyResult{}, fmt.Errorf("company name %q is ambiguous (matching IDs: %v); use a unique company name", name, ids)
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
		  AND offboarded_at IS NULL`, ids[0]).Scan(&active); err != nil {
		return deleteCompanyResult{}, fmt.Errorf("counting active operators for company %q: %w", name, err)
	}
	if active > 0 && !offboardActive {
		return deleteCompanyResult{}, fmt.Errorf(
			"company %q has %d active operator(s); offboard them first or pass --offboard-operators to suspend and delete in one step",
			name, active)
	}

	var offboarded int64
	if active > 0 {
		offboarded, err = repository.OffboardCompanyOperators(ctx, tx, ids[0])
		if err != nil {
			return deleteCompanyResult{}, fmt.Errorf("offboarding active operators for company %q: %w", name, err)
		}
	}

	purged, err := tx.Exec(ctx, `DELETE FROM partner_operators WHERE company_id = $1`, ids[0])
	if err != nil {
		return deleteCompanyResult{}, fmt.Errorf("purging operator roster for company %q: %w", name, err)
	}

	if _, err := tx.Exec(ctx, `DELETE FROM partner_companies WHERE id = $1`, ids[0]); err != nil {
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
		ID:                  ids[0],
		OperatorsOffboarded: offboarded,
		RosterPurged:        purged.RowsAffected(),
	}, nil
}

func openDatabase(ctx context.Context) (*pgxpool.Pool, error) {
	if err := platformconfig.LoadDotenv(); err != nil {
		return nil, fmt.Errorf("loading .env: %w", err)
	}
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return nil, errors.New("DATABASE_URL is required (set it in the environment or identity API .env)")
	}
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("connecting to database: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("pinging database: %w", err)
	}
	return pool, nil
}
