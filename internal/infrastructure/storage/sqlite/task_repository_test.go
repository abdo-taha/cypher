package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
	"github.com/abdo-taha/cypher/internal/domain/issue"
	"github.com/abdo-taha/cypher/internal/domain/repository"
	"github.com/abdo-taha/cypher/internal/domain/task"
)

func openDB(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func openTasks(t *testing.T, path string) (*sql.DB, task.Repository) {
	t.Helper()
	db := openDB(t, path)
	database, err := New(context.Background(), db)
	if err != nil {
		t.Fatal(err)
	}
	return db, database.Tasks()
}

func example() task.Snapshot {
	return task.Snapshot{
		Key: task.Key{
			Issue:           issue.Ref{Source: "tracker.example", ProjectID: "project-7", ID: "0034"},
			Repository:      repository.Ref{Source: "code.example", ID: "0012"},
			ApprovalEventID: "0056",
		},
		Title: "Fix owner's view", Body: "line one\n'); DROP TABLE tasks; --",
		AcceptanceCriteria: "Show all items", TargetBranch: "main", RepositoryRevision: "rev-0012",
	}
}

func TestEnqueue(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "tasks.db")
	db, tasks := openTasks(t, path)
	original := example()
	type outcome struct {
		created bool
		err     error
	}
	results := make(chan outcome, 2)
	otherDB, otherTasks := openTasks(t, path)
	for _, writer := range []task.Repository{tasks, otherTasks} {
		go func() {
			created, err := writer.Enqueue(ctx, original)
			results <- outcome{created, err}
		}()
	}
	a, b := <-results, <-results
	if a.err != nil || b.err != nil || a.created == b.created {
		t.Fatalf("expected one insertion, got %+v and %+v", a, b)
	}

	check := func(state string) {
		t.Helper()
		var count int
		if err := db.QueryRow("SELECT count(*) FROM tasks").Scan(&count); err != nil || count != 1 {
			t.Fatalf("expected one task, got %d, err=%v", count, err)
		}
		var got task.Snapshot
		var gotState string
		err := db.QueryRow(`SELECT issue_source, issue_project_id, issue_id, repository_source, repository_id, approval_event_id,
			title, body, acceptance_criteria, target_branch, repository_revision, state FROM tasks`).Scan(
			&got.Key.Issue.Source, &got.Key.Issue.ProjectID, &got.Key.Issue.ID,
			&got.Key.Repository.Source, &got.Key.Repository.ID, &got.Key.ApprovalEventID,
			&got.Title, &got.Body, &got.AcceptanceCriteria, &got.TargetBranch, &got.RepositoryRevision, &gotState)
		if err != nil {
			t.Fatal(err)
		}
		if got != original || gotState != state {
			t.Fatalf("stored snapshot = %+v, state = %q, want %+v and %q", got, gotState, original, state)
		}
	}
	if err := otherDB.Close(); err != nil {
		t.Fatal(err)
	}
	check("Queued")
	if _, err := db.Exec("UPDATE tasks SET state = 'AwaitingApproval'"); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, tasks = openTasks(t, path)
	edited := original
	edited.Body = "edited after approval"
	edited.TargetBranch = "release/1.2"
	edited.RepositoryRevision = "new-revision"
	if created, err := tasks.Enqueue(ctx, edited); err != nil || created {
		t.Fatalf("duplicate created=%v err=%v", created, err)
	}
	check("AwaitingApproval")
	saved, err := tasks.Snapshot(ctx, original.Key)
	if err != nil || saved != original {
		t.Fatalf("reopened snapshot=%+v err=%v", saved, err)
	}

	for name, change := range map[string]func(*task.Key){
		"different repository source": func(k *task.Key) { k.Repository.Source = "other.example" },
		"different issue project":     func(k *task.Key) { k.Issue.ProjectID = "other" },
		"different issue source":      func(k *task.Key) { k.Issue.Source = "other.example" },
		"repository leading zeros":    func(k *task.Key) { k.Repository.ID = "12" },
		"issue leading zeros":         func(k *task.Key) { k.Issue.ID = "34" },
		"event leading zeros":         func(k *task.Key) { k.ApprovalEventID = "56" },
		"uppercase issue":             func(k *task.Key) { k.Issue.ID = "PROJ-34" },
		"lowercase issue":             func(k *task.Key) { k.Issue.ID = "proj-34" },
		"nonnumeric repository":       func(k *task.Key) { k.Repository.ID = "project-a" },
		"nonnumeric event":            func(k *task.Key) { k.ApprovalEventID = "evt-56" },
	} {
		t.Run(name, func(t *testing.T) {
			edited := original
			change(&edited.Key)
			var failure *apperr.Error
			if got, err := tasks.Snapshot(ctx, edited.Key); got != (task.Snapshot{}) || !errors.As(err, &failure) || failure.Code != apperrcodes.StorageFailed {
				t.Fatalf("missing key returned %+v err=%v", got, err)
			}
			edited.Title = name
			edited.Body, edited.AcceptanceCriteria = "", ""
			if created, err := tasks.Enqueue(ctx, edited); err != nil || !created {
				t.Fatalf("key=%+v created=%v err=%v", edited.Key, created, err)
			}
			if got, err := tasks.Snapshot(ctx, edited.Key); err != nil || got != edited {
				t.Fatalf("got %+v err=%v want %+v", got, err, edited)
			}
		})
	}
}

func TestTaskRepositoryErrors(t *testing.T) {
	ctx := context.Background()
	if _, err := New(ctx, nil); err == nil {
		t.Fatal("accepted a nil database")
	}
	db, tasks := openTasks(t, filepath.Join(t.TempDir(), "tasks.db"))
	invalid := example()
	invalid.Title = " "
	var appErr *apperr.Error
	if created, err := tasks.Enqueue(ctx, invalid); created || !errors.As(err, &appErr) || appErr.Code != apperrcodes.InvalidConfiguration {
		t.Fatalf("invalid snapshot created=%v err=%v", created, err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := tasks.Enqueue(canceled, example()); !errors.Is(err, context.Canceled) {
		t.Fatalf("lost cancellation: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if created, err := tasks.Enqueue(ctx, example()); created || !errors.As(err, &appErr) || appErr.Code != apperrcodes.StorageFailed {
		t.Fatalf("closed database created=%v err=%v", created, err)
	}
}

func TestRejectedInsertDoesNotReserveKey(t *testing.T) {
	ctx := context.Background()
	db, tasks := openTasks(t, filepath.Join(t.TempDir(), "tasks.db"))
	if _, err := db.Exec("CREATE TRIGGER reject_insert BEFORE INSERT ON tasks BEGIN SELECT RAISE(ABORT, 'private'); END"); err != nil {
		t.Fatal(err)
	}
	var appErr *apperr.Error
	if created, err := tasks.Enqueue(ctx, example()); created || !errors.As(err, &appErr) || appErr.Code != apperrcodes.StorageFailed {
		t.Fatalf("rejected insert created=%v err=%v", created, err)
	}
	if strings.Contains(appErr.Error(), "private") {
		t.Fatal("exposed database diagnostics")
	}
	if _, err := db.Exec("DROP TRIGGER reject_insert"); err != nil {
		t.Fatal(err)
	}
	if created, err := tasks.Enqueue(ctx, example()); !created || err != nil {
		t.Fatalf("retry created=%v err=%v", created, err)
	}
}

func TestSnapshotFailures(t *testing.T) {
	ctx := context.Background()
	db, tasks := openTasks(t, filepath.Join(t.TempDir(), "tasks.db"))
	original := example()
	if created, err := tasks.Enqueue(ctx, original); err != nil || !created {
		t.Fatalf("created=%v err=%v", created, err)
	}
	var failure *apperr.Error
	if got, err := tasks.Snapshot(ctx, task.Key{}); got != (task.Snapshot{}) || !errors.As(err, &failure) || failure.Code != apperrcodes.InvalidConfiguration {
		t.Fatalf("invalid key returned %+v err=%v", got, err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if got, err := tasks.Snapshot(canceled, original.Key); got != (task.Snapshot{}) || !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled lookup returned %+v err=%v", got, err)
	}
	if _, err := db.Exec("UPDATE tasks SET target_branch = ''"); err != nil {
		t.Fatal(err)
	}
	if got, err := tasks.Snapshot(ctx, original.Key); got != (task.Snapshot{}) || !errors.As(err, &failure) || failure.Code != apperrcodes.StorageFailed {
		t.Fatalf("invalid row returned %+v err=%v", got, err)
	}
}

func TestQueuedSnapshot(t *testing.T) {
	ctx := context.Background()
	db, tasks := openTasks(t, filepath.Join(t.TempDir(), "tasks.db"))
	original := example()
	if _, err := tasks.Enqueue(ctx, original); err != nil {
		t.Fatal(err)
	}
	check := func(lease task.Lease, want task.Snapshot, queued bool) {
		t.Helper()
		got, ok, err := tasks.QueuedSnapshot(ctx, lease)
		if err != nil || ok != queued || got != want {
			t.Fatalf("snapshot=%+v queued=%v err=%v", got, ok, err)
		}
	}
	check(nil, task.Snapshot{}, false)
	lease := lockTask(t, tasks, original.Key)
	check(lease, original, true)
	if _, err := db.Exec("UPDATE task_leases SET expires_at_ms=0"); err != nil {
		t.Fatal(err)
	}
	check(lease, task.Snapshot{}, false)
	replacement := lockTask(t, tasks, original.Key)
	check(lease, task.Snapshot{}, false)
	check(replacement, original, true)
	if _, err := db.Exec("UPDATE tasks SET state='AwaitingApproval'"); err != nil {
		t.Fatal(err)
	}
	check(replacement, task.Snapshot{}, false)
}
