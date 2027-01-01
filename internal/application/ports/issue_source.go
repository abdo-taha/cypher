// Package ports defines shared application dependencies using domain types.
package ports

import (
	"context"

	"github.com/abdo-taha/cypher/internal/domain/issue"
)

// IssueReader reads issues and label changes within one tracker scope.
type IssueReader interface {
	// OpenIssues lists open issues carrying label, excluding pull requests.
	OpenIssues(ctx context.Context, label string) ([]issue.Issue, error)

	// LabelHistory returns all label changes for an issue. A partial read
	// must return an error and leave History.Complete false.
	LabelHistory(ctx context.Context, id string) (issue.History, error)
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
