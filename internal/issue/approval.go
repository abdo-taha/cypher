// Package issue evaluates whether a GitHub issue qualifies for planning.
package issue

import (
	"slices"
	"time"
)

type Issue struct {
	Open        bool
	PullRequest bool
	Labels      []string
}

type LabelEvent struct {
	ID        int64
	ActorID   int64
	Label     string
	Action    string
	CreatedAt time.Time
}

// History contains only label changes. Complete means all pages were read.
type History struct {
	Events   []LabelEvent
	Complete bool
}

// Approval returns the trusted label event for deduplication. Distinct events
// tied for the latest timestamp cannot establish the order of changes.
func (i Issue) Approval(label string, trustedID int64, history History) (LabelEvent, bool) {
	if !i.Open || i.PullRequest || !history.Complete || trustedID <= 0 ||
		label == "" || !slices.Contains(i.Labels, label) {
		return LabelEvent{}, false
	}

	var latest LabelEvent
	var ambiguous bool
	for _, event := range history.Events {
		if event.Label == "" {
			return LabelEvent{}, false
		}
		if event.Label != label {
			continue
		}
		if event.CreatedAt.IsZero() || event.ID <= 0 {
			return LabelEvent{}, false
		}
		if event.CreatedAt.After(latest.CreatedAt) {
			latest = event
			ambiguous = false
		} else if event.CreatedAt.Equal(latest.CreatedAt) && event != latest {
			ambiguous = true
		}
	}

	if ambiguous || latest.Action != "labeled" || latest.ActorID != trustedID {
		return LabelEvent{}, false
	}
	return latest, true
}
