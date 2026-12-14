package main

import (
	"context"
	"fmt"
	"io"
)

func setCompanyStatus(ctx context.Context, name, status string, stdout io.Writer) error {
	pool, err := openDatabase(ctx)
	if err != nil {
		return err
	}
	defer pool.Close()

	companyID, err := resolveCompanyID(ctx, pool, name, false)
	if err != nil {
		return err
	}

	var current string
	if err := pool.QueryRow(ctx, `SELECT status FROM partner_companies WHERE id = $1`, companyID).Scan(&current); err != nil {
		return fmt.Errorf("reading company %q status: %w", name, err)
	}
	if current == status {
		_, err := fmt.Fprintf(stdout, "Company (id=%d, name=%q) is already %s.\n", companyID, name, status)
		return err
	}

	result, err := pool.Exec(ctx, `UPDATE partner_companies SET status = $1 WHERE id = $2`, status, companyID)
	if err != nil {
		return fmt.Errorf("updating company %q status: %w", name, err)
	}
	if result.RowsAffected() == 0 {
		return fmt.Errorf("company %q was deleted while updating its status", name)
	}

	if status == "suspended" {
		_, err = fmt.Fprintf(stdout, "Suspended company (id=%d, name=%q). Its API keys may keep authenticating at the gateway for up to PARTNER_KEYSET_REFRESH (default 10s).\n", companyID, name)
	} else {
		_, err = fmt.Fprintf(stdout, "Reactivated company (id=%d, name=%q).\n", companyID, name)
	}
	if err != nil {
		return fmt.Errorf("writing output: %w", err)
	}
	return nil
}
