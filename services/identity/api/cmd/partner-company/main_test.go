package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestRunHelpListsCommands(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if err := run(context.Background(), []string{"--help"}, &stdout, &stderr); err != nil {
		t.Fatalf("run(--help) error = %v", err)
	}
	for _, command := range []string{"create", "list", "delete"} {
		if !strings.Contains(stdout.String(), "partner-company "+command) {
			t.Errorf("help output does not list %q: %s", command, stdout.String())
		}
	}
}

func TestDeleteRequiresConfirmationBeforeDatabaseAccess(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := run(context.Background(), []string{"delete", "--name", "Example Co"}, &stdout, &stderr)
	if err == nil || !strings.Contains(err.Error(), "pass --yes") {
		t.Fatalf("run(delete without --yes) error = %v, want confirmation error", err)
	}
}
