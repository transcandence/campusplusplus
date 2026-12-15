package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/transcandence/campusplusplus/services/identity/api/internal/partneradmin"
)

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
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "partner_companies_name_key" {
			return fmt.Errorf("company %q already exists", *name)
		}
		return fmt.Errorf("creating company: %w", err)
	}

	var keyID int64
	err = tx.QueryRow(ctx, `
		INSERT INTO partner_api_keys (company_id, key_hash, label)
		VALUES ($1, $2, NULLIF($3, ''))
		RETURNING id`, companyID, partneradmin.HashAPIKey(key), *label).Scan(&keyID)
	if err != nil {
		return fmt.Errorf("creating API key: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("committing company and API key: %w", err)
	}

	// This is the only time the raw key is displayed. The database contains
	// only its SHA-256 hash, so make sure the operator saves this output now.
	_, err = fmt.Fprintf(stdout, "Company created (id=%d, name=%q, campus=%s)\nAPI key (id=%d, shown once): %s\n", companyID, *name, *campus, keyID, key)
	if err != nil {
		return fmt.Errorf("writing output: %w", err)
	}
	return nil
}
