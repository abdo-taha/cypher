package task

import (
	"context"
	"strings"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
	"github.com/abdo-taha/cypher/internal/application/watcher"
	"github.com/abdo-taha/cypher/internal/domain/approval"
	"github.com/abdo-taha/cypher/internal/domain/issue"
	"github.com/abdo-taha/cypher/internal/domain/task"
)

// CaptureSnapshot returns a verified snapshot only while the original approval and
// issue content still match. A stale candidate returns a zero snapshot and false.
func (s *Service) CaptureSnapshot(ctx context.Context, candidate watcher.Candidate) (task.Snapshot, bool, error) {
	if strings.TrimSpace(candidate.IssueID) == "" || strings.TrimSpace(candidate.Event.ID) == "" {
		return task.Snapshot{}, false, apperr.New(apperrcodes.InvalidConfiguration, "issue and approval event IDs are required")
	}
	first, eligible, err := s.readApproved(ctx, candidate)
	if err != nil || !eligible {
		return task.Snapshot{}, false, err
	}

	revision, err := s.target.TargetRevision(ctx)
	if err != nil {
		return task.Snapshot{}, false, apperr.Wrap(err, "read target revision")
	}
	snapshot := task.Snapshot{
		Key:                task.Key{Issue: first.Ref(), Repository: revision.Ref, ApprovalEventID: candidate.Event.ID},
		Title:              first.Content.Title,
		Body:               first.Content.Body,
		AcceptanceCriteria: first.Content.AcceptanceCriteria,
		TargetBranch:       revision.TargetBranch,
		RepositoryRevision: revision.ID,
	}
	if err := snapshot.Validate(); err != nil {
		return task.Snapshot{}, false, err
	}

	current, eligible, err := s.readApproved(ctx, candidate)
	if err != nil || !eligible || current.Ref() != first.Ref() || current.Content != first.Content {
		return task.Snapshot{}, false, err
	}
	return snapshot, true, nil
}

func (s *Service) readApproved(ctx context.Context, candidate watcher.Candidate) (issue.Issue, bool, error) {
	current, err := s.readIssue(ctx, candidate.IssueID)
	if err != nil {
		return issue.Issue{}, false, err
	}
	event, eligible, err := s.readApproval(ctx, current)
	return current, eligible && event == candidate.Event, err
}

func (s *Service) readIssue(ctx context.Context, id string) (issue.Issue, error) {
	if err := ctx.Err(); err != nil {
		return issue.Issue{}, err
	}
	current, err := s.issues.ReadIssue(ctx, id)
	if err != nil {
		return issue.Issue{}, apperr.Wrap(err, "read issue")
	}
	if err := ctx.Err(); err != nil {
		return issue.Issue{}, err
	}
	if current.ID != id {
		return issue.Issue{}, apperr.New(apperrcodes.InvalidResponse, "unexpected issue identity")
	}
	return current, nil
}

func (s *Service) readApproval(ctx context.Context, current issue.Issue) (approval.Event, bool, error) {
	if err := ctx.Err(); err != nil {
		return approval.Event{}, false, err
	}
	history, err := s.issues.ApprovalHistory(ctx, current.ID)
	if err != nil {
		return approval.Event{}, false, apperr.Wrap(err, "read approval history")
	}
	if err := ctx.Err(); err != nil {
		return approval.Event{}, false, err
	}
	current.History = history
	event, eligible := s.policy.Evaluate(current)
	return event, eligible, nil
}
