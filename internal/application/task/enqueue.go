package task

import (
	"context"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/application/watcher"
)

// EnqueueResult describes a completed decision. Errors return the zero value.
type EnqueueResult string

const (
	Queued             EnqueueResult = "QUEUED"
	Duplicate          EnqueueResult = "DUPLICATE"
	Skipped            EnqueueResult = "SKIPPED"
	ReapprovalRequired EnqueueResult = "REAPPROVAL_REQUIRED"
)

// Enqueue captures one candidate and stores it only if verification succeeds.
// The atomic insert decides which snapshot wins across concurrent callers.
func (s *Service) Enqueue(ctx context.Context, candidate watcher.Candidate) (EnqueueResult, error) {
	snapshot, verified, err := s.CaptureSnapshot(ctx, candidate)
	if err != nil {
		return "", err
	}
	if !verified {
		return Skipped, nil
	}

	created, err := s.tasks.Enqueue(ctx, snapshot)
	if err != nil {
		return "", apperr.Wrap(err, "enqueue task")
	}
	if created {
		return Queued, nil
	}

	saved, err := s.tasks.Snapshot(ctx, snapshot.Key)
	if err != nil {
		return "", apperr.Wrap(err, "read original task snapshot")
	}
	if !saved.SameIssueContent(snapshot) {
		return ReapprovalRequired, nil
	}
	return Duplicate, nil
}
