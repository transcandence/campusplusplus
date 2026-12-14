package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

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
	_, err = fmt.Fprintf(stdout, "Revoked API key (id=%d, company=%q, label=%q). It may keep authenticating at the gateway for up to PARTNER_KEYSET_REFRESH (default 10s).\n",
		id, *name, labelText)
	if err != nil {
		return fmt.Errorf("writing output: %w", err)
	}
	return nil
}
