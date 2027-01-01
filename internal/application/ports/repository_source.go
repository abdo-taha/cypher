package ports

import (
	"context"

	"github.com/abdo-taha/cypher/internal/domain/repository"
)

// RepositorySource resolves the configured target independently of the tracker.
type RepositorySource interface {
	Resolve(ctx context.Context) (repository.Ref, error)
}
