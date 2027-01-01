package issue

import "testing"

func TestHasLabel(t *testing.T) {
	i := Issue{Labels: []string{"bug", "agent-ready"}}
	if !i.HasLabel("agent-ready") || i.HasLabel("missing") {
		t.Error("expected only current labels to match")
	}
}

func TestRefPreservesTrackerScope(t *testing.T) {
	i := Issue{Source: "tracker.example", ProjectID: "0012", ID: "TASK-004"}
	want := Ref{Source: "tracker.example", ProjectID: "0012", ID: "TASK-004"}
	if got := i.Ref(); got != want {
		t.Fatalf("Ref() = %+v, want %+v", got, want)
	}
}
