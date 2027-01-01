package github

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/abdo-taha/cypher/internal/application/watcher"
	"github.com/abdo-taha/cypher/internal/domain/planning"
)

const added = `[{"event":"labeled","id":11,"actor":{"id":42},"label":{"name":"agent-ready"},"created_at":"2026-01-01T10:00:00Z"}]`
const removed = `[{"event":"unlabeled","id":12,"actor":{"id":42},"label":{"name":"agent-ready"},"created_at":"2026-01-01T10:01:00Z"}]`

func TestMissingActorHasNoID(t *testing.T) {
	event := eventResponse{}.toLabelEvent()
	if event.ActorID != "" {
		t.Fatalf("missing actor mapped to %q", event.ActorID)
	}
}

func TestReadIssuesAndEvaluate(t *testing.T) {
	c, err := NewClient("example/project")
	if err != nil {
		t.Fatal(err)
	}
	c.get = func(_ context.Context, path string) ([]byte, error) {
		switch path {
		case "repos/example/project/issues?state=open&per_page=100&labels=agent-ready":
			return []byte(`[
 {"number":1,"state":"open","pull_request":{},"labels":[{"name":"agent-ready"}]},
 {"number":2,"state":"closed","labels":[{"name":"agent-ready"}]},
 {"number":3,"state":"open","labels":[{"name":"bug"}]},
 {"number":4,"state":"open","labels":[{"name":"agent-ready"}]}]
 [{"number":5,"state":"open","labels":[{"name":"agent-ready"}]}]`), nil
		case "repos/example/project/issues/4/events?per_page=100":
			return []byte(added + `[{"event":"assigned"}]`), nil
		case "repos/example/project/issues/5/events?per_page=100":
			return []byte(added + removed), nil
		default:
			t.Fatalf("unexpected path %s", path)
			return nil, nil
		}
	}
	ctx := context.Background()
	var source watcher.IssueSource = c
	policy, err := planning.NewPolicy("agent-ready", []string{"42"})
	if err != nil {
		t.Fatal(err)
	}
	issues, err := source.OpenIssues(ctx, policy.PlanningReadyLabel())
	if err != nil || len(issues) != 2 || issues[0].ID != "4" || issues[1].ID != "5" {
		t.Fatalf("issues=%v err=%v", issues, err)
	}
	for _, i := range issues {
		if i.History.Complete {
			t.Fatal("history marked complete before loading")
		}
		i.History, err = source.LabelHistory(ctx, i.ID)
		if err != nil {
			t.Fatal(err)
		}
		event, eligible := policy.Evaluate(i)
		if i.ID == "4" && (!eligible || event.ID != "11" || len(i.History.Events) != 1) {
			t.Error("expected only the trusted addition")
		}
		if i.ID == "5" && (eligible || len(i.History.Events) != 2) {
			t.Error("missed removal on second page")
		}
	}
}

func TestRejectPartialHistory(t *testing.T) {
	for _, tc := range []struct {
		name, data string
		err        error
	}{
		{"no response", "", nil},
		{"null page", added + "null", nil},
		{"truncated page", added + "[", nil},
		{"missing action", added + "[{}]", nil},
		{"failed command", added, errors.New("network error")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := Client{get: func(context.Context, string) ([]byte, error) { return []byte(tc.data), tc.err }}
			h, err := c.LabelHistory(context.Background(), "1")
			if err == nil || h.Complete || len(h.Events) > 0 {
				t.Fatalf("partial history returned: %v, %v", h, err)
			}
		})
	}
}

func TestEmptyPage(t *testing.T) {
	c := Client{get: func(context.Context, string) ([]byte, error) { return []byte("[]"), nil }}
	h, err := c.LabelHistory(context.Background(), "1")
	if err != nil || !h.Complete || len(h.Events) != 0 {
		t.Fatalf("history=%v err=%v", h, err)
	}
}

func TestInvalidRepository(t *testing.T) {
	for _, name := range []string{"", "project", "org/.", "org/..", "org/repo/issues", "org/repo?state=all"} {
		if _, err := NewClient(name); err == nil {
			t.Errorf("accepted %q", name)
		}
	}
}

func TestRepositoryNamesWithDots(t *testing.T) {
	for _, name := range []string{"org/.github", "org/my.project"} {
		if _, err := NewClient(name); err != nil {
			t.Errorf("rejected %q: %v", name, err)
		}
	}
}

func TestReadOnlyCommand(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixture uses a POSIX shell")
	}
	dir := t.TempDir()
	script := `#!/bin/sh
[ "$*" = "api --hostname github.com --method GET --paginate repos/example/project/issues?state=open&per_page=100&labels=ready+%26+waiting" ] || exit 1
printf '[]'
`
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	c, err := NewClient("example/project")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.OpenIssues(context.Background(), "ready & waiting"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.OpenIssues(ctx, "agent-ready"); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
}

func TestRejectInvalidIDs(t *testing.T) {
	c := Client{}
	for _, id := range []string{"", "0", "-1", "004", "+4", "PROJ-4", "4/events"} {
		if _, err := c.LabelHistory(context.Background(), id); err == nil {
			t.Errorf("accepted issue ID %q", id)
		}
	}
	for _, id := range []int64{0, -1} {
		if event := (eventResponse{ID: id}).toLabelEvent(); event.ID != "" {
			t.Errorf("accepted event ID %d", id)
		}
	}
}
