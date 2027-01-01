package github

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
	"github.com/abdo-taha/cypher/internal/application/ports"
	"github.com/abdo-taha/cypher/internal/domain/approval"
	"github.com/abdo-taha/cypher/internal/domain/issue"
	"github.com/abdo-taha/cypher/internal/domain/planning"
)

const added = `[{"event":"labeled","id":11,"actor":{"id":42},"label":{"name":"agent-ready"},"created_at":"2026-01-01T10:00:00Z"}]`
const removed = `[{"event":"unlabeled","id":12,"actor":{"id":42},"label":{"name":"agent-ready"},"created_at":"2026-01-01T10:01:00Z"}]`

func TestMissingActorHasNoID(t *testing.T) {
	event := eventResponse{}.toApprovalEvent(approval.Applied)
	if event.ActorID != "" {
		t.Fatalf("missing actor mapped to %q", event.ActorID)
	}
}

func TestValidatedContent(t *testing.T) {
	row := singleIssueResponse{
		issueResponse: issueResponse{Number: 7, State: "closed", Labels: []labelResponse{}},
		RepositoryURL: "https://api.github.com/repos/Example/Project",
		Title:         "Task", Body: []byte("null"),
	}
	got, err := row.validatedContent("example/project", "7")
	if err != nil || got != (issue.Content{Title: "Task"}) {
		t.Fatalf("null body: got %+v err=%v", got, err)
	}

	for _, tc := range []struct {
		name   string
		change func(*singleIssueResponse)
	}{
		{"unknown state", func(r *singleIssueResponse) { r.State = "unknown" }},
		{"missing labels", func(r *singleIssueResponse) { r.Labels = nil }},
		{"blank title", func(r *singleIssueResponse) { r.Title = "  " }},
		{"non-text body", func(r *singleIssueResponse) { r.Body = []byte("{}") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			invalid := row
			tc.change(&invalid)
			content, err := invalid.validatedContent("example/project", "7")
			var failure *apperr.Error
			if content != (issue.Content{}) || !errors.As(err, &failure) || failure.Code != apperrcodes.InvalidResponse {
				t.Fatalf("got %+v err=%v", content, err)
			}
		})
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
	var source ports.IssueReader = c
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
		i.History, err = source.ApprovalHistory(ctx, i.ID)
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

func TestApprovalHistoryAcrossPages(t *testing.T) {
	const trusted = `[{"event":"labeled","id":13,"actor":{"id":42},"label":{"name":"agent-ready"},"created_at":"2026-01-01T10:02:00Z"}]`
	const untrusted = `[{"event":"labeled","id":14,"actor":{"id":99},"label":{"name":"agent-ready"},"created_at":"2026-01-01T10:02:00Z"}]`
	const unrelated = `[{"event":"unlabeled","id":15,"actor":{"id":99},"label":{"name":"bug"},"created_at":"2026-01-01T10:03:00Z"}]`
	policy, err := planning.NewPolicy("agent-ready", []string{"42"})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, pages, wantID string
		wantAction          approval.Action
		eligible            bool
	}{
		{"revoked", added + removed, "12", approval.Removed, false},
		{"untrusted reapplication", added + removed + untrusted, "14", approval.Applied, false},
		{"tied applications", added + removed + trusted + untrusted, "", 0, false},
		{"fresh approval", added + removed + trusted + unrelated, "13", approval.Applied, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := Client{get: func(context.Context, string) ([]byte, error) { return []byte(tc.pages), nil }}
			history, err := c.ApprovalHistory(context.Background(), "4")
			if err != nil || !history.Complete {
				t.Fatalf("history=%v err=%v", history, err)
			}
			latest, found := history.LatestChange("agent-ready")
			if found != (tc.wantID != "") || latest.ID != tc.wantID || latest.Action != tc.wantAction {
				t.Fatalf("latest=%+v found=%t", latest, found)
			}
			event, eligible := policy.Evaluate(issue.Issue{Open: true, Labels: []string{"agent-ready"}, History: history})
			var want approval.Event
			if tc.eligible {
				want = latest
			}
			if eligible != tc.eligible || event != want {
				t.Fatalf("event=%+v eligible=%t", event, eligible)
			}
		})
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
			h, err := c.ApprovalHistory(context.Background(), "1")
			if err == nil || h.Complete || len(h.Events) > 0 {
				t.Fatalf("partial history returned: %v, %v", h, err)
			}
		})
	}
}

func TestEmptyPage(t *testing.T) {
	c := Client{get: func(context.Context, string) ([]byte, error) { return []byte("[]"), nil }}
	h, err := c.ApprovalHistory(context.Background(), "1")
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
		if _, err := c.ApprovalHistory(context.Background(), id); err == nil {
			t.Errorf("accepted issue ID %q", id)
		}
	}
	for _, id := range []int64{0, -1} {
		if event := (eventResponse{ID: id}).toApprovalEvent(approval.Applied); event.ID != "" {
			t.Errorf("accepted event ID %d", id)
		}
	}
}
