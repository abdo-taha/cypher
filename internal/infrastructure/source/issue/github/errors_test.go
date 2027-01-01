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

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
)

func TestClassifyFailure(t *testing.T) {
	tests := []struct {
		name, stderr string
		want         apperrcodes.Code
	}{
		{"credentials", "gh: Bad credentials (HTTP 401)", apperrcodes.AuthenticationRequired},
		{"permissions or rate limit", "gh: HTTP 403", apperrcodes.AccessDenied},
		{"hidden or missing", "gh: Not Found (HTTP 404)\nCheck your permissions.", apperrcodes.ResourceUnavailable},
		{"plain status", "gh: HTTP 404\r\n", apperrcodes.ResourceUnavailable},
		{"rate limit", "gh: Too Many Requests (HTTP 429)", apperrcodes.RateLimited},
		{"server failure", "gh: HTTP 503", apperrcodes.ServiceUnavailable},
		{"other client failure", "gh: HTTP 422", apperrcodes.RequestFailed},
		{"connection failure", "error connecting to api.github.com", apperrcodes.RequestFailed},
		{"incidental text", "warning: try gh auth login (HTTP 401)", apperrcodes.RequestFailed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := classifyFailure("secret\n" + tt.stderr)
			if !hasCode(err, tt.want) || strings.Contains(err.Error(), "secret") {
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
		want apperrcodes.Code
	}{
		{"1", apperrcodes.RateLimited}, {"4", apperrcodes.AuthenticationRequired},
	} {
		t.Run(tc.code, func(t *testing.T) {
			t.Setenv("STATUS", tc.code)
			issues, listErr := client.OpenIssues(ctx, "ready")
			history, historyErr := client.LabelHistory(ctx, "1")
			if issues != nil || history.Complete {
				t.Fatal("retained partial command output")
			}
			for _, err := range []error{client.Validate(ctx), listErr, historyErr} {
				if !hasCode(err, tc.want) || strings.Contains(err.Error(), "secret") {
					t.Fatalf("got %v, want %v", err, tc.want)
				}
			}
		})
	}
	t.Setenv("STATUS", "2")
	_, listErr := client.OpenIssues(ctx, "ready")
	_, historyErr := client.LabelHistory(ctx, "1")
	for _, err := range []error{client.Validate(ctx), listErr, historyErr} {
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("lost cancellation: %v", err)
		}
	}
	expired, cancel := context.WithDeadline(ctx, time.Now().Add(-time.Second))
	defer cancel()
	if err := client.Validate(expired); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("lost deadline: %v", err)
	}
}

func hasCode(err error, want apperrcodes.Code) bool {
	var appErr *apperr.Error
	return errors.As(err, &appErr) && appErr.Code == want
}

func TestClientErrorCodes(t *testing.T) {
	if _, err := NewClient("missing-owner"); !hasCode(err, apperrcodes.InvalidConfiguration) {
		t.Fatalf("invalid repository: %v", err)
	}
	c := Client{get: func(context.Context, string) ([]byte, error) { return []byte("secret"), nil }}
	ctx := context.Background()
	_, listErr := c.OpenIssues(ctx, "ready")
	_, historyErr := c.LabelHistory(ctx, "1")
	for _, err := range []error{listErr, historyErr} {
		if !hasCode(err, apperrcodes.InvalidResponse) || strings.Contains(err.Error(), "secret") {
			t.Fatalf("invalid response: %v", err)
		}
	}
}
