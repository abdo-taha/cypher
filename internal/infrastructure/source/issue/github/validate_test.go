package github

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
	"github.com/abdo-taha/cypher/internal/application/watcher"
)

func TestValidateMissingCLI(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	client, err := NewClient("org/project")
	if err != nil {
		t.Fatal(err)
	}
	var validator watcher.SourceValidator = client
	if err := validator.Validate(context.Background()); !hasCode(err, apperrcodes.DependencyMissing) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestValidate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixture uses a POSIX shell")
	}
	dir := t.TempDir()
	script := `#!/bin/sh
[ "$#" = 6 ] && [ "$1 $2 $3 $4 $5" = "api --hostname github.com --method GET" ] || exit 1
printf '%s\n' "$6" >> "$REQUESTS"
case "$6" in
 user) reply="$USER_REPLY";;
 repos/org/project) reply="$REPO_REPLY";;
 "repos/org/project/issues?per_page=1") reply="$ISSUE_REPLY";;
 *) exit 1;;
esac
case "$reply" in
 signed-out) exit 4;;
 cancelled) exit 2;;
 gh:*|offline) echo "secret" >&2; echo "$reply" >&2; exit 1;;
 *) printf '%s' "$reply";;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	client, err := NewClient("org/project")
	if err != nil {
		t.Fatal(err)
	}
	var validator watcher.SourceValidator = client
	const user = `{"login":"another-account"}`
	const repo = `{"full_name":"Org/Project","has_issues":true}`
	tests := []struct {
		name, account, metadata, issues, want string
		calls                                 int
	}{
		{"empty repository", user, repo, "[]", "", 3},
		{"existing issue", user, repo, "[{}]", "", 3},
		{"cancelled", "cancelled", repo, "[]", "context canceled", 1},
		{"signed out", "signed-out", repo, "[]", "gh auth login", 1},
		{"invalid credentials", "gh: Bad credentials (HTTP 401)", repo, "[]", "authentication failed", 1},
		{"missing identity", "{}", repo, "[]", "authenticated user", 1},
		{"offline", "offline", repo, "[]", "connectivity", 1},
		{"hidden repository", user, "gh: HTTP 404", "[]", "not found or inaccessible", 2},
		{"redirect", user, `{"full_name":"other/project","has_issues":true}`, "[]", "different repository", 2},
		{"missing metadata", user, "{}", "[]", "incomplete", 2},
		{"disabled", user, `{"full_name":"org/project","has_issues":false}`, "[]", "disabled", 2},
		{"denied", user, repo, "gh: Forbidden (HTTP 403)", "GitHub denied", 3},
		{"rate limit", user, repo, "gh: HTTP 429", "rate limit", 3},
		{"server failure", user, repo, "gh: HTTP 503", "HTTP 503", 3},
		{"malformed", user, repo, "{", "invalid GitHub response", 3},
		{"null", user, repo, "null", "invalid issue list", 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			log := filepath.Join(t.TempDir(), "requests")
			t.Setenv("REQUESTS", log)
			t.Setenv("USER_REPLY", tt.account)
			t.Setenv("REPO_REPLY", tt.metadata)
			t.Setenv("ISSUE_REPLY", tt.issues)
			err := validator.Validate(context.Background())
			if (err == nil) != (tt.want == "") || err != nil && (!strings.Contains(err.Error(), tt.want) || strings.Contains(err.Error(), "secret")) {
				t.Fatalf("got %v, want %q", err, tt.want)
			}
			calls, err := os.ReadFile(log)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Count(string(calls), "\n") != tt.calls {
				t.Fatalf("unexpected calls: %s", calls)
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := validator.Validate(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
}
