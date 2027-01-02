package task

import (
	"context"
	"time"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/domain/task"
)

// Lock acquires a temporary lock without changing the task's workflow state.
func (s *Service) Lock(ctx context.Context, key task.Key, ttl time.Duration) (task.Lease, bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	lease, acquired, err := s.tasks.Lock(ctx, key, ttl)
	if err != nil {
		return nil, false, apperr.Wrap(err, "lock task")
	}
	return lease, acquired, nil
}
