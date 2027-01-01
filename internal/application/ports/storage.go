package ports

import (
	"context"
	"io"

	"github.com/abdo-taha/cypher/internal/domain/task"
)

// Storage gives the command ownership of the queue's lifetime.
type Storage interface {
	task.Queue
	io.Closer
}

// StorageProvider opens a queue on demand. The caller closes it after use.
type StorageProvider interface {
	Open(ctx context.Context) (Storage, error)
}
