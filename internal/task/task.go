// Package task describes the input to a planning run.
package task

import (
	"strings"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
)

// Key identifies one approval, even if the repository is renamed.
type Key struct {
	Source       string // Stable provider or installation identifier.
	RepositoryID string
	IssueID      string
	LabelEventID string
}

// Snapshot holds the issue text and repository revision verified at capture.
type Snapshot struct {
	Key                Key
	Title              string
	Body               string
	AcceptanceCriteria string
	DefaultBranch      string
	RepositoryRevision string
}

// Validate checks required fields before storage. The caller verifies approval.
func (s Snapshot) Validate() error {
	if strings.TrimSpace(s.Key.Source) == "" || strings.TrimSpace(s.Key.RepositoryID) == "" ||
		strings.TrimSpace(s.Key.IssueID) == "" || strings.TrimSpace(s.Key.LabelEventID) == "" ||
		strings.TrimSpace(s.Title) == "" || strings.TrimSpace(s.DefaultBranch) == "" ||
		strings.TrimSpace(s.RepositoryRevision) == "" {
		return apperr.New(apperrcodes.InvalidConfiguration, "incomplete task snapshot")
	}
	return nil
}
