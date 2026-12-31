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
	"github.com/abdo-taha/cypher/internal/task"
)

func openStore(t *testing.T, path string) (*sql.DB, *Store) {
	t.Helper()
	db, err := sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	store, err := New(context.Background(), db)
	if err != nil {
		t.Fatal(err)
	}
	return db, store
}

func example() task.Snapshot {
	return task.Snapshot{
		Key:   task.Key{RepositoryID: 12, IssueNumber: 34, LabelEventID: 56},
		Title: "Fix owner's view", Body: "line one\n'); DROP TABLE tasks; --",
		AcceptanceCriteria: "Show all items", DefaultBranch: "main", CommitSHA: "deadbeef",
	}
}

func TestEnqueue(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "tasks.db")
	db, store := openStore(t, path)
	original := example()
	type outcome struct {
		created bool
		err     error
	}
	results := make(chan outcome, 2)
	otherDB, otherStore := openStore(t, path)
	for _, writer := range []*Store{store, otherStore} {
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
		err := db.QueryRow(`SELECT repository_id, issue_number, label_event_id,
			title, body, acceptance_criteria, default_branch, commit_sha, state FROM tasks`).Scan(
			&got.Key.RepositoryID, &got.Key.IssueNumber, &got.Key.LabelEventID,
			&got.Title, &got.Body, &got.AcceptanceCriteria, &got.DefaultBranch, &got.CommitSHA, &gotState)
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
	db, store = openStore(t, path)
	edited := original
	edited.Body = "edited after approval"
	if created, err := store.Enqueue(ctx, edited); err != nil || created {
		t.Fatalf("duplicate created=%v err=%v", created, err)
	}
	check("AwaitingApproval")

	for _, key := range []task.Key{
		{RepositoryID: 13, IssueNumber: 34, LabelEventID: 56},
		{RepositoryID: 12, IssueNumber: 35, LabelEventID: 56},
		{RepositoryID: 12, IssueNumber: 34, LabelEventID: 57},
	} {
		edited.Key = key
		edited.Body, edited.AcceptanceCriteria = "", ""
		if created, err := store.Enqueue(ctx, edited); err != nil || !created {
			t.Fatalf("key=%+v created=%v err=%v", key, created, err)
		}
	}
}

func TestStoreErrors(t *testing.T) {
	ctx := context.Background()
	if _, err := New(ctx, nil); err == nil {
		t.Fatal("accepted a nil database")
	}
	db, store := openStore(t, filepath.Join(t.TempDir(), "tasks.db"))
	for name, invalidate := range map[string]func(*task.Snapshot){
		"missing repository ID":  func(s *task.Snapshot) { s.Key.RepositoryID = 0 },
		"negative issue number":  func(s *task.Snapshot) { s.Key.IssueNumber = -1 },
		"missing label event ID": func(s *task.Snapshot) { s.Key.LabelEventID = 0 },
		"blank title":            func(s *task.Snapshot) { s.Title = " " },
		"missing default branch": func(s *task.Snapshot) { s.DefaultBranch = "" },
		"missing commit SHA":     func(s *task.Snapshot) { s.CommitSHA = "" },
	} {
		t.Run(name, func(t *testing.T) {
			s := example()
			invalidate(&s)
			var appErr *apperr.Error
			if created, err := store.Enqueue(ctx, s); created || !errors.As(err, &appErr) || appErr.Code != apperrcodes.InvalidConfiguration {
				t.Fatalf("invalid snapshot created=%v err=%v", created, err)
			}
		})
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := store.Enqueue(canceled, example()); !errors.Is(err, context.Canceled) {
		t.Fatalf("lost cancellation: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	var appErr *apperr.Error
	if created, err := store.Enqueue(ctx, example()); created || !errors.As(err, &appErr) || appErr.Code != apperrcodes.StorageFailed {
		t.Fatalf("closed database created=%v err=%v", created, err)
	}
}

func TestRejectedInsertDoesNotReserveKey(t *testing.T) {
	ctx := context.Background()
	db, store := openStore(t, filepath.Join(t.TempDir(), "tasks.db"))
	if _, err := db.Exec("CREATE TRIGGER reject_insert BEFORE INSERT ON tasks BEGIN SELECT RAISE(ABORT, 'private'); END"); err != nil {
		t.Fatal(err)
	}
	var appErr *apperr.Error
	if created, err := store.Enqueue(ctx, example()); created || !errors.As(err, &appErr) || appErr.Code != apperrcodes.StorageFailed {
		t.Fatalf("rejected insert created=%v err=%v", created, err)
	}
	if strings.Contains(appErr.Error(), "private") {
		t.Fatal("exposed database diagnostics")
	}
	if _, err := db.Exec("DROP TRIGGER reject_insert"); err != nil {
		t.Fatal(err)
	}
	if created, err := store.Enqueue(ctx, example()); !created || err != nil {
		t.Fatalf("retry created=%v err=%v", created, err)
	}
}
