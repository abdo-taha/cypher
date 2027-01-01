// Package task describes the input to a planning run.
package task

import (
	"strings"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
)

// Key identifies one approval, even if the repository is renamed.
type Key struct {
	RepositoryID int64
	IssueNumber  int
	LabelEventID int64
}

// Snapshot holds the issue text and repository revision verified at capture.
type Snapshot struct {
	Key                Key
	Title              string
	Body               string
	AcceptanceCriteria string
	DefaultBranch      string
	CommitSHA          string
}

// Validate checks required fields before storage. The caller verifies approval.
func (s Snapshot) Validate() error {
	if s.Key.RepositoryID <= 0 || s.Key.IssueNumber <= 0 || s.Key.LabelEventID <= 0 ||
		strings.TrimSpace(s.Title) == "" || strings.TrimSpace(s.DefaultBranch) == "" ||
		strings.TrimSpace(s.CommitSHA) == "" {
		return apperr.New(apperrcodes.InvalidConfiguration, "incomplete task snapshot")
	}
	return nil
}
