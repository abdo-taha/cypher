package task

import (
	"context"
	"strings"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
	"github.com/abdo-taha/cypher/internal/application/watcher"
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
	if err := ctx.Err(); err != nil {
		return issue.Issue{}, false, err
	}
	current, err := s.issues.ReadIssue(ctx, candidate.IssueID)
	if err != nil {
		return issue.Issue{}, false, apperr.Wrap(err, "read issue")
	}
	if err := ctx.Err(); err != nil {
		return issue.Issue{}, false, err
	}
	if current.ID != candidate.IssueID {
		return issue.Issue{}, false, apperr.New(apperrcodes.InvalidResponse, "unexpected issue identity")
	}
	current.History, err = s.issues.ApprovalHistory(ctx, current.ID)
	if err != nil {
		return issue.Issue{}, false, apperr.Wrap(err, "read approval history")
	}
	if err := ctx.Err(); err != nil {
		return issue.Issue{}, false, err
	}
	event, eligible := s.policy.Evaluate(current)
	return current, eligible && event == candidate.Event, nil
}
