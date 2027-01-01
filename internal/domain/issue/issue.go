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

// Issue belongs to the tracker scope that assigns its ID.
// Listing issues may omit Source, ProjectID and Content. Capture loads them
// with a single-issue read. Approval history is loaded separately.
type Issue struct {
	Source      string
	ProjectID   string
	ID          string
	Open        bool
	PullRequest bool
	Labels      []string
	History     approval.History
	Content     Content
}

func (i Issue) Ref() Ref {
	return Ref{Source: i.Source, ProjectID: i.ProjectID, ID: i.ID}
}

func (i Issue) HasLabel(label string) bool {
	return slices.Contains(i.Labels, label)
}

// Content preserves the text observed at one point in time.
type Content struct {
	Title              string
	Body               string
	AcceptanceCriteria string
}
