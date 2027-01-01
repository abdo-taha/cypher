// Package bootstrap selects adapters without contacting providers or opening files.
package bootstrap

import (
	"context"
	"sync"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
	"github.com/abdo-taha/cypher/internal/application/ports"
	"github.com/abdo-taha/cypher/internal/config"
	"github.com/abdo-taha/cypher/internal/domain/repository"
	"github.com/abdo-taha/cypher/internal/domain/task"
	githubissues "github.com/abdo-taha/cypher/internal/infrastructure/source/issue/github"
	githubrepo "github.com/abdo-taha/cypher/internal/infrastructure/source/repository/github"
	"github.com/abdo-taha/cypher/internal/infrastructure/storage/sqlite"
)

// Providers belongs to one command. Close it after all consumers have stopped.
type Providers struct {
	Issues     ports.IssueSource
	Repository ports.RepositorySource
	storage    ports.StorageProvider

	mu     sync.Mutex
	store  ports.Storage
	closed bool
}

// New checks every configured provider before a command starts external work.
func New(cfg config.Config) (*Providers, error) {
	issues, err := issueSource(cfg.IssueSource)
	if err != nil {
		return nil, err
	}
	target, err := repositorySource(cfg.Repository)
	if err != nil {
		return nil, err
	}
	storage, err := storageProvider(cfg.Storage)
	if err != nil {
		return nil, err
	}
	return &Providers{Issues: issues, Repository: target, storage: storage}, nil
}

// Queue opens storage on first use. Services borrow the same queue for the
// command's lifetime. A failed open leaves the provider available for retry.
func (p *Providers) Queue(ctx context.Context) (task.Queue, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if p.closed {
		return nil, apperr.New(apperrcodes.StorageFailed, "command storage is closed")
	}
	if p.store == nil {
		store, err := p.storage.Open(ctx)
		if err != nil {
			return nil, err
		}
		p.store = store
	}
	return p.store, nil
}

// Close releases an opened store exactly once. Read-only commands never open it.
func (p *Providers) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return nil
	}
	p.closed = true
	if p.store == nil {
		return nil
	}
	return p.store.Close()
}

func issueSource(cfg config.IssueSource) (ports.IssueSource, error) {
	switch cfg.Type {
	case "github":
		return githubissues.NewClient(cfg.Repository)
	default:
		return nil, invalid("unsupported issue_source.type")
	}
}

func repositorySource(cfg config.Repository) (ports.RepositorySource, error) {
	switch cfg.Type {
	case "":
		return missingRepository{}, nil
	case "github":
		client, err := githubrepo.NewClient(cfg.Name)
		if err != nil {
			return nil, apperr.Wrap(err, "repository.name")
		}
		return client, nil
	default:
		return nil, invalid("unsupported repository.type")
	}
}

func storageProvider(cfg config.Storage) (ports.StorageProvider, error) {
	switch cfg.Type {
	case "":
		return missingStorage{}, nil
	case "sqlite":
		return sqlite.NewProvider(cfg.Path)
	default:
		return nil, invalid("unsupported storage.type")
	}
}

type missingRepository struct{}

func (missingRepository) Resolve(context.Context) (repository.Ref, error) {
	return repository.Ref{}, invalid("repository is required")
}

type missingStorage struct{}

func (missingStorage) Open(context.Context) (ports.Storage, error) {
	return nil, invalid("storage is required")
}

func invalid(message string) error { return apperr.New(apperrcodes.InvalidConfiguration, message) }
