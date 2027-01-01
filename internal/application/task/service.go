// Package task coordinates task creation using the configured readers.
package task

import (
	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
	"github.com/abdo-taha/cypher/internal/application/ports"
	"github.com/abdo-taha/cypher/internal/domain/planning"
)

type Service struct {
	issues ports.IssueDetailsReader
	target ports.RevisionReader
	policy planning.Policy
}

func New(issues ports.IssueDetailsReader, target ports.RevisionReader, policy planning.Policy) (*Service, error) {
	if ports.Missing(issues) || ports.Missing(target) || policy.PlanningReadyLabel() == "" {
		return nil, apperr.New(apperrcodes.InvalidConfiguration, "capture requires issue and repository readers and a planning policy")
	}
	return &Service{issues: issues, target: target, policy: policy}, nil
}
