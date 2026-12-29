// Package issue models GitHub issues and their label history.
package issue

import (
	"slices"
	"time"
)

type Issue struct {
	Open        bool
	PullRequest bool
	Labels      []string
	History     History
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

// CurrentLabelApplication finds the current label event. Distinct events
// tied for the latest timestamp cannot establish the order of changes.
func (i Issue) CurrentLabelApplication(label string) (LabelEvent, bool) {
	if !i.History.Complete ||
		label == "" || !slices.Contains(i.Labels, label) {
		return LabelEvent{}, false
	}

	var latest LabelEvent
	var ambiguous bool
	for _, event := range i.History.Events {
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

	if ambiguous || latest.Action != "labeled" {
		return LabelEvent{}, false
	}
	return latest, true
}
