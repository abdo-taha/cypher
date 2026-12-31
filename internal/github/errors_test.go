package github

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestClassifyFailure(t *testing.T) {
	tests := []struct {
		name, stderr string
		want         error
	}{
		{"credentials", "gh: Bad credentials (HTTP 401)", ErrAuthenticationRequired},
		{"permissions or rate limit", "gh: HTTP 403", ErrForbidden},
		{"hidden or missing", "gh: Not Found (HTTP 404)\nCheck your permissions.", ErrNotFoundOrInaccessible},
		{"plain status", "gh: HTTP 404\r\n", ErrNotFoundOrInaccessible},
		{"rate limit", "gh: Too Many Requests (HTTP 429)", ErrRateLimited},
		{"server failure", "gh: HTTP 503", ErrServiceUnavailable},
		{"other client failure", "gh: HTTP 422", ErrRequestFailed},
		{"connection failure", "error connecting to api.github.com", ErrRequestFailed},
		{"incidental text", "warning: try gh auth login (HTTP 401)", ErrRequestFailed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := classifyFailure("secret\n" + tt.stderr)
			if !errors.Is(err, tt.want) || strings.Contains(err.Error(), "secret") {
				t.Fatalf("got %v, want %v", err, tt.want)
			}
		})
	}
}

func TestCommandErrorsSurviveWrapping(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixture uses a POSIX shell")
	}
	dir := t.TempDir()
	script := `#!/bin/sh
printf '[]'
echo 'gh: secret (HTTP 429)' >&2
exit "$STATUS"
`
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	client, err := NewClient("org/project")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for _, tc := range []struct {
		code string
		want error
	}{
		{"1", ErrRateLimited}, {"2", context.Canceled}, {"4", ErrAuthenticationRequired},
	} {
		t.Run(tc.code, func(t *testing.T) {
			t.Setenv("STATUS", tc.code)
			issues, listErr := client.OpenIssues(ctx, "ready")
			history, historyErr := client.LabelHistory(ctx, 1)
			if issues != nil || history.Complete {
				t.Fatal("retained partial command output")
			}
			for _, err := range []error{client.Validate(ctx), listErr, historyErr} {
				if !errors.Is(err, tc.want) || strings.Contains(err.Error(), "secret") {
					t.Fatalf("got %v, want %v", err, tc.want)
				}
			}
		})
	}
	expired, cancel := context.WithDeadline(ctx, time.Now().Add(-time.Second))
	defer cancel()
	if err := client.Validate(expired); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("lost deadline: %v", err)
	}
}
