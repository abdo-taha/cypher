package planning

import (
	"testing"
	"time"

	"github.com/abdo-taha/cypher/internal/issue"
)

func TestEvaluate(t *testing.T) {
	const label = "agent-ready"
	policy := NewPolicy(label, []int64{42, 73})
	first := issue.LabelEvent{ID: 1, ActorID: 42, Label: label, Action: "labeled", CreatedAt: time.Unix(100, 0)}
	removed := issue.LabelEvent{ID: 2, ActorID: 42, Label: label, Action: "unlabeled", CreatedAt: time.Unix(101, 0)}
	candidate := func(actor int64) issue.Issue {
		latest := issue.LabelEvent{ID: 3, ActorID: actor, Label: label, Action: "labeled", CreatedAt: time.Unix(102, 0)}
		return issue.Issue{Open: true, Labels: []string{label}, History: issue.History{
			Complete: true, Events: []issue.LabelEvent{first, removed, latest},
		}}
	}
	missingLabel := candidate(42)
	missingLabel.Labels = nil
	latestRemoval := candidate(42)
	latestRemoval.History.Events = []issue.LabelEvent{first, removed}
	closed := candidate(42)
	closed.Open = false
	pr := candidate(42)
	pr.PullRequest = true
	incomplete := candidate(42)
	incomplete.History.Complete = false

	tests := []struct {
		name   string
		policy Policy
		input  issue.Issue
		want   bool
	}{
		{"first trusted account", policy, candidate(42), true},
		{"second trusted account", policy, candidate(73), true},
		{"untrusted relabel invalidates earlier trust", policy, candidate(99), false},
		{"zero policy", Policy{}, candidate(42), false},
		{"empty trust list", NewPolicy(label, nil), candidate(42), false},
		{"missing actor", NewPolicy(label, []int64{0}), candidate(0), false},
		{"label absent despite addition", policy, missingLabel, false},
		{"latest removal despite present label", policy, latestRemoval, false},
		{"closed", policy, closed, false},
		{"pull request", policy, pr, false},
		{"incomplete history", policy, incomplete, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var want issue.LabelEvent
			if tt.want {
				want = tt.input.History.Events[2]
			}
			planningPolicy, issue := tt.policy, tt.input
			got, ok := planningPolicy.Evaluate(issue)
			if ok != tt.want || got != want {
				t.Fatalf("Evaluate() = (%+v, %t), want (%+v, %t)", got, ok, want, tt.want)
			}
		})
	}
}

func TestNewPolicyOwnsTrustedIDs(t *testing.T) {
	ids := []int64{42}
	policy := NewPolicy("ready", ids)
	ids[0] = 99

	if policy.Label() != "ready" {
		t.Fatalf("unexpected label %q", policy.Label())
	}
	for _, actor := range []int64{42, 99} {
		event := issue.LabelEvent{ID: 1, Label: "ready", Action: "labeled", ActorID: actor, CreatedAt: time.Unix(100, 0)}
		input := issue.Issue{Open: true, Labels: []string{"ready"}, History: issue.History{Complete: true, Events: []issue.LabelEvent{event}}}
		if _, eligible := policy.Evaluate(input); eligible != (actor == 42) {
			t.Errorf("changing constructor input affected authorization for actor %d", actor)
		}
	}
}
