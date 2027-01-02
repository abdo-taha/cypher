package task

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/abdo-taha/cypher/internal/domain/approval"
	"github.com/abdo-taha/cypher/internal/domain/repository"
	"github.com/abdo-taha/cypher/internal/domain/task"
)

type planningLease struct {
	snapshot          task.Snapshot
	nonqueued         bool
	readErr, renewErr error
	renewals, loseAt  int
	cancel            context.CancelFunc
}

func (l *planningLease) ExpiresAt() time.Time { return time.Now().Add(time.Minute) }

func (l *planningLease) QueuedSnapshot(context.Context) (task.Snapshot, bool, error) {
	return l.snapshot, !l.nonqueued, l.readErr
}

func (l *planningLease) Renew(context.Context) (bool, error) {
	l.renewals++
	if l.cancel != nil {
		l.cancel()
	}
	return l.renewals != l.loseAt, l.renewErr
}

func (l *planningLease) Release(context.Context) (bool, error) {
	return false, errors.New("unexpected release of caller's lease")
}

func TestValidateForPlanning(t *testing.T) {
	failed := errors.New("read failed")
	const both = "issue history "
	for _, tc := range []struct {
		name    string
		change  func(*tracker, *planningLease)
		want    planningStatus
		calls   string
		wantErr error
	}{
		{"unchanged", nil, ready, both, nil},
		{"nonqueued", func(_ *tracker, l *planningLease) { l.nonqueued = true }, skipped, "", nil},
		{"other project", func(r *tracker, _ *planningLease) { r.current.ProjectID = "1" }, skipped, "issue ", nil},
		{"other tracker", func(r *tracker, _ *planningLease) { r.current.Source = "other" }, skipped, "issue ", nil},
		{"closed", func(r *tracker, _ *planningLease) { r.current.Open = false }, skipped, both, nil},
		{"label gone", func(r *tracker, _ *planningLease) { r.current.Labels = nil }, skipped, both, nil},
		{"revoked", func(r *tracker, _ *planningLease) { r.history.Events[0].Action = approval.Removed }, skipped, both, nil},
		{"untrusted", func(r *tracker, _ *planningLease) { r.history.Events[0].ActorID = "other" }, skipped, both, nil},
		{"incomplete", func(r *tracker, _ *planningLease) { r.history.Complete = false }, skipped, both, nil},
		{"replaced", func(r *tracker, _ *planningLease) { r.history.Events[0].ID = "evt-2" }, skipped, both, nil},
		{"title", func(r *tracker, _ *planningLease) { r.current.Content.Title += " " }, reapprovalRequired, both, nil},
		{"body", func(r *tracker, _ *planningLease) { r.current.Content.Body = "raw" }, reapprovalRequired, both, nil},
		{"criteria", func(r *tracker, _ *planningLease) { r.current.Content.AcceptanceCriteria = "" }, reapprovalRequired, both, nil},
		{"lost after issue", func(_ *tracker, l *planningLease) { l.loseAt = 1 }, skipped, "issue ", nil},
		{"lost after history", func(_ *tracker, l *planningLease) { l.loseAt = 2 }, skipped, both, nil},
		{"storage error", func(_ *tracker, l *planningLease) { l.readErr = failed }, "", "", failed},
		{"renew error", func(_ *tracker, l *planningLease) { l.renewErr = failed }, "", "issue ", failed},
		{"issue error", func(r *tracker, _ *planningLease) { r.readErr = failed }, "", "issue ", failed},
		{"history error", func(r *tracker, _ *planningLease) { r.historyErr = failed }, "", both, failed},
		{"canceled during renewal", nil, "", "issue ", context.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			r, candidate, policy := fixture(t)
			key := task.Key{Issue: r.current.Ref(), Repository: repository.Ref{Source: "code", ID: "01"}, ApprovalEventID: candidate.Event.ID}
			snapshot := task.Snapshot{Key: key, Title: "Title", Body: " raw\n", AcceptanceCriteria: "- pass", TargetBranch: "stable", RepositoryRevision: "rev-1"}
			lease := &planningLease{snapshot: snapshot}
			if tc.change != nil {
				tc.change(r, lease)
			}
			if tc.wantErr == context.Canceled {
				lease.cancel = cancel
			}
			s, err := New(r, target(func() (repository.Revision, error) {
				t.Fatal("unexpected target read")
				return repository.Revision{}, nil
			}), policy, &fakeTasks{})
			if err != nil {
				t.Fatal(err)
			}
			got, status, err := s.validateForPlanning(ctx, lease)
			var want task.Snapshot
			if tc.want == ready {
				want = snapshot
			}
			if !errors.Is(err, tc.wantErr) || got != want || status != tc.want || r.calls != tc.calls {
				t.Fatalf("snapshot=%+v status=%q err=%v calls=%q", got, status, err, r.calls)
			}
		})
	}
}
