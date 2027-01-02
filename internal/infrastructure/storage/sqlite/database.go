// Package sqlite implements persistence for Cypher using SQLite.
package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"sync/atomic"

	_ "modernc.org/sqlite" // Register the SQLite driver.

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
	"github.com/abdo-taha/cypher/internal/application/ports"
	"github.com/abdo-taha/cypher/internal/domain/task"
)

// Database provides repositories backed by a single connection pool.
type Database struct {
	db     *sql.DB
	tasks  *TaskRepository
	owned  bool
	closed atomic.Bool
}

var _ ports.Storage = (*Database)(nil)

// New applies migrations to a borrowed handle. Its caller remains responsible
// for configuring and closing the pool.
func New(ctx context.Context, db *sql.DB) (*Database, error) {
	if db == nil {
		return nil, apperr.New(apperrcodes.InvalidConfiguration, "task database is required")
	}
	if err := migrate(ctx, db, migrations); err != nil {
		return nil, err
	}
	return &Database{db: db, tasks: &TaskRepository{db: db}}, nil
}

func (d *Database) Tasks() task.Repository { return d.tasks }

// Open treats path as a filename and applies connection settings on every open.
func Open(ctx context.Context, path string) (*Database, error) {
	if err := validatePath(path); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, storageError(err, "could not resolve SQLite path")
	}
	if err := os.MkdirAll(filepath.Dir(absolute), 0700); err != nil {
		return nil, storageError(err, "could not create SQLite directory")
	}
	uri := url.URL{Scheme: "file", Path: filepath.ToSlash(absolute), RawQuery: "_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)"}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return nil, storageError(err, "could not open SQLite database")
	}
	db.SetMaxOpenConns(1)
	database, err := New(ctx, db)
	if err != nil {
		db.Close()
		return nil, err
	}
	database.owned = true
	return database, nil
}

// Close releases a pool opened by Open. Borrowed pools remain caller-owned.
func (d *Database) Close() error {
	if !d.owned || d.closed.Swap(true) {
		return nil
	}
	if err := d.db.Close(); err != nil {
		return storageError(err, "could not close SQLite database")
	}
	return nil
}

func storageError(err error, message string) error {
	if errors.Is(err, context.Canceled) {
		return context.Canceled
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return context.DeadlineExceeded
	}
	return apperr.New(apperrcodes.StorageFailed, message)
}
