package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/transcandence/campusplusplus/services/identity/api/internal/partneradmin"
)

func runCreateKey(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("partner-company create-key", flag.ContinueOnError)
	flags.SetOutput(stderr)
	name := flags.String("name", "", "exact company name (required)")
	label := flags.String("label", "", "optional label for the API key")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "Usage: partner-company create-key --name COMPANY [--label KEY_LABEL]")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("create-key does not accept positional arguments")
	}
	*name = strings.TrimSpace(*name)
	*label = strings.TrimSpace(*label)
	if *name == "" {
		return errors.New("--name is required")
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

	companyID, err := resolveCompanyID(ctx, tx, *name, true)
	if err != nil {
		return err
	}

	var status string
	if err := tx.QueryRow(ctx, `SELECT status FROM partner_companies WHERE id = $1`, companyID).Scan(&status); err != nil {
		return fmt.Errorf("reading company %q status: %w", *name, err)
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
		return fmt.Errorf("committing API key: %w", err)
	}

	labelText := "(none)"
	if *label != "" {
		labelText = *label
	}
	// This is the only time the raw key is displayed. The database contains
	// only its SHA-256 hash, so make sure the operator saves this output now.
	if _, err := fmt.Fprintf(stdout, "API key created (id=%d, company=%q, label=%q, shown once): %s\n",
		keyID, *name, labelText, key); err != nil {
		return fmt.Errorf("writing output: %w", err)
	}
	if status != "active" {
		if _, err := fmt.Fprintf(stdout, "Warning: company %q is %s; this key will not authenticate until it is reactivated.\n", *name, status); err != nil {
			return fmt.Errorf("writing output: %w", err)
		}
	}
	return nil
}
