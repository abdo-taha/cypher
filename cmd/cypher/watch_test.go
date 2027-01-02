package main

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

const settings = `issue_source: {type: github, repository: example/project}
planning:
  ready_label: ready
  trusted_labeler_ids: ["42"]
poll_seconds: 30
`

func TestRunWatchHelp(t *testing.T) {
	var out, diagnostics bytes.Buffer
	err := runWatch([]string{"-h"}, &out, &diagnostics)
	if err != nil || diagnostics.Len() != 0 {
		t.Fatalf("stdout=%q stderr=%q err=%v", out.String(), diagnostics.String(), err)
	}
	for _, want := range []string{"--enqueue=false", "--config PATH", "cypher.yaml"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in help %q", want, out.String())
		}
	}
}

func TestRunWatchInvalidArgs(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"missing path", []string{"--config"}, "needs an argument"},
		{"empty path", []string{"--config="}, "non-empty path"},
		{"unknown flag", []string{"--unknown"}, "unknown"},
		{"extra argument", []string{"--config", "test.yaml", "extra"}, "positional arguments"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, diagnostics bytes.Buffer
			err := runWatch(tc.args, &out, &diagnostics)
			if err == nil || !strings.Contains(err.Error(), tc.want) || out.Len() != 0 || diagnostics.Len() != 0 {
				t.Fatalf("stdout=%q stderr=%q err=%v", out.String(), diagnostics.String(), err)
			}
		})
	}
}

func TestWatchConfigPath(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	path := filepath.Join(dir, "custom settings.yaml")
	if err := os.WriteFile(path, []byte(settings), 0600); err != nil {
		t.Fatal(err)
	}
	err := run([]string{"watch", "--config", path, "--enqueue=false"}, io.Discard, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "missing from PATH") {
		t.Fatalf("expected startup to reach GitHub CLI validation, got %v", err)
	}
}
func TestWatchStartupFailure(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	path := filepath.Join(dir, "cypher.yaml")
	for _, tc := range []struct{ name, config, want string }{
		{"missing config", "", "configuration file not found"},
		{"invalid repository", strings.Replace(settings, "example/project", "project", 1), "owner/name"},
		{"unsupported source", strings.Replace(settings, "github", "unknown", 1), "unsupported issue_source.type"},
		{"unsupported repository", settings + "repository: {type: unknown, name: org/repo}", "unsupported repository.type"},
		{"unsupported storage", settings + "storage: {type: unknown}", "unsupported storage.type"},
		{"missing gh", settings, "missing from PATH"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.config != "" {
				if err := os.WriteFile(path, []byte(tc.config), 0600); err != nil {
					t.Fatal(err)
				}
			}
			var out bytes.Buffer
			err := watch(context.Background(), watchOptions{path: path}, &out, io.Discard)
			if err == nil || !strings.Contains(err.Error(), tc.want) || out.Len() != 0 {
				t.Fatalf("stdout=%q err=%v", out.String(), err)
			}
		})
	}
}

func TestWatchPartialScan(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixture requires /bin/sh")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	path := filepath.Join(dir, "cypher.yaml")
	database := filepath.Join(dir, "tasks.db")
	data := settings + "repository: {type: github, name: other/target}\nstorage: {type: sqlite, path: '" + database + "'}\n"
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	const gh = `#!/bin/sh
for path do :; done
case "$path" in
  user) echo '{"login":"tester"}' ;;
  repos/example/project) echo '{"full_name":"example/project","has_issues":true}' ;;
  */issues\?per_page=1) echo '[]' ;;
  */issues\?state=open*labels=ready) echo '[
    {"number":1,"state":"open","labels":[{"name":"ready"}]},
    {"number":2,"state":"open","labels":[{"name":"ready"}],"body":"private"}]' ;;
  */1/events*) echo "private" >&2; exit 1 ;;
  */2/events*) echo '[{"event":"labeled","id":11,"actor":{"id":42},"label":{"name":"ready"},"created_at":"2026-01-01T10:00:00Z"}]' ;;
  *) echo unexpected >> "$REQUEST_LOG"; exit 1 ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte(gh), 0700); err != nil {
		t.Fatal(err)
	}

	log := filepath.Join(dir, "unexpected")
	t.Setenv("REQUEST_LOG", log)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var out bytes.Buffer
	diagnostics := &cancelWriter{cancel: cancel}
	if err := watch(ctx, watchOptions{path: path}, &out, diagnostics); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{database, log} {
		if _, err := os.Stat(file); !os.IsNotExist(err) {
			t.Fatalf("unexpected watch side effect at %s: %v", file, err)
		}
	}
	want := "Watching example/project\nPlanning label: \"ready\"\nPoll interval: 30s\nIssue #2 eligible for planning\nStopping Cypher...\n"
	if out.String() != want || !strings.Contains(diagnostics.buf.String(), "issue #1") || strings.Contains(diagnostics.buf.String(), "private") {
		t.Fatalf("stdout=%q stderr=%q", out.String(), diagnostics.buf.String())
	}
}

// Stop after the first scan reports its error, without waiting for a tick.
type cancelWriter struct {
	buf    bytes.Buffer
	cancel context.CancelFunc
	after  string
}

func (w *cancelWriter) Write(p []byte) (int, error) {
	if bytes.Contains(p, []byte(w.after)) {
		w.cancel()
	}
	return w.buf.Write(p)
}
