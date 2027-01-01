package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
	"github.com/abdo-taha/cypher/internal/domain/approval"
	"github.com/abdo-taha/cypher/internal/domain/issue"
)

const minimal = `issue_source: {type: github, repository: org/my.project}
planning:
  ready_label: agent-ready
  trusted_labeler_ids: [42, 73]
`

func TestDecodeDefaultsAndTrust(t *testing.T) {
	data := strings.ReplaceAll(minimal, "[42, 73]", `["user-A7", "042", "9223372036854775808"]`)
	cfg, err := Decode(strings.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.IssueSource.Repository != "org/my.project" || cfg.Policy.PlanningReadyLabel() != "agent-ready" || cfg.PollInterval != time.Minute || cfg.PlannerTimeout != 10*time.Minute {
		t.Fatalf("unexpected settings: %+v", cfg)
	}
	for _, actor := range []string{"user-A7", "042", "9223372036854775808", "42"} {
		event := approval.Event{ID: "1", ActorID: actor, Action: approval.Applied, Trigger: "agent-ready", CreatedAt: time.Unix(42, 0)}
		i := issue.Issue{Open: true, Labels: []string{event.Trigger}, History: approval.History{Complete: true, Events: []approval.Event{event}}}
		if _, ok := cfg.Policy.Evaluate(i); ok != (actor != "42") {
			t.Errorf("unexpected eligibility for %q", actor)
		}
	}
}

func TestDecodePreservesSourceRepository(t *testing.T) {
	const repository = "group/subgroup/project"
	cfg, err := Decode(strings.NewReader(strings.ReplaceAll(minimal, "org/my.project", repository)))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.IssueSource.Repository != repository {
		t.Fatalf("repository = %q, want %q", cfg.IssueSource.Repository, repository)
	}
}

func TestDecodePreservesQuotedLabelAndLargeID(t *testing.T) {
	const data = `issue_source: {type: github, repository: org/project}
planning:
  ready_label: "123"
  trusted_labeler_ids: [9007199254740993]
poll_seconds: 5
`
	cfg, err := Decode(strings.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Policy.PlanningReadyLabel() != "123" || cfg.PollInterval != 5*time.Second || cfg.PlannerTimeout != 10*time.Minute {
		t.Fatalf("unexpected settings: %+v", cfg)
	}
	event := approval.Event{ID: "1", ActorID: "9007199254740993", Action: approval.Applied, Trigger: "123", CreatedAt: time.Unix(42, 0)}
	i := issue.Issue{Open: true, Labels: []string{event.Trigger}, History: approval.History{Complete: true, Events: []approval.Event{event}}}
	if _, ok := cfg.Policy.Evaluate(i); !ok {
		t.Fatal("trusted ID lost precision")
	}
}

func TestDecodeScalarConversions(t *testing.T) {
	for _, label := range []string{"123", "true"} {
		data := strings.ReplaceAll(minimal, "agent-ready", label)
		data = strings.ReplaceAll(data, "42", "'42'") + "  timeout_minutes: 5\n"
		cfg, err := Decode(strings.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if cfg.Policy.PlanningReadyLabel() != label || cfg.PlannerTimeout != 5*time.Minute {
			t.Fatalf("unexpected settings: %+v", cfg)
		}
	}
}

func TestDecodeNativeTimeSettings(t *testing.T) {
	cfg, err := Decode(strings.NewReader(minimal + "  timeout_minutes: null\npoll_seconds: 1.5\n"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.PollInterval != time.Second || cfg.PlannerTimeout != 10*time.Minute {
		t.Fatalf("unexpected settings: %+v", cfg)
	}
}

func TestLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cypher.yaml")
	_, err := Load(path)
	requireInvalid(t, err)
	data := `issue_source: {type: github, repository: org/project}
repository: {type: github, name: org/code, branch: release/1.2}
storage: {type: sqlite, path: tasks.db}
planning:
  ready_label: "ready #1"
  trusted_labeler_ids: [42]
  timeout_minutes: 2
poll_seconds: 15
`
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Repository != (Repository{Type: "github", Name: "org/code", Branch: "release/1.2"}) || cfg.Storage != (Storage{Type: "sqlite", Path: "tasks.db"}) || cfg.IssueSource.Repository != "org/project" {
		t.Fatalf("providers: %+v", cfg)
	}
	if cfg.PollInterval != 15*time.Second || cfg.PlannerTimeout != 2*time.Minute || cfg.Policy.PlanningReadyLabel() != "ready #1" {
		t.Fatalf("unexpected settings: %+v", cfg)
	}
}

func TestExampleRequiresExplicitTrust(t *testing.T) {
	data, err := os.ReadFile("../../cypher.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	_, err = Decode(strings.NewReader(string(data)))
	requireInvalid(t, err)
	if _, err := Decode(strings.NewReader(strings.Replace(string(data), `- "" #`, `- "42" #`, 1))); err != nil {
		t.Fatal(err)
	}
}

func TestInvalidConfiguration(t *testing.T) {
	for _, tt := range []struct{ name, data string }{
		{"empty", ""}, {"malformed", "secret: ["}, {"sequence", "- one"},
		{"multiple documents", minimal + "---\n{}"},
		{"missing source", "planning: {ready_label: ready, trusted_labeler_ids: [42]}"},
		{"missing policy", "issue_source: {type: github, repository: org/project}"},
		{"blank source type", strings.ReplaceAll(minimal, "github", "' '")},
		{"missing repository type", minimal + "repository: {name: org/project}"},
		{"empty target branch", minimal + "repository: {type: github, name: org/code, branch: ''}"},
		{"blank target branch", minimal + "repository: {type: github, name: org/code, branch: ' '}"},
		{"missing storage type", minimal + "storage: {path: tasks.db}"},
		{"unknown nested key", minimal + "storage: {type: sqlite, secret: value}"},
		{"missing planning ready label", strings.ReplaceAll(minimal, "ready_label: agent-ready", "")},
		{"legacy flat config", "repository: org/project\nplanning_ready_label: ready\ntrusted_labeler_ids: [42]"},
		{"legacy label key", minimal + "label: other"},
		{"blank label", strings.ReplaceAll(minimal, "agent-ready", "' '")},
		{"duplicate key", minimal + "  ready_label: secret"},
		{"unknown key", minimal + "secret: value"},
		{"no trusted IDs", strings.ReplaceAll(minimal, "[42, 73]", "[]")},
		{"invalid list", strings.ReplaceAll(minimal, "[42, 73]", "42")},
		{"missing trusted IDs", strings.ReplaceAll(minimal, "trusted_labeler_ids: [42, 73]", "")},
		{"null ID", strings.ReplaceAll(minimal, "73", "null")},
		{"quoted timeout", minimal + "  timeout_minutes: '5'"},
		{"negative timeout", minimal + "  timeout_minutes: -1"},
		{"duplicate ID field", minimal + "  trusted_labeler_ids: [99]"},
		{"blank ID", strings.ReplaceAll(minimal, "42", "' '")},
		{"zero interval", minimal + "poll_seconds: 0"},
		{"overflow", minimal + "  timeout_minutes: 9223372036854775807"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := Decode(strings.NewReader(tt.data))
			requireInvalid(t, err)
			if cfg.IssueSource.Repository != "" || cfg.Policy.PlanningReadyLabel() != "" || cfg.PollInterval != 0 || cfg.PlannerTimeout != 0 {
				t.Fatal("returned partial configuration")
			}
		})
	}
}

func requireInvalid(t *testing.T, err error) {
	t.Helper()
	var failure *apperr.Error
	if !errors.As(err, &failure) || failure.Code != apperrcodes.InvalidConfiguration || strings.Contains(err.Error(), "secret") {
		t.Fatalf("expected safe configuration error, got %v", err)
	}
}
