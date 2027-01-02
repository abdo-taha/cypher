package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
)

func checkVersion(t *testing.T, db *sql.DB, want int) {
	t.Helper()
	var got int
	if err := db.QueryRow("SELECT MAX(version_id) FROM goose_db_version").Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("schema version = %d, want %d", got, want)
	}
}

func legacyDB(t *testing.T) *sql.DB {
	t.Helper()
	db := openDB(t, filepath.Join(t.TempDir(), "tasks.db"))
	const path = "migrations/001_create_tasks.sql"
	sql, err := migrations.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate(context.Background(), db, fstest.MapFS{path: {Data: sql}}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO tasks VALUES
		('github.com','0012','0034','0056','title','body','criteria','main','rev','AwaitingApproval')`); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestUpgradeTaskIdentity(t *testing.T) {
	for _, name := range []string{"v1", "unversioned"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			db := legacyDB(t)
			if name == "unversioned" {
				if _, err := db.Exec("DROP TABLE goose_db_version"); err != nil {
					t.Fatal(err)
				}
			}
			store, err := New(ctx, db)
			if err != nil {
				t.Fatal(err)
			}
			checkVersion(t, db, 4)
			original := example()
			original.Key.Issue.Source = "github.com"
			original.Key.Issue.ProjectID = "0012"
			original.Key.Repository.Source = "github.com"
			if created, err := store.Tasks().Enqueue(ctx, original); err != nil || created {
				t.Fatalf("duplicate created=%v err=%v", created, err)
			}
			var count int
			err = db.QueryRow(`SELECT count(*) FROM tasks WHERE title='title' AND body='body'
				AND acceptance_criteria='criteria' AND target_branch='main'
				AND repository_revision='rev' AND state='AwaitingApproval'
				AND lease_token IS NULL AND lease_until_ms IS NULL`).Scan(&count)
			if err != nil || count != 1 {
				t.Fatalf("preserved tasks=%d err=%v", count, err)
			}
		})
	}
}

func TestUpgradeTargetBranch(t *testing.T) {
	ctx := context.Background()
	db := legacyDB(t)
	files := fstest.MapFS{}
	for _, path := range []string{"migrations/001_create_tasks.sql", "migrations/002_separate_task_identities.sql"} {
		data, err := migrations.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		files[path] = &fstest.MapFile{Data: data}
	}
	if err := migrate(ctx, db, files); err != nil {
		t.Fatal(err)
	}
	checkVersion(t, db, 2)
	if _, err := db.Exec("UPDATE tasks SET default_branch='stable/v1'"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if _, err := New(ctx, db); err != nil {
			t.Fatal(err)
		}
		checkVersion(t, db, 4)
	}
	var branch string
	if err := db.QueryRow("SELECT target_branch FROM tasks WHERE repository_revision='rev' AND state='AwaitingApproval'").Scan(&branch); err != nil || branch != "stable/v1" {
		t.Fatalf("branch=%q err=%v", branch, err)
	}
}

func TestAmbiguousIdentityRollsBackUpgrade(t *testing.T) {
	db := legacyDB(t)
	if _, err := db.Exec(`INSERT INTO tasks SELECT 'unknown',repository_id,issue_id,label_event_id,
		title,body,acceptance_criteria,default_branch,repository_revision,state FROM tasks`); err != nil {
		t.Fatal(err)
	}
	var appErr *apperr.Error
	if store, err := New(context.Background(), db); store != nil || !errors.As(err, &appErr) || appErr.Code != apperrcodes.StorageFailed {
		t.Fatalf("ambiguous upgrade store=%v err=%v", store, err)
	}
	checkVersion(t, db, 1)
	var count int
	if err := db.QueryRow("SELECT count(*) FROM tasks WHERE label_event_id='0056'").Scan(&count); err != nil || count != 2 {
		t.Fatalf("original rows=%d err=%v", count, err)
	}
}

func TestRejectIncompatiblePrototype(t *testing.T) {
	db := openDB(t, filepath.Join(t.TempDir(), "tasks.db"))
	if _, err := db.Exec("CREATE TABLE tasks (issue_number INTEGER, commit_sha TEXT)"); err != nil {
		t.Fatal(err)
	}
	var appErr *apperr.Error
	if store, err := New(context.Background(), db); store != nil || !errors.As(err, &appErr) || appErr.Code != apperrcodes.StorageFailed {
		t.Fatalf("incompatible schema returned store=%v err=%v", store, err)
	}
	checkVersion(t, db, 0)
}

func TestMigrationRollbackAndRetry(t *testing.T) {
	ctx := context.Background()
	db := openDB(t, filepath.Join(t.TempDir(), "tasks.db"))
	files := fstest.MapFS{
		"migrations/001_create.sql":  {Data: []byte("-- +goose Up\nCREATE TABLE items (id INTEGER);\nINSERT INTO items VALUES (42);")},
		"migrations/002_upgrade.sql": {Data: []byte("-- +goose Up\nALTER TABLE items ADD COLUMN name TEXT;\nINSERT INTO private_table VALUES (1);")},
	}
	err := migrate(ctx, db, files)
	var appErr *apperr.Error
	if !errors.As(err, &appErr) || appErr.Code != apperrcodes.StorageFailed || strings.Contains(err.Error(), "private_table") {
		t.Fatalf("expected safe migration failure, got %v", err)
	}
	checkVersion(t, db, 1)

	// Retrying the same ALTER succeeds only if the failed migration rolled back.
	files["migrations/002_upgrade.sql"].Data = []byte("-- +goose Up\nALTER TABLE items ADD COLUMN name TEXT DEFAULT 'saved';")
	for i := 0; i < 2; i++ {
		if err := migrate(ctx, db, files); err != nil {
			t.Fatal(err)
		}
	}
	checkVersion(t, db, 2)
	var name string
	if err := db.QueryRow("SELECT name FROM items WHERE id = 42").Scan(&name); err != nil || name != "saved" {
		t.Fatalf("upgraded row name=%q err=%v", name, err)
	}

	delete(files, "migrations/002_upgrade.sql")
	if err := migrate(ctx, db, files); !errors.As(err, &appErr) || appErr.Code != apperrcodes.StorageFailed {
		t.Fatalf("newer database returned %v", err)
	}
	checkVersion(t, db, 2)
}

func TestCanceledMigration(t *testing.T) {
	db := openDB(t, filepath.Join(t.TempDir(), "tasks.db"))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := New(ctx, db); !errors.Is(err, context.Canceled) {
		t.Fatalf("lost cancellation: %v", err)
	}
}
