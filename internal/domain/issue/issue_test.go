package issue

import "testing"

func TestHasLabel(t *testing.T) {
	i := Issue{Labels: []string{"bug", "agent-ready"}}
	if !i.HasLabel("agent-ready") || i.HasLabel("missing") {
		t.Error("expected only current labels to match")
	}
}
