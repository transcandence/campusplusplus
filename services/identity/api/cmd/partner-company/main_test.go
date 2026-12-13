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
	for _, command := range []string{"create", "create-key", "list", "list-keys", "revoke-key", "suspend", "reactivate", "delete"} {
		if !strings.Contains(stdout.String(), "partner-company "+command) {
			t.Errorf("help output does not list %q: %s", command, stdout.String())
		}
	}
}

func TestCommandsValidateFlagsBeforeDatabaseAccess(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want string
	}{
		{
			name: "create-key requires a company name",
			args: []string{"create-key"},
			want: "--name is required",
		},
		{
			name: "list-keys requires a company name",
			args: []string{"list-keys"},
			want: "--name is required",
		},
		{
			name: "revoke-key requires a company name",
			args: []string{"revoke-key", "--key-id", "7"},
			want: "--name is required",
		},
		{
			name: "revoke-key requires a key id",
			args: []string{"revoke-key", "--name", "Example Co"},
			want: "--key-id must be a positive integer",
		},
		{
			name: "revoke-key rejects a zero key id",
			args: []string{"revoke-key", "--name", "Example Co", "--key-id", "0"},
			want: "--key-id must be a positive integer",
		},
		{
			name: "suspend requires a company name",
			args: []string{"suspend"},
			want: "--name is required",
		},
		{
			name: "reactivate requires a company name",
			args: []string{"reactivate"},
			want: "--name is required",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			err := run(context.Background(), tt.args, &stdout, &stderr)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("run(%v) error = %v, want error containing %q", tt.args, err, tt.want)
			}
		})
	}
}

func TestDeleteRequiresConfirmationBeforeDatabaseAccess(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := run(context.Background(), []string{"delete", "--name", "Example Co"}, &stdout, &stderr)
	if err == nil || !strings.Contains(err.Error(), "pass --yes") {
		t.Fatalf("run(delete without --yes) error = %v, want confirmation error", err)
	}
}
