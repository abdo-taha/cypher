// Package planning determines which issues can enter the planning queue.
package planning

import (
	"slices"
	"strings"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
	"github.com/abdo-taha/cypher/internal/domain/approval"
	"github.com/abdo-taha/cypher/internal/domain/issue"
)

// Policy holds a snapshot of the planning rules. Its zero value rejects all issues.
type Policy struct {
	planningReadyLabel string
	trustedLabelerIDs  []string
}

// NewPolicy copies the trusted IDs so later changes to the input cannot change authorization.
func NewPolicy(planningReadyLabel string, trustedLabelerIDs []string) (Policy, error) {
	if strings.TrimSpace(planningReadyLabel) == "" {
		return Policy{}, apperr.New(apperrcodes.InvalidConfiguration, "a label marking issues ready for planning is required")
	}
	if len(trustedLabelerIDs) == 0 {
		return Policy{}, apperr.New(apperrcodes.InvalidConfiguration, "at least one trusted labeler is required")
	}
	for _, id := range trustedLabelerIDs {
		if strings.TrimSpace(id) == "" {
			return Policy{}, apperr.New(apperrcodes.InvalidConfiguration, "trusted labeler IDs cannot be blank")
		}
	}
	return Policy{planningReadyLabel: planningReadyLabel, trustedLabelerIDs: slices.Clone(trustedLabelerIDs)}, nil
}

func (p Policy) PlanningReadyLabel() string { return p.planningReadyLabel }

// Evaluate returns the event to use for deduplication if the issue qualifies.
// The caller is responsible for persisting and queueing the task.
func (p Policy) Evaluate(i issue.Issue) (approval.Event, bool) {
	if !i.Open || i.PullRequest || !i.HasLabel(p.planningReadyLabel) {
		return approval.Event{}, false
	}
	event, ok := i.History.LatestChange(p.planningReadyLabel)
	if !ok || event.Action != approval.Applied || !p.trusts(event.ActorID) {
		return approval.Event{}, false
	}
	return event, true
}

func (p Policy) trusts(actorID string) bool {
	return slices.Contains(p.trustedLabelerIDs, actorID)
}
