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

type Providers struct {
	Issues  watcher.Source
	resolve func(context.Context) (repository.Ref, error)
	open    func(context.Context) (Storage, error)
}

// New checks every configured provider before a command starts external work.
func New(cfg config.Config) (*Providers, error) {
	issues, err := issueSource(cfg.IssueSource)
	if err != nil {
		return nil, err
	}
	p := &Providers{Issues: issues}
	if err := p.configureRepository(cfg.Repository); err != nil {
		return nil, err
	}
	if err := p.configureStorage(cfg.Storage); err != nil {
		return nil, err
	}
	return p, nil
}

func issueSource(cfg config.IssueSource) (watcher.Source, error) {
	switch cfg.Type {
	case "github":
		return githubissues.NewClient(cfg.Repository)
	default:
		return nil, invalid("unsupported issue_source.type")
	}
}

func (p *Providers) configureRepository(cfg config.Repository) error {
	switch cfg.Type {
	case "":
		return nil
	case "github":
		client, err := githubrepo.NewClient(cfg.Name)
		if err != nil {
			return apperr.Wrap(err, "repository.name")
		}
		p.resolve = client.Resolve
		return nil
	default:
		return invalid("unsupported repository.type")
	}
}

func (p *Providers) configureStorage(cfg config.Storage) error {
	switch cfg.Type {
	case "":
		return nil
	case "sqlite":
		if err := sqlite.ValidatePath(cfg.Path); err != nil {
			return err
		}
		p.open = func(ctx context.Context) (Storage, error) {
			db, err := sqlite.Open(ctx, cfg.Path)
			if err != nil {
				return nil, err
			}
			return db, nil
		}
		return nil
	default:
		return invalid("unsupported storage.type")
	}
}

func (p *Providers) ResolveRepository(ctx context.Context) (repository.Ref, error) {
	if p.resolve == nil {
		return repository.Ref{}, invalid("repository is required")
	}
	return p.resolve(ctx)
}

// OpenStorage returns a queue that the caller must close.
func (p *Providers) OpenStorage(ctx context.Context) (Storage, error) {
	if p.open == nil {
		return nil, invalid("storage is required")
	}
	return p.open(ctx)
}

func invalid(message string) error { return apperr.New(apperrcodes.InvalidConfiguration, message) }
