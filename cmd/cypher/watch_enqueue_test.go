package main

import (
	"bytes"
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

func TestDefaultWatchRequiresQueueSettings(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	path := filepath.Join(dir, "cypher.yaml")
	database := filepath.Join(dir, "tasks.db")
	const target = "repository: {type: github, name: other/target}\n"
	storage := "storage: {type: sqlite, path: '" + database + "'}\n"
	for _, tc := range []struct {
		name, extra string
		code        apperrcodes.Code
	}{
		{"missing repository", storage, apperrcodes.InvalidConfiguration},
		{"missing storage", target, apperrcodes.InvalidConfiguration},
		{"cannot open database", target + "storage: {type: sqlite, path: '" + dir + "'}\n", apperrcodes.StorageFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(path, []byte(settings+tc.extra), 0600); err != nil {
				t.Fatal(err)
			}
			var out, diagnostics bytes.Buffer
			err := run([]string{"watch", "--config", path}, &out, &diagnostics)
			var failure *apperr.Error
			if !errors.As(err, &failure) || failure.Code != tc.code || out.Len() != 0 || diagnostics.Len() != 0 {
				t.Fatalf("stdout=%q stderr=%q err=%v", out.String(), diagnostics.String(), err)
			}
			if _, err := os.Stat(database); !os.IsNotExist(err) {
				t.Fatalf("unexpected database: %v", err)
			}
		})
	}
}

func TestWatchEnqueue(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixture requires /bin/sh")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	path := filepath.Join(dir, "cypher.yaml")
	database := filepath.Join(dir, "tasks.db")
	cfg := settings + "repository: {type: github, name: other/target, branch: stable}\nstorage: {type: sqlite, path: '" + database + "'}\n"
	if err := os.WriteFile(path, []byte(cfg), 0600); err != nil {
		t.Fatal(err)
	}
	const gh = `#!/bin/sh
[ "$1 $2 $3 $4 $5" = "api --hostname github.com --method GET" ] || exit 1
for path do :; done
case "$path" in
 user) echo '{"login":"tester"}' ;;
 repos/example/project) echo '{"full_name":"example/project","has_issues":true,"id":101}' ;;
 repos/example/project/issues\?per_page=1) echo '[]' ;;
 repos/example/project/issues\?state=open*labels=ready) echo '[
 {"number":1,"state":"open","labels":[{"name":"ready"}]},
 {"number":2,"state":"open","labels":[{"name":"ready"}]},
 {"number":3,"state":"open","labels":[{"name":"ready"}]},
 {"number":4,"state":"open","labels":[{"name":"ready"}]}]' ;;
 */1/events*|*/issues/2) echo private >&2; exit 1 ;;
 */events*) printf '[{"event":"labeled","id":%s,"actor":{"id":42},"label":{"name":"ready"},"created_at":"2026-01-01T10:00:00Z"}]' "$EVENT" ;;
 */issues/3) echo '{"number":3,"repository_url":"https://api.github.com/repos/example/project","state":"closed","labels":[],"title":"private","body":null}' ;;
 */issues/4) printf '{"number":4,"repository_url":"https://api.github.com/repos/example/project","state":"open","labels":[{"name":"ready"}],"title":"private","body":"%s"}' "$BODY" ;;
 repos/other/target) echo '{"id":202,"full_name":"other/target","default_branch":"main"}' ;;
 repos/other/target/branches/stable) echo '{"name":"stable","commit":{"sha":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}}' ;;
 *) exit 1 ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte(gh), 0700); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ event, body, want string }{
		{"11", "private", "QUEUED"},
		{"11", "private", "DUPLICATE"},
		{"11", "private edit", "REAPPROVAL_REQUIRED"},
		{"12", "private edit", "QUEUED"},
	} {
		t.Setenv("EVENT", tc.event)
		t.Setenv("BODY", tc.body)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		var out bytes.Buffer
		// The scan error is reported after all candidates.
		diagnostics := &cancelWriter{cancel: cancel, after: "issue #1"}
		err := watch(ctx, watchOptions{path: path, enqueue: true}, &out, diagnostics)
		cancel()
		if err != nil || ctx.Err() == context.DeadlineExceeded {
			t.Fatalf("watch error=%v ctx=%v", err, ctx.Err())
		}
		want := "Issue #3 SKIPPED\nIssue #4 " + tc.want + "\nStopping Cypher...\n"
		stderr := diagnostics.buf.String()
		if !strings.HasSuffix(out.String(), want) || !strings.Contains(stderr, "Issue #2") ||
			strings.Contains(out.String()+stderr, "private") {
			t.Fatalf("stdout=%q stderr=%q want suffix=%q", out.String(), stderr, want)
		}
	}
}
