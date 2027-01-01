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

func TestAdoptUnversionedTasks(t *testing.T) {
	ctx := context.Background()
	db, store := openStore(t, filepath.Join(t.TempDir(), "tasks.db"))
	if created, err := store.Enqueue(ctx, example()); err != nil || !created {
		t.Fatalf("initial task created=%v err=%v", created, err)
	}
	// Reproduce the pre-migration database with an existing task.
	if _, err := db.Exec("DROP TABLE goose_db_version"); err != nil {
		t.Fatal(err)
	}
	store, err := New(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	checkVersion(t, db, 1)
	if created, err := store.Enqueue(ctx, example()); err != nil || created {
		t.Fatalf("duplicate after adoption created=%v err=%v", created, err)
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
