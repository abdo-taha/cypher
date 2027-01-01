// Package watcher polls a repository for issues eligible for planning.
package watcher

import (
	"context"

	"github.com/abdo-taha/cypher/internal/domain/issue"
)

// IssueSource reads issues and label changes within one tracker scope.
type IssueSource interface {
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

// Source combines the capabilities needed to start and run a watcher.
type Source interface {
	IssueSource
	SourceValidator
}
