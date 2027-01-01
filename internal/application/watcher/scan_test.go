package watcher

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/abdo-taha/cypher/internal/domain/issue"
	"github.com/abdo-taha/cypher/internal/domain/planning"
)

type fakeSource struct {
	validations   int
	validationErr error
	list          func(context.Context, string) ([]issue.Issue, error)
	history       func(context.Context, int) (issue.History, error)
}

func (s *fakeSource) Validate(context.Context) error {
	s.validations++
	return s.validationErr
}

func (s *fakeSource) OpenIssues(ctx context.Context, label string) ([]issue.Issue, error) {
	return s.list(ctx, label)
}

func (s *fakeSource) LabelHistory(ctx context.Context, number int) (issue.History, error) {
	return s.history(ctx, number)
}

func TestScanKeepsEligibleIssuesAfterFailures(t *testing.T) {
	policy, err := planning.NewPolicy("ready", []string{"42"})
	if err != nil {
		t.Fatal(err)
	}
	approved := issue.LabelEvent{ID: 100, ActorID: "42", Label: "ready", Action: "labeled", CreatedAt: time.Unix(123, 0)}
	untrusted := approved
	untrusted.ActorID = "99"
	historyErr := errors.New("history unavailable")
	source := &fakeSource{
		list: func(_ context.Context, label string) ([]issue.Issue, error) {
			if label != "ready" {
				t.Fatalf("unexpected label %q", label)
			}
			var issues []issue.Issue
			for n := 1; n <= 4; n++ {
				issues = append(issues, issue.Issue{Number: n, Open: true, Labels: []string{label}})
			}
			return issues, nil
		},
		history: func(_ context.Context, n int) (issue.History, error) {
			switch n {
			case 1:
				return issue.History{}, historyErr
			case 2:
				return issue.History{Complete: true, Events: []issue.LabelEvent{untrusted}}, nil
			case 3:
				return issue.History{Events: []issue.LabelEvent{approved}}, nil
			default:
				return issue.History{Complete: true, Events: []issue.LabelEvent{approved}}, nil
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
	want := Candidate{IssueNumber: 4, Event: approved}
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
			return []issue.Issue{{Number: 1}, {Number: 2}}, nil
		},
		history: func(context.Context, int) (issue.History, error) {
			calls++
			cancel()
			return issue.History{}, ctx.Err()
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
