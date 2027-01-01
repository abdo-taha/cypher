// Package ports defines shared application dependencies using domain types.
package ports

import (
	"context"

	"github.com/abdo-taha/cypher/internal/domain/approval"
	"github.com/abdo-taha/cypher/internal/domain/issue"
)

// IssueReader reads issues and approval evidence within one tracker scope.
type IssueReader interface {
	// OpenIssues lists open issues carrying label, excluding pull requests.
	OpenIssues(ctx context.Context, label string) ([]issue.Issue, error)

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
