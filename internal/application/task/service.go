// Package task coordinates task creation from verified watcher candidates.
package task

import (
	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
	"github.com/abdo-taha/cypher/internal/application/ports"
	"github.com/abdo-taha/cypher/internal/domain/planning"
	"github.com/abdo-taha/cypher/internal/domain/task"
)

type Service struct {
	issues ports.IssueDetailsReader
	target ports.RevisionReader
	policy planning.Policy
	tasks  task.Repository
}

func New(issues ports.IssueDetailsReader, target ports.RevisionReader, policy planning.Policy, tasks task.Repository) (*Service, error) {
	if ports.Missing(issues) || ports.Missing(target) || policy.PlanningReadyLabel() == "" {
		return nil, apperr.New(apperrcodes.InvalidConfiguration, "capture requires issue and repository readers and a planning policy")
	}
	if ports.Missing(tasks) {
		return nil, apperr.New(apperrcodes.InvalidConfiguration, "task repository is required")
	}
	return &Service{issues: issues, target: target, policy: policy, tasks: tasks}, nil
}
