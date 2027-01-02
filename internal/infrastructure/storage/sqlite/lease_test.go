package sqlite

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
	"github.com/abdo-taha/cypher/internal/domain/task"
)

func lockTask(t *testing.T, tasks task.Repository, key task.Key) task.Lease {
	t.Helper()
	lease, acquired, err := tasks.Lock(context.Background(), key, time.Minute)
	if err != nil || !acquired || lease == nil {
		t.Fatalf("acquired=%v err=%v", acquired, err)
	}
	return lease
}

func requireUnavailable(t *testing.T, tasks task.Repository, key task.Key) {
	t.Helper()
	lease, acquired, err := tasks.Lock(context.Background(), key, time.Minute)
	if err != nil || acquired || lease != nil {
		t.Fatalf("unexpected lock: acquired=%v err=%v", acquired, err)
	}
}

func requireLost(t *testing.T, lease task.Lease) {
	t.Helper()
	ctx := context.Background()
	if got, ok, err := lease.QueuedSnapshot(ctx); err != nil || ok || got != (task.Snapshot{}) {
		t.Fatalf("stale snapshot=%+v queued=%v err=%v", got, ok, err)
	}
	if renewed, err := lease.Renew(ctx); err != nil || renewed {
		t.Fatalf("stale renewal=%v err=%v", renewed, err)
	}
	if released, err := lease.Release(ctx); err != nil || released {
		t.Fatalf("stale release=%v err=%v", released, err)
	}
}

func TestConcurrentTaskLock(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "tasks.db")
	_, first := openTasks(t, path)
	_, second := openTasks(t, path)
	original := example()
	requireUnavailable(t, first, original.Key)
	if _, err := first.Enqueue(ctx, original); err != nil {
		t.Fatal(err)
	}
	type outcome struct {
		lease    task.Lease
		acquired bool
		err      error
	}
	results := make(chan outcome, 2)
	start := make(chan struct{})
	for _, tasks := range []task.Repository{first, second} {
		go func() {
			<-start
			lease, acquired, err := tasks.Lock(ctx, original.Key, time.Minute)
			results <- outcome{lease, acquired, err}
		}()
	}
	close(start)
	winner, other := <-results, <-results
	if !winner.acquired {
		winner, other = other, winner
	}
	if winner.err != nil || !winner.acquired || winner.lease == nil || other != (outcome{}) {
		t.Fatalf("acquired=%v,%v errors=%v,%v", winner.acquired, other.acquired, winner.err, other.err)
	}
	if created, err := second.Enqueue(ctx, original); err != nil || created {
		t.Fatalf("duplicate created=%v err=%v", created, err)
	}
	requireUnavailable(t, second, original.Key)
	if ok, err := winner.lease.Release(ctx); err != nil || !ok {
		t.Fatalf("release=%v err=%v", ok, err)
	}
	next := lockTask(t, second, original.Key)
	requireLost(t, winner.lease)
	requireUnavailable(t, first, original.Key)
	if ok, err := next.Release(ctx); err != nil || !ok {
		t.Fatalf("second release=%v err=%v", ok, err)
	}
}

func TestTaskLeaseExpiryAndRenewal(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "tasks.db")
	db, tasks := openTasks(t, path)
	original := example()
	if _, err := tasks.Enqueue(ctx, original); err != nil {
		t.Fatal(err)
	}
	queued := lockTask(t, tasks, original.Key)
	if _, err := db.Exec("UPDATE task_leases SET expires_at_ms=0"); err != nil {
		t.Fatal(err)
	}
	requireLost(t, queued)
	if _, err := db.Exec("UPDATE tasks SET state='AwaitingApproval'"); err != nil {
		t.Fatal(err)
	}
	lease := lockTask(t, tasks, original.Key)
	if got, ok, err := lease.QueuedSnapshot(ctx); err != nil || ok || got != (task.Snapshot{}) {
		t.Fatalf("nonqueued snapshot=%+v queued=%v err=%v", got, ok, err)
	}
	deadline := lease.ExpiresAt()
	if !deadline.After(time.Now()) {
		t.Fatalf("deadline=%v", deadline)
	}
	other, reopened := openTasks(t, path)
	requireUnavailable(t, reopened, original.Key)
	// Move the stored deadline close to expiry without waiting for a real timeout.
	if _, err := other.Exec("UPDATE task_leases SET expires_at_ms=?", deadline.Add(-30*time.Second).UnixMilli()); err != nil {
		t.Fatal(err)
	}
	if ok, err := lease.Renew(ctx); err != nil || !ok {
		t.Fatalf("renewed=%v err=%v", ok, err)
	}
	var stored int64
	if err := other.QueryRow("SELECT expires_at_ms FROM task_leases").Scan(&stored); err != nil || stored != lease.ExpiresAt().UnixMilli() || lease.ExpiresAt().Before(deadline) {
		t.Fatalf("stored=%d deadline=%v err=%v", stored, lease.ExpiresAt(), err)
	}

	if _, err := other.Exec("UPDATE task_leases SET expires_at_ms=0"); err != nil {
		t.Fatal(err)
	}
	requireLost(t, lease)
	replacement := lockTask(t, reopened, original.Key)
	requireLost(t, lease)
	requireUnavailable(t, tasks, original.Key)
	if ok, err := replacement.Release(ctx); err != nil || !ok {
		t.Fatalf("release=%v err=%v", ok, err)
	}
	var state string
	if err := db.QueryRow("SELECT state FROM tasks WHERE NOT EXISTS (SELECT 1 FROM task_leases)").Scan(&state); err != nil || state != "AwaitingApproval" {
		t.Fatalf("state=%q err=%v", state, err)
	}
	if got, err := tasks.Snapshot(ctx, original.Key); err != nil || got != original {
		t.Fatalf("snapshot=%+v err=%v", got, err)
	}
}

func TestIndependentTaskLocks(t *testing.T) {
	ctx := context.Background()
	_, tasks := openTasks(t, filepath.Join(t.TempDir(), "tasks.db"))
	original := example()
	if _, err := tasks.Enqueue(ctx, original); err != nil {
		t.Fatal(err)
	}
	lockTask(t, tasks, original.Key)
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
			if _, err := tasks.Enqueue(ctx, next); err != nil {
				t.Fatal(err)
			}
			lease := lockTask(t, tasks, next.Key)
			if ok, err := lease.Release(ctx); err != nil || !ok {
				t.Fatalf("release=%v err=%v", ok, err)
			}
			requireUnavailable(t, tasks, original.Key)
		})
	}
}

func TestTaskLockFailures(t *testing.T) {
	ctx := context.Background()
	db, tasks := openTasks(t, filepath.Join(t.TempDir(), "tasks.db"))
	original := example()
	if _, err := tasks.Enqueue(ctx, original); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		key task.Key
		ttl time.Duration
	}{{task.Key{}, time.Minute}, {original.Key, 0}, {original.Key, -time.Second}} {
		lease, ok, err := tasks.Lock(ctx, tc.key, tc.ttl)
		var failure *apperr.Error
		if lease != nil || ok || !errors.As(err, &failure) || failure.Code != apperrcodes.InvalidConfiguration {
			t.Fatalf("invalid lock acquired=%v err=%v", ok, err)
		}
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if lease, ok, err := tasks.Lock(canceled, original.Key, time.Minute); lease != nil || ok || !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled lock acquired=%v err=%v", ok, err)
	}
	lease := lockTask(t, tasks, original.Key)
	if _, err := db.Exec(`
		CREATE TRIGGER reject_update BEFORE UPDATE ON task_leases
		BEGIN SELECT RAISE(ABORT, 'private'); END;
		CREATE TRIGGER reject_delete BEFORE DELETE ON task_leases
		BEGIN SELECT RAISE(ABORT, 'private'); END;`); err != nil {
		t.Fatal(err)
	}
	for _, operation := range []func(context.Context) (bool, error){lease.Renew, lease.Release} {
		var failure *apperr.Error
		if ok, err := operation(ctx); ok || !errors.As(err, &failure) || failure.Code != apperrcodes.StorageFailed || strings.Contains(err.Error(), "private") {
			t.Fatalf("update=%v err=%v", ok, err)
		}
	}
	requireUnavailable(t, tasks, original.Key)
}

func TestAbandonedLeaseExpiresAfterRestart(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "tasks.db")
	db, tasks := openTasks(t, path)
	original := example()
	if _, err := tasks.Enqueue(ctx, original); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	lease, ok, err := tasks.Lock(ctx, original.Key, 25*time.Millisecond)
	if err != nil || !ok || lease == nil {
		t.Fatalf("acquired=%v err=%v", ok, err)
	}
	if lease.ExpiresAt().Before(start.Add(24*time.Millisecond)) || lease.ExpiresAt().After(time.Now().Add(26*time.Millisecond)) {
		t.Fatalf("unexpected deadline %v", lease.ExpiresAt())
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	_, reopened := openTasks(t, path)
	time.Sleep(time.Until(lease.ExpiresAt().Add(5 * time.Millisecond)))
	lockTask(t, reopened, original.Key)
}

func TestLeaseFollowsTaskLifetime(t *testing.T) {
	ctx := context.Background()
	store, err := Open(ctx, filepath.Join(t.TempDir(), "tasks.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	tasks := store.Tasks()
	original := example()
	if _, err := tasks.Enqueue(ctx, original); err != nil {
		t.Fatal(err)
	}
	lease := lockTask(t, tasks, original.Key)
	if _, err := store.db.Exec("DELETE FROM tasks"); err != nil {
		t.Fatal(err)
	}
	requireLost(t, lease)
	requireUnavailable(t, tasks, original.Key)
	if _, err := tasks.Enqueue(ctx, original); err != nil {
		t.Fatal(err)
	}
	lockTask(t, tasks, original.Key)
	requireLost(t, lease)
}
