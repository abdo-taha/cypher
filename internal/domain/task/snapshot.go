package task

import (
	"strings"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
	"github.com/abdo-taha/cypher/internal/domain/issue"
)

// Snapshot holds the issue text and repository revision verified at capture.
type Snapshot struct {
	Key                Key
	Title              string
	Body               string
	AcceptanceCriteria string
	TargetBranch       string
	RepositoryRevision string
}

// Validate checks required fields before storage. The caller verifies approval.
func (s Snapshot) Validate() error {
	if err := s.Key.Validate(); err != nil {
		return err
	}
	if strings.TrimSpace(s.Title) == "" || strings.TrimSpace(s.TargetBranch) == "" ||
		strings.TrimSpace(s.RepositoryRevision) == "" {
		return apperr.New(apperrcodes.InvalidConfiguration, "incomplete task snapshot")
	}
	return nil
}

// SameIssueContent compares issue text exactly. Branch and revision changes
// alone do not require reapproval of the issue.
func (s Snapshot) SameIssueContent(other Snapshot) bool {
	return s.IssueContent() == other.IssueContent()
}

// IssueContent returns the exact text verified at capture.
func (s Snapshot) IssueContent() issue.Content {
	return issue.Content{Title: s.Title, Body: s.Body, AcceptanceCriteria: s.AcceptanceCriteria}
}
