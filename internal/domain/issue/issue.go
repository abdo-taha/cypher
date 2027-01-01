// Package issue models issues and their approval history.
package issue

import (
	"slices"

	"github.com/abdo-taha/cypher/internal/domain/approval"
)

// Ref identifies an issue within the tracker scope that assigns its local ID.
type Ref struct {
	Source    string
	ProjectID string
	ID        string
}

// Issue belongs to the scope of the issue source that returned it.
type Issue struct {
	ID          string
	Open        bool
	PullRequest bool
	Labels      []string
	History     approval.History
}

func (i Issue) HasLabel(label string) bool {
	return slices.Contains(i.Labels, label)
}
