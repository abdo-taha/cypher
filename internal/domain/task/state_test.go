package task

import "testing"

func TestClaimTransition(t *testing.T) {
	next, ok := Queued.Claim()
	if !ok || next != Planning {
		t.Fatalf("queued claim returned %q, %v", next, ok)
	}
	for _, state := range []State{Planning, Failed, AwaitingApproval, "", "queued", "unknown"} {
		if next, ok := state.Claim(); ok || next != state {
			t.Errorf("claim from %q returned %q, %v", state, next, ok)
		}
	}
}
