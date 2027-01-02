package task

import (
	"context"
	"time"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/domain/task"
)

type planningStatus string

const (
	ready              planningStatus = "READY"
	skipped            planningStatus = "SKIPPED"
	reapprovalRequired planningStatus = "REAPPROVAL_REQUIRED"
)

// validateForPlanning runs under the caller's lease. The caller keeps the
// lease through planning and releases it on every exit.
func (s *Service) validateForPlanning(ctx context.Context, lease task.Lease) (task.Snapshot, planningStatus, error) {
	snapshot, queued, err := s.tasks.QueuedSnapshot(ctx, lease)
	if err != nil {
		return task.Snapshot{}, "", apperr.Wrap(err, "read queued snapshot")
	}
	if err := ctx.Err(); err != nil {
		return task.Snapshot{}, "", err
	}
	if !queued {
		return task.Snapshot{}, skipped, nil
	}

	issueCtx, cancel := context.WithDeadline(ctx, lease.ExpiresAt())
	current, err := s.readIssue(issueCtx, snapshot.Key.Issue.ID)
	cancel()
	if err != nil {
		return task.Snapshot{}, "", err
	}
	if current.Ref() != snapshot.Key.Issue {
		return task.Snapshot{}, skipped, nil
	}
	owned, err := renewForPlanning(ctx, lease)
	if err != nil {
		return task.Snapshot{}, "", err
	}
	if !owned {
		return task.Snapshot{}, skipped, nil
	}

	historyCtx, cancel := context.WithDeadline(ctx, lease.ExpiresAt())
	event, eligible, err := s.checkApproval(historyCtx, current)
	cancel()
	if err != nil {
		return task.Snapshot{}, "", err
	}
	if !eligible || event.ID != snapshot.Key.ApprovalEventID {
		return task.Snapshot{}, skipped, nil
	}
	if current.Content != snapshot.IssueContent() {
		return task.Snapshot{}, reapprovalRequired, nil
	}
	owned, err = renewForPlanning(ctx, lease)
	if err != nil {
		return task.Snapshot{}, "", err
	}
	if !owned {
		return task.Snapshot{}, skipped, nil
	}
	return snapshot, ready, nil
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
