package sqlite

import (
	"context"
	"database/sql"
	"embed"
	"io/fs"

	"github.com/pressly/goose/v3"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
)

//go:embed migrations/*.sql
var migrations embed.FS

func migrate(ctx context.Context, db *sql.DB, files fs.FS) error {
	dir, err := fs.Sub(files, "migrations")
	if err != nil {
		return storageError(err, "could not load SQLite migrations")
	}
	provider, err := goose.NewProvider(goose.DialectSQLite3, db, dir,
		goose.WithDisableGlobalRegistry(true), goose.WithLogger(goose.NopLogger()))
	if err != nil {
		return storageError(err, "could not initialize SQLite migrations")
	}
	current, target, err := provider.GetVersions(ctx)
	if err != nil {
		return storageError(err, "could not read SQLite schema version")
	}
	if current > target {
		return apperr.New(apperrcodes.StorageFailed, "SQLite schema is newer than this version of Cypher")
	}
	if _, err := provider.Up(ctx); err != nil {
		return storageError(err, "could not migrate SQLite schema")
	}
	return nil
}
