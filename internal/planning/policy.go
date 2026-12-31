// Package planning determines which issues can enter the planning queue.
package planning

import (
	"slices"
	"strconv"
	"strings"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
	"github.com/abdo-taha/cypher/internal/issue"
)

// Policy holds a snapshot of the planning rules. Its zero value rejects all issues.
type Policy struct {
	label             string
	trustedLabelerIDs []string
}

// NewPolicy copies the trusted IDs so later changes to the input cannot change authorization.
func NewPolicy(label string, trustedLabelerIDs []string) (Policy, error) {
	if strings.TrimSpace(label) == "" {
		return Policy{}, apperr.New(apperrcodes.InvalidConfiguration, "planning label is required")
	}
	if len(trustedLabelerIDs) == 0 {
		return Policy{}, apperr.New(apperrcodes.InvalidConfiguration, "at least one trusted labeler is required")
	}
	for _, id := range trustedLabelerIDs {
		n, err := strconv.ParseInt(id, 10, 64)
		if err != nil || n <= 0 || strconv.FormatInt(n, 10) != id {
			return Policy{}, apperr.New(apperrcodes.InvalidConfiguration, "trusted labeler IDs must be positive decimal strings")
		}
	}
	return Policy{label: label, trustedLabelerIDs: slices.Clone(trustedLabelerIDs)}, nil
}

func (p Policy) Label() string { return p.label }

// Evaluate returns the event to use for deduplication if the issue qualifies.
// The caller is responsible for persisting and queueing the task.
func (p Policy) Evaluate(i issue.Issue) (issue.LabelEvent, bool) {
	if !i.Open || i.PullRequest || !i.HasLabel(p.label) {
		return issue.LabelEvent{}, false
	}
	event, ok := i.LatestLabelEvent(p.label)
	if !ok || event.Action != "labeled" || !p.trusts(event.ActorID) {
		return issue.LabelEvent{}, false
	}
	return event, true
}

func (p Policy) trusts(actorID string) bool {
	return slices.Contains(p.trustedLabelerIDs, actorID)
}
