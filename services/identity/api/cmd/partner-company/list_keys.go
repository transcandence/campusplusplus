package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"time"
)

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
