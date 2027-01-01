// Package bootstrap selects adapters without contacting providers or opening files.
package bootstrap

import (
	"context"
	"io"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
	"github.com/abdo-taha/cypher/internal/application/watcher"
	"github.com/abdo-taha/cypher/internal/config"
	"github.com/abdo-taha/cypher/internal/domain/repository"
	"github.com/abdo-taha/cypher/internal/domain/task"
	githubissues "github.com/abdo-taha/cypher/internal/infrastructure/source/issue/github"
	githubrepo "github.com/abdo-taha/cypher/internal/infrastructure/source/repository/github"
	"github.com/abdo-taha/cypher/internal/infrastructure/storage/sqlite"
)

// Storage gives the command ownership of the queue's lifetime.
type Storage interface {
	task.Queue
	io.Closer
}

// RepositorySource resolves the configured target independently of the tracker.
type RepositorySource interface {
	Resolve(ctx context.Context) (repository.Ref, error)
}

// StorageProvider opens a queue on demand. The caller closes it after use.
type StorageProvider interface {
	Open(ctx context.Context) (Storage, error)
}

// Providers returned by New always have callable interfaces. An omitted
// optional provider reports InvalidConfiguration when requested.
type Providers struct {
	Issues     watcher.Source
	Repository RepositorySource
	Storage    StorageProvider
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
	return &Providers{Issues: issues, Repository: target, Storage: storage}, nil
}

func issueSource(cfg config.IssueSource) (watcher.Source, error) {
	switch cfg.Type {
	case "github":
		return githubissues.NewClient(cfg.Repository)
	default:
		return nil, invalid("unsupported issue_source.type")
	}
}

func repositorySource(cfg config.Repository) (RepositorySource, error) {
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

func storageProvider(cfg config.Storage) (StorageProvider, error) {
	switch cfg.Type {
	case "":
		return missingStorage{}, nil
	case "sqlite":
		if err := sqlite.ValidatePath(cfg.Path); err != nil {
			return nil, err
		}
		return sqliteStorage{path: cfg.Path}, nil
	default:
		return nil, invalid("unsupported storage.type")
	}
}

type sqliteStorage struct{ path string }

func (s sqliteStorage) Open(ctx context.Context) (Storage, error) {
	db, err := sqlite.Open(ctx, s.path)
	if err != nil {
		return nil, err
	}
	return db, nil
}

type missingRepository struct{}

func (missingRepository) Resolve(context.Context) (repository.Ref, error) {
	return repository.Ref{}, invalid("repository is required")
}

type missingStorage struct{}

func (missingStorage) Open(context.Context) (Storage, error) {
	return nil, invalid("storage is required")
}

func invalid(message string) error { return apperr.New(apperrcodes.InvalidConfiguration, message) }
