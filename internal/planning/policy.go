// Package planning determines which issues can enter the planning queue.
package planning

import (
	"slices"

	"github.com/abdo-taha/cypher/internal/issue"
)

type Policy struct {
	Label             string
	TrustedLabelerIDs []int64
}

// IsEligibleForPlanning returns the event to use for deduplication if the issue qualifies.
// The caller is responsible for persisting and queueing the task.
func (p Policy) IsEligibleForPlanning(i issue.Issue) (issue.LabelEvent, bool) {
	if !i.Open || i.PullRequest || !i.HasLabel(p.Label) {
		return issue.LabelEvent{}, false
	}
	event, ok := i.LatestLabelEvent(p.Label)
	if !ok || event.Action != "labeled" || !p.trusts(event.ActorID) {
		return issue.LabelEvent{}, false
	}
	return event, true
}

func (p Policy) trusts(actorID int64) bool {
	return actorID > 0 && slices.Contains(p.TrustedLabelerIDs, actorID)
}
