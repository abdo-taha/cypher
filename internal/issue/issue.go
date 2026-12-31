// Package issue models GitHub issues and their label history.
package issue

import (
	"slices"
	"time"
)

type Issue struct {
	Number      int
	Open        bool
	PullRequest bool
	Labels      []string
	History     History
}

type LabelEvent struct {
	ID        int64
	ActorID   string
	Label     string
	Action    string
	CreatedAt time.Time
}

// History contains only label changes. Complete means all pages were read.
type History struct {
	Events   []LabelEvent
	Complete bool
}

func (i Issue) HasLabel(label string) bool {
	return slices.Contains(i.Labels, label)
}

// LatestLabelEvent returns the most recent addition or removal for label.
// Incomplete, invalid or ambiguous history yields no event.
func (i Issue) LatestLabelEvent(label string) (LabelEvent, bool) {
	if label == "" || !i.History.Complete {
		return LabelEvent{}, false
	}

	latest, found := i.History.findLatestChange(label)
	if !found || i.History.hasConflictingChange(latest) {
		return LabelEvent{}, false
	}
	return latest, true
}

func (h History) findLatestChange(label string) (LabelEvent, bool) {
	var latest LabelEvent
	for _, event := range h.Events {
		// An unnamed event could belong to the requested label.
		if event.Label == "" {
			return LabelEvent{}, false
		}
		if event.Label != label {
			continue
		}
		if event.ID <= 0 || event.CreatedAt.IsZero() {
			return LabelEvent{}, false
		}
		if event.CreatedAt.After(latest.CreatedAt) {
			latest = event
		}
	}
	return latest, latest.ID != 0
}

// Distinct changes at the latest timestamp cannot be reliably ordered.
func (h History) hasConflictingChange(latest LabelEvent) bool {
	for _, event := range h.Events {
		if event.Label == latest.Label && event.CreatedAt.Equal(latest.CreatedAt) && event != latest {
			return true
		}
	}
	return false
}
