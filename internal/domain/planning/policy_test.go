package planning

import (
	"errors"
	"testing"
	"time"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
	"github.com/abdo-taha/cypher/internal/domain/issue"
)

func TestEvaluate(t *testing.T) {
	const label = "agent-ready"
	policy, err := NewPolicy(label, []string{"42", "user-A7"})
	if err != nil {
		t.Fatal(err)
	}
	first := issue.LabelEvent{ID: "1", ActorID: "42", Label: label, Action: "labeled", CreatedAt: time.Unix(100, 0)}
	removed := issue.LabelEvent{ID: "2", ActorID: "42", Label: label, Action: "unlabeled", CreatedAt: time.Unix(101, 0)}
	candidate := func(actor string) issue.Issue {
		latest := issue.LabelEvent{ID: "3", ActorID: actor, Label: label, Action: "labeled", CreatedAt: time.Unix(102, 0)}
		return issue.Issue{Open: true, Labels: []string{label}, History: issue.History{
			Complete: true, Events: []issue.LabelEvent{first, removed, latest},
		}}
	}
	missingLabel := candidate("42")
	missingLabel.Labels = nil
	latestRemoval := candidate("42")
	latestRemoval.History.Events = []issue.LabelEvent{first, removed}
	closed := candidate("42")
	closed.Open = false
	pr := candidate("42")
	pr.PullRequest = true
	incomplete := candidate("42")
	incomplete.History.Complete = false

	tests := []struct {
		name   string
		policy Policy
		input  issue.Issue
		want   bool
	}{
		{"first trusted account", policy, candidate("42"), true},
		{"second trusted account", policy, candidate("user-A7"), true},
		{"case matters", policy, candidate("user-a7"), false},
		{"leading zeros matter", policy, candidate("042"), false},
		{"untrusted relabel invalidates earlier trust", policy, candidate("99"), false},
		{"zero policy", Policy{}, candidate("42"), false},

		{"missing actor", policy, candidate(""), false},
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
	ids := []string{"42"}
	policy, err := NewPolicy("ready", ids)
	if err != nil {
		t.Fatal(err)
	}
	ids[0] = "99"

	if policy.PlanningReadyLabel() != "ready" {
		t.Fatalf("unexpected label %q", policy.PlanningReadyLabel())
	}
	for _, actor := range []string{"42", "99"} {
		event := issue.LabelEvent{ID: "1", Label: "ready", Action: "labeled", ActorID: actor, CreatedAt: time.Unix(100, 0)}
		input := issue.Issue{Open: true, Labels: []string{"ready"}, History: issue.History{Complete: true, Events: []issue.LabelEvent{event}}}
		if _, eligible := policy.Evaluate(input); eligible != (actor == "42") {
			t.Errorf("changing constructor input affected authorization for actor %q", actor)
		}
	}
}

func TestNewPolicyRejectsInvalidConfiguration(t *testing.T) {
	for _, tt := range []struct {
		name, label string
		ids         []string
	}{
		{"empty label", "", []string{"1"}},
		{"blank label", " \t", []string{"1"}},
		{"nil list", "ready", nil},
		{"empty list", "ready", []string{}},
		{"empty ID", "ready", []string{""}},
		{"blank ID after valid ID", "ready", []string{"42", " \t"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p, err := NewPolicy(tt.label, tt.ids)
			var failure *apperr.Error
			if p.PlanningReadyLabel() != "" || !errors.As(err, &failure) || failure.Code != apperrcodes.InvalidConfiguration {
				t.Fatalf("got policy %v, error %v", p, err)
			}
		})
	}
}
