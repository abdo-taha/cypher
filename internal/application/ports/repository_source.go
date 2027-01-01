package ports

import (
	"context"

	"github.com/abdo-taha/cypher/internal/domain/repository"
)

// RepositorySource resolves the configured target independently of the tracker.
type RepositorySource interface {
	Resolve(ctx context.Context) (repository.Ref, error)
}

// RevisionReader identifies the configured target and its exact target branch tip.
type RevisionReader interface {
	TargetRevision(ctx context.Context) (repository.Revision, error)
}
