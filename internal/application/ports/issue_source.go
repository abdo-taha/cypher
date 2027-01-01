// Package ports defines shared application dependencies using domain types.
package ports

import (
	"context"

	"github.com/abdo-taha/cypher/internal/domain/approval"
	"github.com/abdo-taha/cypher/internal/domain/issue"
)

// IssueReader reads issues and approval evidence within one tracker scope.
type IssueReader interface {
	HistoryReader
	// OpenIssues lists open issues carrying label, excluding pull requests.
	// Callers cannot assume tracker scope or content is populated.
	OpenIssues(ctx context.Context, label string) ([]issue.Issue, error)
}

// HistoryReader returns fresh evidence in the configured tracker scope.
type HistoryReader interface {
	// ApprovalHistory returns trigger changes for an issue across all actors.
	// Preserve trigger names and opaque event and actor IDs. A partial read
	// must return an error and leave History.Complete false.
	ApprovalHistory(ctx context.Context, id string) (approval.History, error)
}

// SourceValidator checks access before the watcher starts polling.
type SourceValidator interface {
	Validate(ctx context.Context) error
}

// IssueSource combines the capabilities needed to start and run a watcher.
type IssueSource interface {
	IssueReader
	SourceValidator
}

// IssueDetailsReader reads current issue details and fresh evidence in the same scope.
type IssueDetailsReader interface {
	HistoryReader
	// ReadIssue returns current state, labels, full tracker identity and content.
	ReadIssue(ctx context.Context, id string) (issue.Issue, error)
}
