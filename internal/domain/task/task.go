// Package task describes the input to a planning run.
package task

import (
	"strings"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
	"github.com/abdo-taha/cypher/internal/domain/issue"
	"github.com/abdo-taha/cypher/internal/domain/repository"
)

// Key identifies one approval for one target, independently of the revision.
type Key struct {
	Issue           issue.Ref
	Repository      repository.Ref
	ApprovalEventID string
}

// Validate requires all six opaque key components.
func (k Key) Validate() error {
	for _, id := range []string{
		k.Issue.Source, k.Issue.ProjectID, k.Issue.ID,
		k.Repository.Source, k.Repository.ID, k.ApprovalEventID,
	} {
		if strings.TrimSpace(id) == "" {
			return apperr.New(apperrcodes.InvalidConfiguration, "incomplete task key")
		}
	}
	return nil
}
