package watcher

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/abdo-taha/cypher/internal/domain/approval"
	"github.com/abdo-taha/cypher/internal/domain/issue"
	"github.com/abdo-taha/cypher/internal/domain/planning"
)

type fakeSource struct {
	validations   int
	validationErr error
	list          func(context.Context, string) ([]issue.Issue, error)
	history       func(context.Context, string) (approval.History, error)
}

func (s *fakeSource) Validate(context.Context) error {
	s.validations++
	return s.validationErr
}

func (s *fakeSource) OpenIssues(ctx context.Context, label string) ([]issue.Issue, error) {
	return s.list(ctx, label)
}

func (s *fakeSource) ApprovalHistory(ctx context.Context, id string) (approval.History, error) {
	return s.history(ctx, id)
}

func TestScanKeepsEligibleIssuesAfterFailures(t *testing.T) {
	policy, err := planning.NewPolicy("ready", []string{"42"})
	if err != nil {
		t.Fatal(err)
	}
	approved := approval.Event{ID: "evt-0100", ActorID: "42", Trigger: "ready", Action: approval.Applied, CreatedAt: time.Unix(123, 0)}
	untrusted := approved
	untrusted.ActorID = "99"
	historyErr := errors.New("history unavailable")
	source := &fakeSource{
		list: func(_ context.Context, label string) ([]issue.Issue, error) {
			if label != "ready" {
				t.Fatalf("unexpected label %q", label)
			}
			var issues []issue.Issue
			for _, id := range []string{"1", "2", "3", "PROJ-004"} {
				issues = append(issues, issue.Issue{ID: id, Open: true, Labels: []string{label}})
			}
			return issues, nil
		},
		history: func(_ context.Context, id string) (approval.History, error) {
			switch id {
			case "1":
				return approval.History{}, historyErr
			case "2":
				return approval.History{Complete: true, Events: []approval.Event{untrusted}}, nil
			case "3":
				return approval.History{Events: []approval.Event{approved}}, nil
			default:
				return approval.History{Complete: true, Events: []approval.Event{approved}}, nil
			}
		},
	}
	w, err := New(source, policy)
	if err != nil {
		t.Fatal(err)
	}
	result := w.Scan(context.Background())
	if !errors.Is(result.Err, historyErr) || !strings.Contains(result.Err.Error(), "#1") {
		t.Fatalf("lost issue failure: %v", result.Err)
	}
	want := Candidate{IssueID: "PROJ-004", Event: approved}
	if len(result.Candidates) != 1 || result.Candidates[0] != want {
		t.Fatalf("got %v, want %v", result.Candidates, want)
	}
}

func TestScanStopsOnCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls := 0
	s := &fakeSource{
		list: func(context.Context, string) ([]issue.Issue, error) {
			return []issue.Issue{{ID: "1"}, {ID: "2"}}, nil
		},
		history: func(context.Context, string) (approval.History, error) {
			calls++
			cancel()
			return approval.History{}, ctx.Err()
		},
	}
	w := testWatcher(t, s)
	for n := 0; n < 2; n++ {
		if result := w.Scan(ctx); !errors.Is(result.Err, context.Canceled) || len(result.Candidates) != 0 {
			t.Fatalf("got %+v", result)
		}
	}
	if calls != 1 {
		t.Fatalf("history calls = %d", calls)
	}
}
