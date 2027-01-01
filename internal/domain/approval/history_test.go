package approval

import (
	"testing"
	"time"
)

func TestLatestChange(t *testing.T) {
	const trigger = "agent-ready"
	const owner = "42"

	first := Event{ID: "1", ActorID: owner, Trigger: trigger, Action: Applied, CreatedAt: time.Unix(100, 0)}
	removed := Event{ID: "2", ActorID: owner, Trigger: trigger, Action: Removed, CreatedAt: time.Unix(101, 0)}
	again := Event{ID: "3", ActorID: owner, Trigger: trigger, Action: Applied, CreatedAt: time.Unix(102, 0)}
	other := again
	other.ActorID = "99"
	unrelated := other
	unrelated.Trigger = "bug"
	tied := removed
	tied.CreatedAt = first.CreatedAt
	undated := removed
	undated.CreatedAt = time.Time{}
	blank := removed
	blank.ID = "  "
	unnamed := removed
	unnamed.Trigger = ""
	unknown := again
	unknown.Action = 0

	tests := []struct {
		name   string
		events []Event
		wantID string
	}{
		{"unknown action", []Event{first, unknown}, ""},
		{"duplicate delivery", []Event{first, first}, "1"},
		{"conflicting actors", []Event{again, other}, ""},
		{"trigger applied", []Event{first}, "1"},
		{"only unrelated events", []Event{unrelated}, ""},
		{"missing history", nil, ""},
		{"latest removal", []Event{removed, first}, "2"},
		{"different actor reapplies", []Event{first, removed, other}, "3"},
		{"reapplication newest first", []Event{again, removed, first}, "3"},
		{"unrelated change", []Event{first, unrelated}, "1"},
		{"ambiguous latest", []Event{tied, first}, ""},
		{"earlier tie resolved", []Event{first, tied, again}, "3"},
		{"blank event ID", []Event{first, blank}, ""},
		{"missing time", []Event{first, undated}, ""},
		{"missing trigger", []Event{first, unnamed}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			history := History{Events: tt.events, Complete: true}
			got, ok := history.LatestChange(trigger)
			if ok != (tt.wantID != "") || got.ID != tt.wantID {
				t.Fatalf("got event %q, found=%t; want event %q", got.ID, ok, tt.wantID)
			}
		})
	}

	incomplete := History{Events: []Event{first}}
	if _, ok := incomplete.LatestChange(trigger); ok {
		t.Error("accepted incomplete history")
	}
}
