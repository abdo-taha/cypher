// Package bootstrap selects adapters without contacting providers or opening files.
package bootstrap

import (
	"context"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
	"github.com/abdo-taha/cypher/internal/application/ports"
	"github.com/abdo-taha/cypher/internal/config"
	"github.com/abdo-taha/cypher/internal/domain/repository"
	githubissues "github.com/abdo-taha/cypher/internal/infrastructure/source/issue/github"
	githubrepo "github.com/abdo-taha/cypher/internal/infrastructure/source/repository/github"
	"github.com/abdo-taha/cypher/internal/infrastructure/storage/sqlite"
)

// IssueProvider supports both polling and single-issue capture.
type IssueProvider interface {
	ports.IssueSource
	ports.IssueDetailsReader
}

// RepositoryProvider resolves the configured target and reads its revision.
type RepositoryProvider interface {
	ports.RepositorySource
	ports.RevisionReader
}

// Providers returned by New always have callable interfaces. An omitted
// optional provider reports InvalidConfiguration when requested.
type Providers struct {
	Issues     IssueProvider
	Repository RepositoryProvider
	Storage    ports.StorageProvider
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

func issueSource(cfg config.IssueSource) (IssueProvider, error) {
	switch cfg.Type {
	case "github":
		return githubissues.NewClient(cfg.Repository)
	default:
		return nil, invalid("unsupported issue_source.type")
	}
}

func repositorySource(cfg config.Repository) (RepositoryProvider, error) {
	switch cfg.Type {
	case "":
		return missingRepository{}, nil
	case "github":
		client, err := githubrepo.NewClient(cfg.Name, cfg.Branch)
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

func (missingRepository) TargetRevision(context.Context) (repository.Revision, error) {
	return repository.Revision{}, invalid("repository is required")
}

type missingStorage struct{}

func (missingStorage) Open(context.Context) (ports.Storage, error) {
	return nil, invalid("storage is required")
}

func invalid(message string) error { return apperr.New(apperrcodes.InvalidConfiguration, message) }
