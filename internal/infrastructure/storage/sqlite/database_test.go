package sqlite

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenOwnsDatabase(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "data #1", "tasks %20.db")
	for _, wantCreated := range []bool{true, false} {
		database, err := Open(ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		var timeout int
		if err := database.db.QueryRow("PRAGMA busy_timeout").Scan(&timeout); err != nil || timeout != 5000 {
			t.Fatalf("timeout=%d err=%v", timeout, err)
		}
		if created, err := database.Tasks().Enqueue(ctx, example()); err != nil || created != wantCreated {
			t.Fatalf("created=%v err=%v", created, err)
		}
		if err := database.Close(); err != nil {
			t.Fatal(err)
		}
		if err := database.db.Ping(); err == nil {
			t.Fatal("database still open")
		}
		if _, err := os.Stat(path); err != nil {
			t.Fatal(err)
		}
	}
}

func TestBorrowedPoolRemainsOpen(t *testing.T) {
	ctx := context.Background()
	pool := openDB(t, filepath.Join(t.TempDir(), "tasks.db"))
	db, err := New(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	if db.tasks.db != pool {
		t.Fatal("task repository uses a different pool")
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	if err := pool.PingContext(ctx); err != nil {
		t.Fatalf("borrowed pool closed: %v", err)
	}
}
