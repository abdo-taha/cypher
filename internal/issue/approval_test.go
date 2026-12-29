package issue

import (
	"testing"
	"time"
)

func TestApproval(t *testing.T) {
	const label = "agent-ready"
	const owner = 42
	open := Issue{Open: true, Labels: []string{"bug", label}}
	first := LabelEvent{ID: 1, ActorID: owner, Label: label, Action: "labeled", CreatedAt: time.Unix(100, 0)}
	removed := LabelEvent{ID: 2, ActorID: owner, Label: label, Action: "unlabeled", CreatedAt: time.Unix(101, 0)}
	again := LabelEvent{ID: 3, ActorID: owner, Label: label, Action: "labeled", CreatedAt: time.Unix(102, 0)}
	other := again
	other.ActorID = 99
	unrelated := other
	unrelated.Label = "bug"
	tied := removed
	tied.CreatedAt = first.CreatedAt
	undated := removed
	undated.CreatedAt = time.Time{}
	unnamed := removed
	unnamed.Label = ""

	tests := []struct {
		name   string
		issue  Issue
		events []LabelEvent
		wantID int64
	}{
		{"trusted addition", open, []LabelEvent{first}, 1},
		{"untrusted addition", open, []LabelEvent{other}, 0},
		{"closed", Issue{Labels: open.Labels}, []LabelEvent{first}, 0},
		{"pull request", Issue{Open: true, PullRequest: true, Labels: open.Labels}, []LabelEvent{first}, 0},
		{"missing current label", Issue{Open: true}, []LabelEvent{first}, 0},
		{"missing history", open, nil, 0},
		{"latest removal", open, []LabelEvent{removed, first}, 0},
		{"untrusted relabel", open, []LabelEvent{first, removed, other}, 0},
		{"trusted relabel newest first", open, []LabelEvent{again, removed, first}, 3},
		{"unrelated change", open, []LabelEvent{first, unrelated}, 1},
		{"ambiguous latest", open, []LabelEvent{tied, first}, 0},
		{"earlier tie resolved", open, []LabelEvent{first, tied, again}, 3},
		{"missing time", open, []LabelEvent{first, undated}, 0},
		{"missing label name", open, []LabelEvent{first, unnamed}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := tt.issue.Approval(label, owner, History{Events: tt.events, Complete: true})
			if ok != (tt.wantID != 0) || got.ID != tt.wantID {
				t.Fatalf("got event %d, approved=%t; want event %d", got.ID, ok, tt.wantID)
			}
		})
	}

	if _, ok := open.Approval(label, owner, History{Events: []LabelEvent{first}}); ok {
		t.Error("approved incomplete history")
	}
	first.ActorID = 0
	if _, ok := open.Approval(label, 0, History{Events: []LabelEvent{first}, Complete: true}); ok {
		t.Error("approved missing actor and trusted IDs")
	}
}
