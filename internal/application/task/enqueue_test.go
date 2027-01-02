package task

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
	"github.com/abdo-taha/cypher/internal/domain/approval"
	"github.com/abdo-taha/cypher/internal/domain/repository"
	"github.com/abdo-taha/cypher/internal/domain/task"
)

type fakeTasks struct {
	owner              task.Lease
	queued             task.Snapshot
	saved              map[task.Key]task.Snapshot
	insertErr, readErr error
	writes, reads      int
}

func (f *fakeTasks) Enqueue(_ context.Context, snapshot task.Snapshot) (bool, error) {
	f.writes++
	if f.insertErr != nil {
		return false, f.insertErr
	}
	if f.saved == nil {
		f.saved = make(map[task.Key]task.Snapshot)
	}
	if _, found := f.saved[snapshot.Key]; found {
		return false, nil
	}
	f.saved[snapshot.Key] = snapshot
	return true, nil
}

func (f *fakeTasks) Snapshot(_ context.Context, key task.Key) (task.Snapshot, error) {
	f.reads++
	if f.readErr != nil {
		return task.Snapshot{}, f.readErr
	}
	saved, found := f.saved[key]
	if !found {
		return task.Snapshot{}, errors.New("missing snapshot")
	}
	return saved, nil
}

func (f *fakeTasks) QueuedSnapshot(_ context.Context, lease task.Lease) (task.Snapshot, bool, error) {
	if lease == nil || lease != f.owner || f.readErr != nil {
		return task.Snapshot{}, false, f.readErr
	}
	return f.queued, true, nil
}

func (f *fakeTasks) Lock(context.Context, task.Key, time.Duration) (task.Lease, bool, error) {
	return nil, false, errors.New("unexpected lock during enqueue")
}

func TestEnqueue(t *testing.T) {
	r, candidate, policy := fixture(t)
	revision := repository.Revision{Ref: repository.Ref{Source: "code", ID: "01"}, TargetBranch: "main", ID: "rev-1"}
	repo := target(func() (repository.Revision, error) { return revision, nil })
	tasks := &fakeTasks{}
	s, err := New(r, repo, policy, tasks)
	if err != nil {
		t.Fatal(err)
	}
	check := func(want EnqueueResult) {
		t.Helper()
		got, err := s.Enqueue(context.Background(), candidate)
		if err != nil || got != want {
			t.Fatalf("got %q err=%v want %q", got, err, want)
		}
	}
	check(Queued)
	if tasks.reads != 0 {
		t.Fatal("looked up a newly queued task")
	}
	key := task.Key{Issue: r.current.Ref(), Repository: revision.Ref, ApprovalEventID: candidate.Event.ID}
	original := tasks.saved[key]
	if original.Body != r.current.Content.Body || original.RepositoryRevision != revision.ID {
		t.Fatalf("unexpected saved snapshot %+v", original)
	}
	check(Duplicate)
	revision.ID = "rev-2"
	revision.TargetBranch = "next"
	check(Duplicate)
	r.current.Content.Body += " "
	check(ReapprovalRequired)
	if len(tasks.saved) != 1 || tasks.saved[key] != original {
		t.Fatal("changed original task")
	}

	next := candidate.Event
	next.ID = "evt-03"
	next.CreatedAt = next.CreatedAt.Add(time.Second)
	r.history.Events = append(r.history.Events, next)
	check(Skipped)
	candidate.Event = next
	check(Queued)
	if len(tasks.saved) != 2 || tasks.saved[key] != original {
		t.Fatal("fresh approval did not preserve the original")
	}
}

func TestEnqueueUsesEditsMadeDuringRevisionLookup(t *testing.T) {
	r, candidate, policy := fixture(t)
	revision := repository.Revision{Ref: repository.Ref{Source: "code", ID: "01"}, TargetBranch: "main", ID: "rev-1"}
	repo := target(func() (repository.Revision, error) {
		r.current.Content.Title = "Revised title"
		r.current.Content.Body = "Revised body"
		r.current.Content.AcceptanceCriteria = "- revised"
		return revision, nil
	})
	tasks := &fakeTasks{}
	s, err := New(r, repo, policy, tasks)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Enqueue(context.Background(), candidate)
	key := task.Key{Issue: r.current.Ref(), Repository: revision.Ref, ApprovalEventID: candidate.Event.ID}
	if err != nil || got != Queued || tasks.saved[key].IssueContent() != r.current.Content {
		t.Fatalf("got %q err=%v saved=%+v", got, err, tasks.saved[key])
	}
}

func TestEnqueueSkipsUnverifiedCandidates(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*tracker)
	}{
		{"revoked", func(r *tracker) { r.history.Events[0].Action = approval.Removed }},
		{"untrusted", func(r *tracker) { r.history.Events[0].ActorID = "other" }},
		{"incomplete", func(r *tracker) { r.history.Complete = false }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, candidate, policy := fixture(t)
			repo := target(func() (repository.Revision, error) {
				tc.change(r)
				return repository.Revision{Ref: repository.Ref{Source: "code", ID: "01"}, TargetBranch: "main", ID: "rev-1"}, nil
			})
			tasks := &fakeTasks{}
			s, err := New(r, repo, policy, tasks)
			if err != nil {
				t.Fatal(err)
			}
			got, err := s.Enqueue(context.Background(), candidate)
			if err != nil || got != Skipped || tasks.reads != 0 || tasks.writes != 0 {
				t.Fatalf("got %q err=%v tasks=%+v", got, err, tasks)
			}
		})
	}
}

func TestEnqueueFailures(t *testing.T) {
	r, candidate, policy := fixture(t)
	repo := target(func() (repository.Revision, error) {
		return repository.Revision{Ref: repository.Ref{Source: "code", ID: "01"}, TargetBranch: "main", ID: "rev-1"}, nil
	})
	var failure *apperr.Error
	if _, err := New(r, repo, policy, (*fakeTasks)(nil)); !errors.As(err, &failure) || failure.Code != apperrcodes.InvalidConfiguration {
		t.Fatalf("nil repository: %v", err)
	}
	tasks := &fakeTasks{}
	s, err := New(r, repo, policy, tasks)
	if err != nil {
		t.Fatal(err)
	}
	check := func(ctx context.Context, want error, writes, reads int) {
		t.Helper()
		got, err := s.Enqueue(ctx, candidate)
		if got != "" || !errors.Is(err, want) || tasks.writes != writes || tasks.reads != reads {
			t.Fatalf("got %q err=%v tasks=%+v", got, err, tasks)
		}
	}
	ctx := context.Background()
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	check(canceled, context.Canceled, 0, 0)
	r.historyErr = apperr.New(apperrcodes.ServiceUnavailable, "history unavailable")
	check(ctx, r.historyErr, 0, 0)
	r.historyErr = nil
	tasks.insertErr = apperr.New(apperrcodes.StorageFailed, "insert failed")
	check(ctx, tasks.insertErr, 1, 0)
	tasks.insertErr = nil
	if got, err := s.Enqueue(ctx, candidate); got != Queued || err != nil {
		t.Fatalf("retry got %q err=%v", got, err)
	}
	tasks.readErr = apperr.New(apperrcodes.StorageFailed, "lookup failed")
	check(ctx, tasks.readErr, 3, 1)
}
