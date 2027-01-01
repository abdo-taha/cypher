package sqlite

import (
	"context"
	"strings"
	"sync"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
	"github.com/abdo-taha/cypher/internal/application/ports"
)

// Provider holds a validated filename without opening the database.
type Provider struct {
	path     string
	mu       sync.Mutex
	database *Database
}

func NewProvider(path string) (*Provider, error) {
	if err := validatePath(path); err != nil {
		return nil, err
	}
	return &Provider{path: path}, nil
}

func (p *Provider) Open(ctx context.Context) (ports.Storage, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if p.database != nil {
		if p.database.closed.Load() {
			return nil, apperr.New(apperrcodes.StorageFailed, "command storage is closed")
		}
		return p.database, nil
	}
	db, err := Open(ctx, p.path)
	if err != nil {
		return nil, err
	}
	p.database = db
	return db, nil
}

func validatePath(path string) error {
	if strings.TrimSpace(path) == "" || strings.ContainsRune(path, 0) {
		return apperr.New(apperrcodes.InvalidConfiguration, "storage.path must be a SQLite file path")
	}
	return nil
}
