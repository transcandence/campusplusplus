// Command partner-company provisions and operates partner companies and their
// API keys. Run it only from a trusted environment with database write access.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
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
		return runSuspend(ctx, args[1:], stdout, stderr)
	case "reactivate":
		return runReactivate(ctx, args[1:], stdout, stderr)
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
	fmt.Fprintln(w, "The gateway may keep accepting a cached key for PARTNER_KEYSET_REFRESH (default 10s).")
}
