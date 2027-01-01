package ports

import (
	"context"
	"io"

	"github.com/abdo-taha/cypher/internal/domain/task"
)

// Storage owns the repositories used by one command.
type Storage interface {
	Tasks() task.Repository
	io.Closer
}

// StorageProvider opens storage on demand. Repeated calls in one command
// share the same handle. The command closes it after all consumers stop.
type StorageProvider interface {
	Open(ctx context.Context) (Storage, error)
}
