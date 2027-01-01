// Package approval records changes to planning triggers across all actors.
package approval

import (
	"strings"
	"time"
)

// Action describes a change to a trigger. Applying it conveys no authority.
type Action uint8

const (
	Applied Action = iota + 1
	Removed
)

// Event identifies a tracker change by its opaque event and account IDs.
type Event struct {
	ID        string
	ActorID   string
	Trigger   string
	Action    Action
	CreatedAt time.Time
}

// History contains only trigger changes. Complete means all pages were read.
type History struct {
	Events   []Event
	Complete bool
}

// LatestChange returns the most recent addition or removal for trigger.
// Incomplete, invalid or ambiguous history yields no event.
func (h History) LatestChange(trigger string) (Event, bool) {
	if strings.TrimSpace(trigger) == "" || !h.Complete {
		return Event{}, false
	}

	latest, found := h.findLatestChange(trigger)
	if !found || h.hasConflictingChange(latest) {
		return Event{}, false
	}
	return latest, true
}

func (h History) findLatestChange(trigger string) (Event, bool) {
	var latest Event
	for _, event := range h.Events {
		// An unnamed event could belong to the requested trigger.
		if strings.TrimSpace(event.Trigger) == "" {
			return Event{}, false
		}
		if event.Trigger != trigger {
			continue
		}
		if strings.TrimSpace(event.ID) == "" || event.CreatedAt.IsZero() {
			return Event{}, false
		}
		if event.Action != Applied && event.Action != Removed {
			return Event{}, false
		}
		if latest.ID == "" || event.CreatedAt.After(latest.CreatedAt) {
			latest = event
		}
	}
	return latest, latest.ID != ""
}

// Distinct changes at the latest timestamp cannot be reliably ordered.
func (h History) hasConflictingChange(latest Event) bool {
	for _, event := range h.Events {
		if event.Trigger == latest.Trigger && event.CreatedAt.Equal(latest.CreatedAt) && event != latest {
			return true
		}
	}
	return false
}
