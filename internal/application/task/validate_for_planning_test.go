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
	renewErr         error
	renewals, loseAt int
	cancel           context.CancelFunc
}

func (l *planningLease) ExpiresAt() time.Time { return time.Now().Add(time.Minute) }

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

type planningFixture struct {
	*tracker
	tasks *fakeTasks
	lease *planningLease
}

func TestValidateForPlanning(t *testing.T) {
	failed := errors.New("read failed")
	const both = "issue history "
	for _, tc := range []struct {
		name    string
		change  func(*planningFixture)
		want    planningStatus
		calls   string
		wantErr error
	}{
		{"unchanged", nil, ready, both, nil},
		{"lease no longer owns a queued task", func(r *planningFixture) { r.tasks.owner = nil }, skipped, "", nil},
		{"other project", func(r *planningFixture) { r.current.ProjectID = "1" }, skipped, "issue ", nil},
		{"other tracker", func(r *planningFixture) { r.current.Source = "other" }, skipped, "issue ", nil},
		{"closed", func(r *planningFixture) { r.current.Open = false }, skipped, both, nil},
		{"label gone", func(r *planningFixture) { r.current.Labels = nil }, skipped, both, nil},
		{"revoked", func(r *planningFixture) { r.history.Events[0].Action = approval.Removed }, skipped, both, nil},
		{"untrusted", func(r *planningFixture) { r.history.Events[0].ActorID = "other" }, skipped, both, nil},
		{"incomplete", func(r *planningFixture) { r.history.Complete = false }, skipped, both, nil},
		{"replaced", func(r *planningFixture) { r.history.Events[0].ID = "evt-2" }, skipped, both, nil},
		{"title", func(r *planningFixture) { r.current.Content.Title += " " }, reapprovalRequired, both, nil},
		{"body", func(r *planningFixture) { r.current.Content.Body = "raw" }, reapprovalRequired, both, nil},
		{"criteria", func(r *planningFixture) { r.current.Content.AcceptanceCriteria = "" }, reapprovalRequired, both, nil},
		{"lost after issue", func(r *planningFixture) { r.lease.loseAt = 1 }, skipped, "issue ", nil},
		{"lost after history", func(r *planningFixture) { r.lease.loseAt = 2 }, skipped, both, nil},
		{"storage error", func(r *planningFixture) { r.tasks.readErr = failed }, "", "", failed},
		{"renew error", func(r *planningFixture) { r.lease.renewErr = failed }, "", "issue ", failed},
		{"issue error", func(r *planningFixture) { r.readErr = failed }, "", "issue ", failed},
		{"history error", func(r *planningFixture) { r.historyErr = failed }, "", both, failed},
		{"canceled during renewal", nil, "", "issue ", context.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			r, candidate, policy := fixture(t)
			key := task.Key{Issue: r.current.Ref(), Repository: repository.Ref{Source: "code", ID: "01"}, ApprovalEventID: candidate.Event.ID}
			snapshot := task.Snapshot{Key: key, Title: "Title", Body: " raw\n", AcceptanceCriteria: "- pass", TargetBranch: "stable", RepositoryRevision: "rev-1"}
			lease := &planningLease{}
			tasks := &fakeTasks{queued: snapshot, owner: lease}
			if tc.change != nil {
				tc.change(&planningFixture{r, tasks, lease})
			}
			if tc.wantErr == context.Canceled {
				lease.cancel = cancel
			}
			s, err := New(r, target(func() (repository.Revision, error) {
				t.Fatal("unexpected target read")
				return repository.Revision{}, nil
			}), policy, tasks)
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
