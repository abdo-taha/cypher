package bootstrap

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
	taskapp "github.com/abdo-taha/cypher/internal/application/task"
	"github.com/abdo-taha/cypher/internal/application/watcher"
	"github.com/abdo-taha/cypher/internal/config"
	"github.com/abdo-taha/cypher/internal/domain/issue"
	"github.com/abdo-taha/cypher/internal/domain/planning"
	"github.com/abdo-taha/cypher/internal/domain/repository"
	"github.com/abdo-taha/cypher/internal/domain/task"
)

func TestCaptureIndependentGitHubSources(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixture uses a POSIX shell")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	const script = `#!/bin/sh
[ "$1 $2 $3 $4 $5" = "api --hostname github.com --method GET" ] || exit 1
shift 5
case "$*" in
 "--paginate repos/support/issues/issues?state=open&per_page=100&labels=ready")
 echo '[{"number":7,"state":"open","labels":[{"name":"ready"}]}]' ;;
 "--paginate repos/support/issues/issues/7/events?per_page=100")
 echo '[{"event":"labeled","id":123,"actor":{"id":45},"label":{"name":"ready"},"created_at":"2026-01-01T10:00:00Z"}]' ;;
 repos/support/issues) echo '{"id":101,"full_name":"support/issues","has_issues":true}' ;;
 repos/support/issues/issues/7) printf '%s' "$DETAILS" ;;
 repos/code/target) echo '{"id":202,"full_name":"code/target","has_issues":false,"default_branch":"release/v1"}' ;;
 repos/code/target/branches/release%2Fv1) printf '%s' "$BRANCH" ;;
 repos/code/target/branches/release%2F1.2) printf '%s' "$RELEASE" ;;
 repos/code/target/branches/missing) echo 'gh: Not Found (HTTP 404)' >&2; exit 1 ;;
 *) exit 1 ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	const details = `{"number":7,"repository_url":"https://api.github.com/repos/support/issues","state":"open","labels":[{"name":"ready"}],"title":"Task","body":"Text\n## Acceptance Criteria\n- pass\n## Notes\nignore"}`
	const sha = "1234567890abcdef1234567890abcdef12345678"
	const branch = `{"name":"release/v1","commit":{"sha":"` + sha + `"}}`
	t.Setenv("DETAILS", details)
	t.Setenv("BRANCH", branch)
	cfg := watchConfig()
	cfg.Repository = config.Repository{Type: "github", Name: "code/target"}
	cfg.Storage = config.Storage{Type: "sqlite", Path: filepath.Join(dir, "tasks.db")}
	p, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	policy, err := planning.NewPolicy("ready", []string{"45"})
	if err != nil {
		t.Fatal(err)
	}
	w, err := watcher.New(p.Issues, policy)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	scan := w.Scan(ctx)
	if scan.Err != nil || len(scan.Candidates) != 1 {
		t.Fatalf("scan=%+v", scan)
	}
	storage, err := p.Storage.Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer storage.Close()
	taskService, err := taskapp.New(p.Issues, p.Repository, policy, storage.Tasks())
	if err != nil {
		t.Fatal(err)
	}
	got, verified, err := taskService.CaptureSnapshot(ctx, scan.Candidates[0])
	want := task.Snapshot{
		Key:   task.Key{Issue: issue.Ref{Source: "github.com", ProjectID: "101", ID: "7"}, Repository: repository.Ref{Source: "github.com", ID: "202"}, ApprovalEventID: "123"},
		Title: "Task", Body: "Text\n## Acceptance Criteria\n- pass\n## Notes\nignore", AcceptanceCriteria: "",
		TargetBranch: "release/v1", RepositoryRevision: sha,
	}
	if err != nil || !verified || got != want {
		t.Fatalf("got %+v verified=%v err=%v", got, verified, err)
	}
	t.Run("queue verified candidate", func(t *testing.T) {
		for _, tc := range []struct {
			body string
			want taskapp.EnqueueResult
		}{
			{details, taskapp.Queued},
			{details, taskapp.Duplicate},
			{strings.Replace(details, "- pass", "- changed", 1), taskapp.ReapprovalRequired},
		} {
			t.Setenv("DETAILS", tc.body)
			result, err := taskService.Enqueue(ctx, scan.Candidates[0])
			if err != nil || result != tc.want {
				t.Fatalf("got %q err=%v want %q", result, err, tc.want)
			}
		}
		saved, err := storage.Tasks().Snapshot(ctx, want.Key)
		if err != nil || saved != want {
			t.Fatalf("saved=%+v err=%v", saved, err)
		}
		edited, err := taskService.ValidateForPlanning(ctx, want.Key, time.Minute)
		if err != nil || edited != (taskapp.PlanningValidation{Status: taskapp.PlanningReapprovalRequired}) {
			t.Fatalf("edited=%+v err=%v", edited, err)
		}
		t.Setenv("DETAILS", details)
		t.Setenv("BRANCH", strings.Replace(branch, sha, strings.Repeat("b", 40), 1))
		ready, err := taskService.ValidateForPlanning(ctx, want.Key, time.Minute)
		if err != nil || ready.Status != taskapp.PlanningReady || ready.Snapshot != want || ready.Lease == nil {
			t.Fatalf("ready=%+v err=%v", ready, err)
		}
		busy, err := taskService.ValidateForPlanning(ctx, want.Key, time.Minute)
		if err != nil || busy != (taskapp.PlanningValidation{Status: taskapp.PlanningSkipped}) {
			t.Fatalf("busy=%+v err=%v", busy, err)
		}
		if ok, err := ready.Lease.Release(ctx); err != nil || !ok {
			t.Fatalf("release=%v err=%v", ok, err)
		}
	})
	for _, tc := range []struct {
		name, branch, reply string
		code                apperrcodes.Code
	}{
		{"configured branch", "release/1.2", `{"name":"release/1.2","commit":{"sha":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}}`, ""},
		{"missing branch", "missing", "", apperrcodes.ResourceUnavailable},
		{"redirected branch", "release/1.2", branch, apperrcodes.InvalidResponse},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("RELEASE", tc.reply)
			custom := cfg
			custom.Repository.Branch = tc.branch
			providers, err := New(custom)
			if err != nil {
				t.Fatal(err)
			}
			service, err := taskapp.New(providers.Issues, providers.Repository, policy, storage.Tasks())
			if err != nil {
				t.Fatal(err)
			}
			snapshot, ok, err := service.CaptureSnapshot(ctx, scan.Candidates[0])
			if tc.code != "" {
				var failure *apperr.Error
				if snapshot != (task.Snapshot{}) || ok || !errors.As(err, &failure) || failure.Code != tc.code {
					t.Fatalf("got %+v ok=%v err=%v", snapshot, ok, err)
				}
				return
			}
			expected := want
			expected.TargetBranch = tc.branch
			expected.RepositoryRevision = strings.Repeat("a", 40)
			if err != nil || !ok || snapshot != expected {
				t.Fatalf("got %+v ok=%v err=%v", snapshot, ok, err)
			}
		})
	}
	for _, tc := range []struct{ name, key, value string }{
		{"wrong issue", "DETAILS", strings.Replace(details, `"number":7`, `"number":8`, 1)},
		{"transferred issue", "DETAILS", strings.Replace(details, "support/issues", "other/issues", 1)},
		{"missing body", "DETAILS", strings.Replace(details, "body", "ignored", 1)},
		{"renamed branch", "BRANCH", strings.Replace(branch, "release/v1", "other", 1)},
		{"short SHA", "BRANCH", strings.Replace(branch, sha, "abc", 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(tc.key, tc.value)
			got, ok, err := taskService.CaptureSnapshot(ctx, scan.Candidates[0])
			var failure *apperr.Error
			if got != (task.Snapshot{}) || ok || !errors.As(err, &failure) || failure.Code != apperrcodes.InvalidResponse {
				t.Fatalf("got %+v ok=%v err=%v", got, ok, err)
			}
		})
	}
}
