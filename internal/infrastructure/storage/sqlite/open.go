package sqlite

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
	"github.com/abdo-taha/cypher/internal/application/ports"
)

// Database owns the handle opened by Open. New still accepts a borrowed handle.
type Database struct{ *Store }

// Provider holds a validated filename without opening the database.
type Provider struct{ path string }

func NewProvider(path string) (*Provider, error) {
	if err := validatePath(path); err != nil {
		return nil, err
	}
	return &Provider{path: path}, nil
}

func (p *Provider) Open(ctx context.Context) (ports.Storage, error) {
	db, err := Open(ctx, p.path)
	if err != nil {
		return nil, err
	}
	return db, nil
}

func validatePath(path string) error {
	if strings.TrimSpace(path) == "" || strings.ContainsRune(path, 0) {
		return apperr.New(apperrcodes.InvalidConfiguration, "storage.path must be a SQLite file path")
	}
	return nil
}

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
	uri := url.URL{Scheme: "file", Path: filepath.ToSlash(absolute), RawQuery: "_pragma=busy_timeout(5000)"}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return nil, storageError(err, "could not open SQLite database")
	}
	db.SetMaxOpenConns(1)
	store, err := New(ctx, db)
	if err != nil {
		db.Close()
		return nil, err
	}
	return &Database{Store: store}, nil
}

func (d *Database) Close() error {
	if err := d.db.Close(); err != nil {
		return storageError(err, "could not close SQLite database")
	}
	return nil
}
