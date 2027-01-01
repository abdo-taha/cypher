package bootstrap

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
	"github.com/abdo-taha/cypher/internal/config"
	"github.com/abdo-taha/cypher/internal/domain/repository"
)

func watchConfig() config.Config {
	return config.Config{IssueSource: config.IssueSource{Type: "github", Repository: "support/issues"}}
}

func requireInvalid(t *testing.T, err error) {
	t.Helper()
	var appErr *apperr.Error
	if !errors.As(err, &appErr) || appErr.Code != apperrcodes.InvalidConfiguration || strings.Contains(err.Error(), "secret") {
		t.Fatalf("expected safe configuration error, got %v", err)
	}
}

func TestRejectInvalidProviders(t *testing.T) {
	for name, change := range map[string]func(*config.Config){
		"unsupported tracker":        func(c *config.Config) { c.IssueSource.Type = "secret" },
		"invalid tracker repository": func(c *config.Config) { c.IssueSource.Repository = "invalid" },
		"unsupported target":         func(c *config.Config) { c.Repository.Type = "secret" },
		"invalid target name":        func(c *config.Config) { c.Repository = config.Repository{Type: "github", Name: "bad"} },
		"unsupported storage":        func(c *config.Config) { c.Storage.Type = "secret" },
		"blank path":                 func(c *config.Config) { c.Storage = config.Storage{Type: "sqlite", Path: "  "} },
	} {
		t.Run(name, func(t *testing.T) {
			cfg := watchConfig()
			change(&cfg)
			p, err := New(cfg)
			requireInvalid(t, err)
			if p != nil {
				t.Fatal("returned partial providers")
			}
		})
	}
}

func TestWatchOnly(t *testing.T) {
	p, err := New(watchConfig())
	if err != nil || p.Issues == nil {
		t.Fatalf("providers=%v err=%v", p, err)
	}
	ref, err := p.Repository.Resolve(context.Background())
	if ref != (repository.Ref{}) {
		t.Fatalf("missing repository returned %+v", ref)
	}
	requireInvalid(t, err)
	db, err := p.Queue(context.Background())
	if db != nil {
		t.Fatal("missing storage returned a queue")
	}
	requireInvalid(t, err)
}

func TestResolveIndependentTarget(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fixture uses a POSIX shell")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	const gh = `#!/bin/sh
[ "$*" = "api --hostname github.com --method GET repos/code/target" ] || exit 1
echo '{"full_name":"code/target","id":123,"has_issues":false}'
`
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte(gh), 0700); err != nil {
		t.Fatal(err)
	}
	cfg := watchConfig()
	cfg.Repository = config.Repository{Type: "github", Name: "code/target"}
	p, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	ref, err := p.Repository.Resolve(context.Background())
	if err != nil || ref != (repository.Ref{Source: "github.com", ID: "123"}) {
		t.Fatalf("target=%+v err=%v", ref, err)
	}
}

func TestStorageOpensOnDemand(t *testing.T) {
	path := filepath.Join(t.TempDir(), "queue", "tasks.db")
	cfg := watchConfig()
	cfg.Storage = config.Storage{Type: "sqlite", Path: path}
	p, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if db, err := p.Queue(ctx); !errors.Is(err, context.Canceled) || db != nil {
		t.Fatalf("canceled open=%v err=%v", db, err)
	}
	if _, err := os.Stat(filepath.Dir(path)); !os.IsNotExist(err) {
		t.Fatalf("unexpected directory: %v", err)
	}
	db, err := p.Queue(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	again, err := p.Queue(context.Background())
	if err != nil || again != db {
		t.Fatalf("queue was not reused: %v", err)
	}
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
}

func TestRetryStorageAfterFailedOpen(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "queue")
	cfg := watchConfig()
	cfg.Storage = config.Storage{Type: "sqlite", Path: filepath.Join(dir, "tasks.db")}
	p, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	// A regular file blocking the directory makes SQLite initialization fail.
	if err := os.WriteFile(dir, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if q, err := p.Queue(context.Background()); q != nil || err == nil {
		t.Fatalf("expected failed open, got queue=%v err=%v", q, err)
	}
	if err := os.Rename(dir, dir+".old"); err != nil {
		t.Fatal(err)
	}
	if q, err := p.Queue(context.Background()); err != nil || q == nil {
		t.Fatalf("retry queue=%v err=%v", q, err)
	}
}
