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

// Content preserves the text observed at one point in time.
type Content struct {
	Title              string
	Body               string
	AcceptanceCriteria string
}

// Details adds stable tracker scope and content to a single issue read.
type Details struct {
	Issue
	Source    string
	ProjectID string
	Content   Content
}

func (d Details) Ref() Ref {
	return Ref{Source: d.Source, ProjectID: d.ProjectID, ID: d.ID}
}
