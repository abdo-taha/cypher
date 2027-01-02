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

type planningTasks struct {
	fakeTasks
	lease *planningLease
}

func (p *planningTasks) Lock(_ context.Context, key task.Key, ttl time.Duration) (task.Lease, bool, error) {
	if p.lease.busy {
		return nil, false, nil
	}
	if key != p.lease.snapshot.Key || ttl != time.Minute {
		return nil, false, errors.New("unexpected lock request")
	}
	return p.lease, true, nil
}

type planningLease struct {
	snapshot                      task.Snapshot
	busy, nonqueued               bool
	readErr, renewErr, releaseErr error
	renewals, loseAt, releases    int
	cancel                        context.CancelFunc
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

func (l *planningLease) Release(ctx context.Context) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	l.releases++
	return true, l.releaseErr
}

func TestValidateForPlanning(t *testing.T) {
	failed := errors.New("read failed")
	const both = "issue history "
	for _, tc := range []struct {
		name    string
		change  func(*tracker, *planningLease)
		want    PlanningStatus
		calls   string
		wantErr error
	}{
		{"unchanged", nil, PlanningReady, both, nil},
		{"nonqueued", func(_ *tracker, l *planningLease) { l.nonqueued = true }, PlanningSkipped, "", nil},
		{"other project", func(r *tracker, _ *planningLease) { r.current.ProjectID = "1" }, PlanningSkipped, "issue ", nil},
		{"other tracker", func(r *tracker, _ *planningLease) { r.current.Source = "other" }, PlanningSkipped, "issue ", nil},
		{"closed", func(r *tracker, _ *planningLease) { r.current.Open = false }, PlanningSkipped, both, nil},
		{"label gone", func(r *tracker, _ *planningLease) { r.current.Labels = nil }, PlanningSkipped, both, nil},
		{"revoked", func(r *tracker, _ *planningLease) { r.history.Events[0].Action = approval.Removed }, PlanningSkipped, both, nil},
		{"untrusted", func(r *tracker, _ *planningLease) { r.history.Events[0].ActorID = "other" }, PlanningSkipped, both, nil},
		{"incomplete", func(r *tracker, _ *planningLease) { r.history.Complete = false }, PlanningSkipped, both, nil},
		{"replaced", func(r *tracker, _ *planningLease) { r.history.Events[0].ID = "evt-2" }, PlanningSkipped, both, nil},
		{"title", func(r *tracker, _ *planningLease) { r.current.Content.Title += " " }, PlanningReapprovalRequired, both, nil},
		{"body", func(r *tracker, _ *planningLease) { r.current.Content.Body = "raw" }, PlanningReapprovalRequired, both, nil},
		{"criteria", func(r *tracker, _ *planningLease) { r.current.Content.AcceptanceCriteria = "" }, PlanningReapprovalRequired, both, nil},
		{"lost after issue", func(_ *tracker, l *planningLease) { l.loseAt = 1 }, PlanningSkipped, "issue ", nil},
		{"lost after history", func(_ *tracker, l *planningLease) { l.loseAt = 2 }, PlanningSkipped, both, nil},
		{"storage error", func(_ *tracker, l *planningLease) { l.readErr = failed }, "", "", failed},
		{"renew error", func(_ *tracker, l *planningLease) { l.renewErr = failed }, "", "issue ", failed},
		{"release error", func(_ *tracker, l *planningLease) { l.nonqueued = true; l.releaseErr = failed }, "", "", failed},
		{"issue error", func(r *tracker, _ *planningLease) { r.readErr = failed }, "", "issue ", failed},
		{"history error", func(r *tracker, _ *planningLease) { r.historyErr = failed }, "", both, failed},
		{"canceled during renewal", nil, "", "issue ", context.Canceled},
		{"busy or missing", func(_ *tracker, l *planningLease) { l.busy = true }, PlanningSkipped, "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			r, candidate, policy := fixture(t)
			key := task.Key{Issue: r.current.Ref(), Repository: repository.Ref{Source: "code", ID: "01"}, ApprovalEventID: candidate.Event.ID}
			snapshot := task.Snapshot{Key: key, Title: "Title", Body: " raw\n", AcceptanceCriteria: "- pass", TargetBranch: "stable", RepositoryRevision: "rev-1"}
			lease := &planningLease{snapshot: snapshot}
			tasks := &planningTasks{lease: lease}
			if tc.change != nil {
				tc.change(r, lease)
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
			got, err := s.ValidateForPlanning(ctx, key, time.Minute)
			want := PlanningValidation{Status: tc.want}
			releases := 1
			if tc.want == PlanningReady {
				want.Snapshot = snapshot
				want.Lease = lease
				releases = 0
			}
			if lease.busy {
				releases = 0
			}
			if !errors.Is(err, tc.wantErr) || got != want || r.calls != tc.calls || lease.releases != releases {
				t.Fatalf("result=%+v err=%v calls=%q releases=%d", got, err, r.calls, lease.releases)
			}
		})
	}
}
