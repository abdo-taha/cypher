package task

import (
	"context"
	"errors"
	"time"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/domain/task"
)

type PlanningStatus string

const (
	PlanningReady              PlanningStatus = "READY"
	PlanningSkipped            PlanningStatus = "SKIPPED"
	PlanningReapprovalRequired PlanningStatus = "REAPPROVAL_REQUIRED"
)

// PlanningValidation carries the original input and its live lease only on success.
type PlanningValidation struct {
	Status   PlanningStatus
	Snapshot task.Snapshot
	Lease    task.Lease
}

// ValidateForPlanning checks one queued task without changing its state.
// On PlanningReady the caller owns the lease and must renew and release it.
// Expiry, loss or release invalidates the result.
func (s *Service) ValidateForPlanning(ctx context.Context, key task.Key, ttl time.Duration) (PlanningValidation, error) {
	lease, acquired, err := s.Lock(ctx, key, ttl)
	if err != nil {
		return PlanningValidation{}, err
	}
	if !acquired {
		return PlanningValidation{Status: PlanningSkipped}, nil
	}
	result, err := s.validateQueuedTask(ctx, key, lease)
	if result.Lease != nil {
		return result, nil
	}

	// Cancellation stops validation but should still free the task promptly.
	cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if _, releaseErr := lease.Release(cleanup); releaseErr != nil {
		return PlanningValidation{}, errors.Join(err, apperr.Wrap(releaseErr, "release task lease"))
	}
	return result, err
}

func (s *Service) validateQueuedTask(ctx context.Context, key task.Key, lease task.Lease) (PlanningValidation, error) {
	skipped := PlanningValidation{Status: PlanningSkipped}
	if err := ctx.Err(); err != nil {
		return PlanningValidation{}, err
	}
	snapshot, queued, err := lease.QueuedSnapshot(ctx)
	if err != nil {
		return PlanningValidation{}, apperr.Wrap(err, "read queued snapshot")
	}
	if err := ctx.Err(); err != nil {
		return PlanningValidation{}, err
	}
	if !queued || snapshot.Key != key || !time.Now().Before(lease.ExpiresAt()) {
		return skipped, nil
	}

	issueCtx, cancel := context.WithDeadline(ctx, lease.ExpiresAt())
	current, err := s.readIssue(issueCtx, key.Issue.ID)
	cancel()
	if err != nil {
		return PlanningValidation{}, err
	}
	if current.Ref() != key.Issue {
		return skipped, nil
	}
	owned, err := renewForPlanning(ctx, lease)
	if err != nil {
		return PlanningValidation{}, err
	}
	if !owned {
		return skipped, nil
	}

	historyCtx, cancel := context.WithDeadline(ctx, lease.ExpiresAt())
	event, eligible, err := s.readApproval(historyCtx, current)
	cancel()
	if err != nil {
		return PlanningValidation{}, err
	}
	if !eligible || event.ID != key.ApprovalEventID {
		return skipped, nil
	}
	if current.Content != snapshot.IssueContent() {
		return PlanningValidation{Status: PlanningReapprovalRequired}, nil
	}
	owned, err = renewForPlanning(ctx, lease)
	if err != nil {
		return PlanningValidation{}, err
	}
	if !owned {
		return skipped, nil
	}
	return PlanningValidation{Status: PlanningReady, Snapshot: snapshot, Lease: lease}, nil
}

func renewForPlanning(ctx context.Context, lease task.Lease) (bool, error) {
	renewed, err := lease.Renew(ctx)
	if err != nil {
		return false, apperr.Wrap(err, "renew task lease")
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	return renewed && time.Now().Before(lease.ExpiresAt()), nil
}
