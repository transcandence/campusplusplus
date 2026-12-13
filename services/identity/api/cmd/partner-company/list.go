package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"text/tabwriter"
	"time"
)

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
