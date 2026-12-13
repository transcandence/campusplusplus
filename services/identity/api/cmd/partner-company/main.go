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
	case "list-keys":
		return runListKeys(ctx, args[1:], stdout, stderr)
	case "delete":
		return runDelete(ctx, args[1:], stdout, stderr)
	case "create":
		return runCreate(ctx, args[1:], stdout, stderr)
	case "create-key":
		return runCreateKey(ctx, args[1:], stdout, stderr)
	case "revoke-key":
		return runRevokeKey(ctx, args[1:], stdout, stderr)
	case "suspend":
		return runSetCompanyStatus(ctx, "suspend", "suspended", args[1:], stdout, stderr)
	case "reactivate":
		return runSetCompanyStatus(ctx, "reactivate", "active", args[1:], stdout, stderr)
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
	fmt.Fprintln(w, "  partner-company create-key --name COMPANY [--label KEY_LABEL]")
	fmt.Fprintln(w, "  partner-company list")
	fmt.Fprintln(w, "  partner-company list-keys --name COMPANY")
	fmt.Fprintln(w, "  partner-company revoke-key --name COMPANY --key-id KEY_ID")
	fmt.Fprintln(w, "  partner-company suspend --name COMPANY")
	fmt.Fprintln(w, "  partner-company reactivate --name COMPANY")
	fmt.Fprintln(w, "  partner-company delete --name COMPANY --yes [--offboard-operators]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Identity applies key revocation and company suspension immediately.")
	fmt.Fprintln(w, "The gateway may keep accepting a cached key for PARTNER_CACHE_TTL (default 10s).")
}

func runListKeys(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("partner-company list-keys", flag.ContinueOnError)
	flags.SetOutput(stderr)
	name := flags.String("name", "", "exact company name (required)")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "Usage: partner-company list-keys --name COMPANY")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("list-keys does not accept positional arguments")
	}
	*name = strings.TrimSpace(*name)
	if *name == "" {
		return errors.New("--name is required")
	}

	pool, err := openDatabase(ctx)
	if err != nil {
		return err
	}
	defer pool.Close()

	companyID, err := resolveCompanyID(ctx, pool, *name, false)
	if err != nil {
		return err
	}

	rows, err := pool.Query(ctx, `
		SELECT id, label, created_at, last_used_at, revoked_at
		FROM partner_api_keys
		WHERE company_id = $1
		ORDER BY id`, companyID)
	if err != nil {
		return fmt.Errorf("listing API keys for company %q: %w", *name, err)
	}
	defer rows.Close()

	w := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
	if _, err := fmt.Fprintln(w, "ID\tLABEL\tCREATED\tLAST USED\tREVOKED"); err != nil {
		return fmt.Errorf("writing API key list: %w", err)
	}
	count := 0
	for rows.Next() {
		var (
			id        int64
			label     *string
			createdAt time.Time
			lastUsed  *time.Time
			revokedAt *time.Time
		)
		if err := rows.Scan(&id, &label, &createdAt, &lastUsed, &revokedAt); err != nil {
			return fmt.Errorf("reading API key list: %w", err)
		}
		if _, err := fmt.Fprintf(w, "%d\t%s\t%s\t%s\t%s\n",
			id,
			formatOptionalText(label),
			createdAt.Format(time.RFC3339),
			formatOptionalTime(lastUsed),
			formatOptionalTime(revokedAt),
		); err != nil {
			return fmt.Errorf("writing API key list: %w", err)
		}
		count++
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("reading API key list: %w", err)
	}
	if err := w.Flush(); err != nil {
		return fmt.Errorf("writing API key list: %w", err)
	}
	if count == 0 {
		_, err := fmt.Fprintf(stdout, "No API keys found for company %q.\n", *name)
		return err
	}
	return nil
}

func runRevokeKey(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("partner-company revoke-key", flag.ContinueOnError)
	flags.SetOutput(stderr)
	name := flags.String("name", "", "exact company name (required)")
	keyID := flags.Int64("key-id", 0, "API key ID to revoke (required)")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "Usage: partner-company revoke-key --name COMPANY --key-id KEY_ID")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("revoke-key does not accept positional arguments")
	}
	*name = strings.TrimSpace(*name)
	if *name == "" {
		return errors.New("--name is required")
	}
	if *keyID <= 0 {
		return errors.New("--key-id must be a positive integer")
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

	companyID, err := resolveCompanyID(ctx, tx, *name, false)
	if err != nil {
		return err
	}

	var (
		id        int64
		label     *string
		revokedAt time.Time
	)
	err = tx.QueryRow(ctx, `
		UPDATE partner_api_keys
		   SET revoked_at = now()
		 WHERE id = $1
		   AND company_id = $2
		   AND revoked_at IS NULL
		RETURNING id, label, revoked_at`, *keyID, companyID).Scan(&id, &label, &revokedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		var (
			ownerCompany    int64
			existingRevoked *time.Time
		)
		err := tx.QueryRow(ctx, `
			SELECT company_id, revoked_at
			FROM partner_api_keys
			WHERE id = $1`, *keyID).Scan(&ownerCompany, &existingRevoked)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("API key %d was not found", *keyID)
		}
		if err != nil {
			return fmt.Errorf("checking API key %d: %w", *keyID, err)
		}
		if ownerCompany != companyID {
			return fmt.Errorf("API key %d belongs to company id %d, not company %q (id=%d)", *keyID, ownerCompany, *name, companyID)
		}
		if existingRevoked != nil {
			_, err := fmt.Fprintf(stdout, "API key (id=%d) for company %q is already revoked (revoked_at=%s).\n",
				*keyID, *name, existingRevoked.Format(time.RFC3339))
			return err
		}
		return fmt.Errorf("API key %d could not be revoked; it changed concurrently, retry", *keyID)
	}
	if err != nil {
		return fmt.Errorf("revoking API key %d: %w", *keyID, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("committing API key revocation: %w", err)
	}

	labelText := "(none)"
	if label != nil {
		labelText = *label
	}
	_, err = fmt.Fprintf(stdout, "Revoked API key (id=%d, company=%q, label=%q). It may keep authenticating at the gateway for up to PARTNER_CACHE_TTL (default 10s).\n",
		id, *name, labelText)
	if err != nil {
		return fmt.Errorf("writing output: %w", err)
	}
	return nil
}

func runSetCompanyStatus(ctx context.Context, command, status string, args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("partner-company "+command, flag.ContinueOnError)
	flags.SetOutput(stderr)
	name := flags.String("name", "", "exact company name (required)")
	flags.Usage = func() {
		fmt.Fprintf(stderr, "Usage: partner-company %s --name COMPANY\n", command)
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("%s does not accept positional arguments", command)
	}
	*name = strings.TrimSpace(*name)
	if *name == "" {
		return errors.New("--name is required")
	}

	pool, err := openDatabase(ctx)
	if err != nil {
		return err
	}
	defer pool.Close()

	companyID, err := resolveCompanyID(ctx, pool, *name, false)
	if err != nil {
		return err
	}

	var current string
	if err := pool.QueryRow(ctx, `SELECT status FROM partner_companies WHERE id = $1`, companyID).Scan(&current); err != nil {
		return fmt.Errorf("reading company %q status: %w", *name, err)
	}
	if current == status {
		_, err := fmt.Fprintf(stdout, "Company (id=%d, name=%q) is already %s.\n", companyID, *name, status)
		return err
	}

	result, err := pool.Exec(ctx, `UPDATE partner_companies SET status = $1 WHERE id = $2`, status, companyID)
	if err != nil {
		return fmt.Errorf("updating company %q status: %w", *name, err)
	}
	if result.RowsAffected() == 0 {
		return fmt.Errorf("company %q was deleted while updating its status", *name)
	}

	if status == "suspended" {
		_, err = fmt.Fprintf(stdout, "Suspended company (id=%d, name=%q). Its API keys may keep authenticating at the gateway for up to PARTNER_CACHE_TTL (default 10s).\n", companyID, *name)
	} else {
		_, err = fmt.Fprintf(stdout, "Reactivated company (id=%d, name=%q).\n", companyID, *name)
	}
	if err != nil {
		return fmt.Errorf("writing output: %w", err)
	}
	return nil
}

func formatOptionalText(value *string) string {
	if value == nil || *value == "" {
		return "-"
	}
	return *value
}

func formatOptionalTime(value *time.Time) string {
	if value == nil {
		return "-"
	}
	return value.Format(time.RFC3339)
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
