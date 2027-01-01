// Package capture verifies an issue and its approval around a target revision read.
package capture

import (
	"context"
	"strings"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
	"github.com/abdo-taha/cypher/internal/application/ports"
	"github.com/abdo-taha/cypher/internal/application/watcher"
	"github.com/abdo-taha/cypher/internal/domain/issue"
	"github.com/abdo-taha/cypher/internal/domain/planning"
	"github.com/abdo-taha/cypher/internal/domain/task"
)

type Service struct {
	issues ports.IssueDetailsReader
	target ports.RevisionReader
	policy planning.Policy
}

func New(issues ports.IssueDetailsReader, target ports.RevisionReader, policy planning.Policy) (*Service, error) {
	if ports.Missing(issues) || ports.Missing(target) || policy.PlanningReadyLabel() == "" {
		return nil, apperr.New(apperrcodes.InvalidConfiguration, "capture requires issue and repository readers and a planning policy")
	}
	return &Service{issues: issues, target: target, policy: policy}, nil
}

// Snapshot returns a verified snapshot only while the original approval and
// issue content still match. A stale candidate returns a zero snapshot and false.
func (s *Service) Snapshot(ctx context.Context, candidate watcher.Candidate) (task.Snapshot, bool, error) {
	if strings.TrimSpace(candidate.IssueID) == "" || strings.TrimSpace(candidate.Event.ID) == "" {
		return task.Snapshot{}, false, apperr.New(apperrcodes.InvalidConfiguration, "issue and approval event IDs are required")
	}
	first, eligible, err := s.readApproved(ctx, candidate)
	if err != nil || !eligible {
		return task.Snapshot{}, false, err
	}

	revision, err := s.target.DefaultRevision(ctx)
	if err != nil {
		return task.Snapshot{}, false, apperr.Wrap(err, "read default revision")
	}
	snapshot := task.Snapshot{
		Key:                task.Key{Issue: first.Ref(), Repository: revision.Ref, ApprovalEventID: candidate.Event.ID},
		Title:              first.Content.Title,
		Body:               first.Content.Body,
		AcceptanceCriteria: first.Content.AcceptanceCriteria,
		DefaultBranch:      revision.DefaultBranch,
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

func (s *Service) readApproved(ctx context.Context, candidate watcher.Candidate) (issue.Details, bool, error) {
	if err := ctx.Err(); err != nil {
		return issue.Details{}, false, err
	}
	details, err := s.issues.ReadIssue(ctx, candidate.IssueID)
	if err != nil {
		return issue.Details{}, false, apperr.Wrap(err, "read issue")
	}
	if err := ctx.Err(); err != nil {
		return issue.Details{}, false, err
	}
	if details.ID != candidate.IssueID {
		return issue.Details{}, false, apperr.New(apperrcodes.InvalidResponse, "unexpected issue identity")
	}
	details.History, err = s.issues.ApprovalHistory(ctx, details.ID)
	if err != nil {
		return issue.Details{}, false, apperr.Wrap(err, "read approval history")
	}
	if err := ctx.Err(); err != nil {
		return issue.Details{}, false, err
	}
	event, eligible := s.policy.Evaluate(details.Issue)
	return details, eligible && event == candidate.Event, nil
}
