package task

import (
	"context"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/domain/task"
)

// Claim reserves one queued run by its complete key and returns the original
// snapshot to the winner. A claim still requires fresh approval and content
// checks before a planner can receive the snapshot.
func (s *Service) Claim(ctx context.Context, key task.Key) (task.Snapshot, bool, error) {
	if err := ctx.Err(); err != nil {
		return task.Snapshot{}, false, err
	}
	if err := key.Validate(); err != nil {
		return task.Snapshot{}, false, err
	}
	snapshot, claimed, err := s.tasks.Claim(ctx, key)
	if err != nil {
		return task.Snapshot{}, false, apperr.Wrap(err, "claim task")
	}
	return snapshot, claimed, nil
}
