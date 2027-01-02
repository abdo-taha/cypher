package task

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/abdo-taha/cypher/internal/application/watcher"
	"github.com/abdo-taha/cypher/internal/domain/approval"
	"github.com/abdo-taha/cypher/internal/domain/issue"
	"github.com/abdo-taha/cypher/internal/domain/planning"
	"github.com/abdo-taha/cypher/internal/domain/repository"
	"github.com/abdo-taha/cypher/internal/domain/task"
)

type tracker struct {
	current             issue.Issue
	history             approval.History
	readErr, historyErr error
	calls               string
}

func (r *tracker) ReadIssue(_ context.Context, id string) (issue.Issue, error) {
	r.calls += "issue "
	if id != r.current.ID {
		return issue.Issue{}, errors.New("unexpected issue")
	}
	return r.current, r.readErr
}

func (r *tracker) ApprovalHistory(_ context.Context, id string) (approval.History, error) {
	r.calls += "history "
	if id != r.current.ID {
		return approval.History{}, errors.New("unexpected issue")
	}
	return r.history, r.historyErr
}

type target func() (repository.Revision, error)

func (f target) TargetRevision(context.Context) (repository.Revision, error) { return f() }

func fixture(t *testing.T) (*tracker, watcher.Candidate, planning.Policy) {
	t.Helper()
	policy, err := planning.NewPolicy("ready", []string{"u-01"})
	if err != nil {
		t.Fatal(err)
	}
	event := approval.Event{ID: "evt-02", ActorID: "u-01", Trigger: "ready", Action: approval.Applied, CreatedAt: time.Unix(123, 0)}
	r := &tracker{
		current: issue.Issue{
			ID: "T-007", Open: true, Labels: []string{"ready"},
			Source: "tracker", ProjectID: "0001",
			Content: issue.Content{Title: "Title", Body: " raw\n", AcceptanceCriteria: "- pass"},
		},
		history: approval.History{Complete: true, Events: []approval.Event{event}},
	}
	return r, watcher.Candidate{IssueID: "T-007", Event: event}, policy
}

func TestCaptureSnapshotRechecks(t *testing.T) {
	failed := errors.New("read failed")
	for _, tc := range []struct {
		name     string
		change   func(*tracker)
		verified bool
		wantErr  error
	}{
		{"stable", func(*tracker) {}, true, nil},
		{"different tracker", func(r *tracker) { r.current.Source = "other" }, false, nil},
		{"different project", func(r *tracker) { r.current.ProjectID = "1" }, false, nil},
		{"title edited", func(r *tracker) { r.current.Content.Title += " " }, false, nil},
		{"body edited", func(r *tracker) { r.current.Content.Body = "raw" }, false, nil},
		{"criteria edited", func(r *tracker) { r.current.Content.AcceptanceCriteria = "" }, false, nil},
		{"closed", func(r *tracker) { r.current.Open = false }, false, nil},
		{"pull request", func(r *tracker) { r.current.PullRequest = true }, false, nil},
		{"label missing", func(r *tracker) { r.current.Labels = nil }, false, nil},
		{"incomplete history", func(r *tracker) { r.history.Complete = false }, false, nil},
		{"revoked", func(r *tracker) { r.history.Events[0].Action = approval.Removed }, false, nil},
		{"untrusted", func(r *tracker) { r.history.Events[0].ActorID = "other" }, false, nil},
		{"fresh trusted approval", func(r *tracker) { r.history.Events[0].ID = "evt-03" }, false, nil},
		{"issue failure", func(r *tracker) { r.readErr = failed }, false, failed},
		{"history failure", func(r *tracker) { r.historyErr = failed }, false, failed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, candidate, policy := fixture(t)
			original := r.current.Content
			ref := repository.Ref{Source: "code", ID: "01"}
			repo := target(func() (repository.Revision, error) {
				r.calls += "target "
				tc.change(r)
				return repository.Revision{Ref: ref, TargetBranch: "stable", ID: "rev-001"}, nil
			})
			s, err := New(r, repo, policy, &fakeTasks{})
			if err != nil {
				t.Fatal(err)
			}
			got, verified, err := s.CaptureSnapshot(context.Background(), candidate)
			var want task.Snapshot
			if tc.verified {
				want = task.Snapshot{
					Key:   task.Key{Issue: issue.Ref{Source: "tracker", ProjectID: "0001", ID: "T-007"}, Repository: ref, ApprovalEventID: "evt-02"},
					Title: "Title", Body: " raw\n", AcceptanceCriteria: "- pass", TargetBranch: "stable", RepositoryRevision: "rev-001",
				}
			}
			if !errors.Is(err, tc.wantErr) || verified != tc.verified || got != want {
				t.Fatalf("got %+v verified=%v err=%v", got, verified, err)
			}
			if r.current.Content != original && r.calls != "issue target issue " {
				t.Fatalf("fetched history after content changed: %s", r.calls)
			}
			if tc.verified && r.calls != "issue target issue history " {
				t.Fatal(r.calls)
			}
		})
	}
}

func TestCaptureRejectsCanceledOrStaleCandidate(t *testing.T) {
	r, candidate, policy := fixture(t)
	repo := target(func() (repository.Revision, error) {
		r.calls += "target "
		return repository.Revision{Ref: repository.Ref{Source: "code", ID: "01"}, TargetBranch: "main", ID: "rev-1"}, nil
	})
	s, err := New(r, repo, policy, &fakeTasks{})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := s.CaptureSnapshot(ctx, candidate); !errors.Is(err, context.Canceled) || r.calls != "" {
		t.Fatalf("calls=%s err=%v", r.calls, err)
	}
	candidate.Event.ID = "old"
	if got, ok, err := s.CaptureSnapshot(context.Background(), candidate); ok || err != nil || got != (task.Snapshot{}) {
		t.Fatalf("stale candidate: %+v %v %v", got, ok, err)
	}
}

func TestReaderFailures(t *testing.T) {
	r, candidate, policy := fixture(t)
	failed := errors.New("target unavailable")
	repo := target(func() (repository.Revision, error) { return repository.Revision{}, failed })
	if _, err := New((*tracker)(nil), repo, policy, &fakeTasks{}); err == nil {
		t.Fatal("accepted nil tracker")
	}
	if _, err := New(r, target(nil), policy, &fakeTasks{}); err == nil {
		t.Fatal("accepted nil target")
	}
	if _, err := New(r, repo, planning.Policy{}, &fakeTasks{}); err == nil {
		t.Fatal("accepted empty policy")
	}
	s, err := New(r, repo, policy, &fakeTasks{})
	if err != nil {
		t.Fatal(err)
	}
	if got, ok, err := s.CaptureSnapshot(context.Background(), candidate); ok || got != (task.Snapshot{}) || !errors.Is(err, failed) {
		t.Fatalf("got %+v %v %v", got, ok, err)
	}
}

func TestCanceledDuringRevisionRead(t *testing.T) {
	r, candidate, policy := fixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	repo := target(func() (repository.Revision, error) {
		cancel()
		return repository.Revision{Ref: repository.Ref{Source: "code", ID: "01"}, TargetBranch: "main", ID: "sha-01"}, nil
	})
	s, err := New(r, repo, policy, &fakeTasks{})
	if err != nil {
		t.Fatal(err)
	}
	got, verified, err := s.CaptureSnapshot(ctx, candidate)
	if !errors.Is(err, context.Canceled) || verified || got != (task.Snapshot{}) || r.calls != "issue " {
		t.Fatalf("got %+v verified=%v err=%v calls=%s", got, verified, err, r.calls)
	}
}
