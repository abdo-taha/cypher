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

// CanQueue returns the event to use for deduplication if the issue qualifies.
// The caller is responsible for persisting and queueing the task.
func (p Policy) CanQueue(i issue.Issue) (issue.LabelEvent, bool) {
	if !i.Open || i.PullRequest {
		return issue.LabelEvent{}, false
	}
	event, ok := i.CurrentLabelApplication(p.Label)
	if !ok || event.ActorID <= 0 || !slices.Contains(p.TrustedLabelerIDs, event.ActorID) {
		return issue.LabelEvent{}, false
	}
	return event, true
}
