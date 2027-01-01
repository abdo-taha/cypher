package sqlite

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/abdo-taha/cypher/internal/application/ports"
)

func TestProviderSharesStorage(t *testing.T) {
	ctx := context.Background()
	p, err := NewProvider(filepath.Join(t.TempDir(), "tasks.db"))
	if err != nil {
		t.Fatal(err)
	}
	var provider ports.StorageProvider = p
	type result struct {
		storage ports.Storage
		err     error
	}
	results := make(chan result, 8)
	for i := 0; i < cap(results); i++ {
		go func() {
			db, err := provider.Open(ctx)
			results <- result{db, err}
		}()
	}
	var shared ports.Storage
	for i := 0; i < cap(results); i++ {
		got := <-results
		if got.err != nil {
			t.Fatal(got.err)
		}
		if shared == nil {
			shared = got.storage
		}
		if got.storage != shared || got.storage.Tasks() != shared.Tasks() {
			t.Fatal("provider opened multiple handles or repositories")
		}
	}
	tasks := shared.Tasks()
	if created, err := tasks.Enqueue(ctx, example()); err != nil || !created {
		t.Fatalf("created=%v err=%v", created, err)
	}
	if err := shared.Close(); err != nil {
		t.Fatal(err)
	}
	if err := shared.Close(); err != nil {
		t.Fatalf("second close: %v", err)
	}
	if _, err := tasks.Enqueue(ctx, example()); err == nil {
		t.Fatal("repository still usable after shutdown")
	}
	if db, err := provider.Open(ctx); err == nil || db != nil {
		t.Fatal("reopened storage after command shutdown")
	}
}

func TestProviderRetriesFailedOpen(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	p, err := NewProvider(filepath.Join(dir, "tasks.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if db, err := p.Open(context.Background()); err == nil || db != nil {
		t.Fatal("expected failure with a file blocking the directory")
	}
	if err := os.Rename(dir, dir+".old"); err != nil {
		t.Fatal(err)
	}
	db, err := p.Open(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
}
