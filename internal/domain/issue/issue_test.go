package issue

import (
	"testing"
	"time"
)

func TestLatestLabelEvent(t *testing.T) {
	const label = "agent-ready"
	const owner = "42"

	first := LabelEvent{ID: "1", ActorID: owner, Label: label, Action: "labeled", CreatedAt: time.Unix(100, 0)}
	removed := LabelEvent{ID: "2", ActorID: owner, Label: label, Action: "unlabeled", CreatedAt: time.Unix(101, 0)}
	again := LabelEvent{ID: "3", ActorID: owner, Label: label, Action: "labeled", CreatedAt: time.Unix(102, 0)}
	other := again
	other.ActorID = "99"
	unrelated := other
	unrelated.Label = "bug"
	tied := removed
	tied.CreatedAt = first.CreatedAt
	undated := removed
	undated.CreatedAt = time.Time{}
	blank := removed
	blank.ID = "  "
	unnamed := removed
	unnamed.Label = ""

	tests := []struct {
		name   string
		events []LabelEvent
		wantID string
	}{
		{"label added", []LabelEvent{first}, "1"},
		{"only unrelated events", []LabelEvent{unrelated}, ""},
		{"missing history", nil, ""},
		{"latest removal", []LabelEvent{removed, first}, "2"},
		{"different actor reapplies", []LabelEvent{first, removed, other}, "3"},
		{"relabel newest first", []LabelEvent{again, removed, first}, "3"},
		{"unrelated change", []LabelEvent{first, unrelated}, "1"},
		{"ambiguous latest", []LabelEvent{tied, first}, ""},
		{"earlier tie resolved", []LabelEvent{first, tied, again}, "3"},
		{"blank event ID", []LabelEvent{first, blank}, ""},
		{"missing time", []LabelEvent{first, undated}, ""},
		{"missing label name", []LabelEvent{first, unnamed}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			i := Issue{History: History{Events: tt.events, Complete: true}}
			got, ok := i.LatestLabelEvent(label)
			if ok != (tt.wantID != "") || got.ID != tt.wantID {
				t.Fatalf("got event %q, found=%t; want event %q", got.ID, ok, tt.wantID)
			}
		})
	}

	incomplete := Issue{History: History{Events: []LabelEvent{first}}}
	if _, ok := incomplete.LatestLabelEvent(label); ok {
		t.Error("accepted incomplete history")
	}
}

func TestHasLabel(t *testing.T) {
	i := Issue{Labels: []string{"bug", "agent-ready"}}
	if !i.HasLabel("agent-ready") || i.HasLabel("missing") {
		t.Error("expected only current labels to match")
	}
}
