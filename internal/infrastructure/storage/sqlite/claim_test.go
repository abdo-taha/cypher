package sqlite

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
	"github.com/abdo-taha/cypher/internal/domain/task"
)

func TestConcurrentClaimSurvivesRestart(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "tasks.db")
	db, first := openTasks(t, path)
	other, second := openTasks(t, path)
	original := example()
	if created, err := first.Enqueue(ctx, original); err != nil || !created {
		t.Fatalf("enqueue=%v err=%v", created, err)
	}

	type outcome struct {
		snapshot task.Snapshot
		claimed  bool
		err      error
	}
	start := make(chan struct{})
	results := make(chan outcome, 2)
	for _, tasks := range []task.Repository{first, second} {
		go func() {
			<-start
			snapshot, claimed, err := tasks.Claim(ctx, original.Key)
			results <- outcome{snapshot, claimed, err}
		}()
	}
	close(start)
	a, b := <-results, <-results
	if !a.claimed {
		a, b = b, a
	}
	if a.err != nil || !a.claimed || a.snapshot != original || b != (outcome{}) {
		t.Fatalf("expected one winner, got %+v and %+v", a, b)
	}

	if err := other.Close(); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, reopened := openTasks(t, path)
	changed := original
	changed.Body = "edit"
	changed.RepositoryRevision = "new tip"
	if created, err := reopened.Enqueue(ctx, changed); err != nil || created {
		t.Fatalf("duplicate=%v err=%v", created, err)
	}
	requireUnclaimed(t, reopened, original.Key)
	var state task.State
	if err := db.QueryRow("SELECT state FROM tasks").Scan(&state); err != nil || state != task.Planning {
		t.Fatalf("state=%q err=%v", state, err)
	}
	if saved, err := reopened.Snapshot(ctx, original.Key); err != nil || saved != original {
		t.Fatalf("saved=%+v err=%v", saved, err)
	}
}

func requireUnclaimed(t *testing.T, tasks task.Repository, key task.Key) {
	t.Helper()
	snapshot, claimed, err := tasks.Claim(context.Background(), key)
	if err != nil || claimed || snapshot != (task.Snapshot{}) {
		t.Fatalf("unexpected claim: %+v claimed=%v err=%v", snapshot, claimed, err)
	}
}

func TestClaimRequiresFullKey(t *testing.T) {
	ctx := context.Background()
	_, tasks := openTasks(t, filepath.Join(t.TempDir(), "tasks.db"))
	original := example()
	requireUnclaimed(t, tasks, original.Key)
	if created, err := tasks.Enqueue(ctx, original); err != nil || !created {
		t.Fatalf("enqueue=%v err=%v", created, err)
	}
	for name, change := range map[string]func(*task.Key){
		"tracker":  func(k *task.Key) { k.Issue.Source = "other" },
		"project":  func(k *task.Key) { k.Issue.ProjectID = "other" },
		"issue":    func(k *task.Key) { k.Issue.ID = "34" },
		"host":     func(k *task.Key) { k.Repository.Source = "other" },
		"target":   func(k *task.Key) { k.Repository.ID = "12" },
		"approval": func(k *task.Key) { k.ApprovalEventID = "56" },
	} {
		t.Run(name, func(t *testing.T) {
			next := original
			change(&next.Key)
			next.Title = name
			if created, err := tasks.Enqueue(ctx, next); err != nil || !created {
				t.Fatalf("enqueue=%v err=%v", created, err)
			}
			if got, claimed, err := tasks.Claim(ctx, next.Key); err != nil || !claimed || got != next {
				t.Fatalf("got %+v claimed=%v err=%v", got, claimed, err)
			}
		})
	}
	if got, claimed, err := tasks.Claim(ctx, original.Key); err != nil || !claimed || got != original {
		t.Fatalf("original got %+v claimed=%v err=%v", got, claimed, err)
	}
}

func TestClaimRejectsNonQueuedStates(t *testing.T) {
	ctx := context.Background()
	db, tasks := openTasks(t, filepath.Join(t.TempDir(), "tasks.db"))
	original := example()
	if _, err := tasks.Enqueue(ctx, original); err != nil {
		t.Fatal(err)
	}
	for _, state := range []task.State{task.Failed, task.AwaitingApproval, "unknown"} {
		if _, err := db.Exec("UPDATE tasks SET state=?", state); err != nil {
			t.Fatal(err)
		}
		requireUnclaimed(t, tasks, original.Key)
		var got task.State
		if err := db.QueryRow("SELECT state FROM tasks").Scan(&got); err != nil || got != state {
			t.Fatalf("got %q want %q err=%v", got, state, err)
		}
	}
}

func TestClaimFailuresLeaveTaskQueued(t *testing.T) {
	ctx := context.Background()
	db, tasks := openTasks(t, filepath.Join(t.TempDir(), "tasks.db"))
	original := example()
	if _, err := tasks.Enqueue(ctx, original); err != nil {
		t.Fatal(err)
	}
	check := func(ctx context.Context, key task.Key, code apperrcodes.Code) {
		t.Helper()
		snapshot, claimed, err := tasks.Claim(ctx, key)
		if snapshot != (task.Snapshot{}) || claimed {
			t.Fatalf("unexpected claim %+v", snapshot)
		}
		var failure *apperr.Error
		if ctx.Err() != nil {
			if !errors.Is(err, ctx.Err()) {
				t.Fatalf("lost cancellation: %v", err)
			}
		} else if !errors.As(err, &failure) || failure.Code != code || strings.Contains(err.Error(), "private") {
			t.Fatalf("expected safe %s error, got %v", code, err)
		}
		var state task.State
		if err := db.QueryRow("SELECT state FROM tasks").Scan(&state); err != nil || state != task.Queued {
			t.Fatalf("state=%q err=%v", state, err)
		}
	}
	check(ctx, task.Key{}, apperrcodes.InvalidConfiguration)
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	check(canceled, original.Key, "")
	if _, err := db.Exec("UPDATE tasks SET title=''"); err != nil {
		t.Fatal(err)
	}
	check(ctx, original.Key, apperrcodes.StorageFailed)
	if _, err := db.Exec("UPDATE tasks SET title=?", original.Title); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("CREATE TRIGGER reject_claim BEFORE UPDATE ON tasks BEGIN SELECT RAISE(ABORT, 'private'); END"); err != nil {
		t.Fatal(err)
	}
	check(ctx, original.Key, apperrcodes.StorageFailed)
	if _, err := db.Exec("DROP TRIGGER reject_claim"); err != nil {
		t.Fatal(err)
	}
	if got, claimed, err := tasks.Claim(ctx, original.Key); err != nil || !claimed || got != original {
		t.Fatalf("retry got %+v claimed=%v err=%v", got, claimed, err)
	}
}
