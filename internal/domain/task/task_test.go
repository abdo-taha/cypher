package task

import (
	"errors"
	"testing"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
	"github.com/abdo-taha/cypher/internal/domain/issue"
	"github.com/abdo-taha/cypher/internal/domain/repository"
)

func TestSnapshotValidate(t *testing.T) {
	valid := Snapshot{
		Key: Key{
			Issue:           issue.Ref{Source: "tracker.example", ProjectID: "project-7", ID: "PROJ-2"},
			Repository:      repository.Ref{Source: "code.example", ID: "project-42"},
			ApprovalEventID: "evt-3",
		},
		Title: "Fix pagination", TargetBranch: "main", RepositoryRevision: "deadbeef",
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("snapshot without optional text: %v", err)
	}
	for name, invalidate := range map[string]func(*Snapshot){
		"blank repository source":     func(s *Snapshot) { s.Key.Repository.Source = " " },
		"blank project ID":            func(s *Snapshot) { s.Key.Issue.ProjectID = " " },
		"blank issue source":          func(s *Snapshot) { s.Key.Issue.Source = " " },
		"missing repository ID":       func(s *Snapshot) { s.Key.Repository.ID = "" },
		"blank repository ID":         func(s *Snapshot) { s.Key.Repository.ID = " \t\n" },
		"blank issue ID":              func(s *Snapshot) { s.Key.Issue.ID = " " },
		"blank approval event ID":     func(s *Snapshot) { s.Key.ApprovalEventID = "\t" },
		"blank title":                 func(s *Snapshot) { s.Title = " " },
		"missing target branch":       func(s *Snapshot) { s.TargetBranch = "" },
		"missing repository revision": func(s *Snapshot) { s.RepositoryRevision = "" },
	} {
		t.Run(name, func(t *testing.T) {
			s := valid
			invalidate(&s)
			var appErr *apperr.Error
			if err := s.Validate(); !errors.As(err, &appErr) || appErr.Code != apperrcodes.InvalidConfiguration {
				t.Fatalf("Validate() = %v, want InvalidConfiguration", err)
			}
		})
	}
}

func TestSameIssueContent(t *testing.T) {
	original := Snapshot{Title: "Title", Body: "Body", AcceptanceCriteria: "- pass", TargetBranch: "main", RepositoryRevision: "rev-1"}
	for _, tc := range []struct {
		name   string
		change func(*Snapshot)
		same   bool
	}{
		{"same", func(*Snapshot) {}, true},
		{"title", func(s *Snapshot) { s.Title = "title" }, false},
		{"body whitespace", func(s *Snapshot) { s.Body += " " }, false},
		{"criteria", func(s *Snapshot) { s.AcceptanceCriteria = "" }, false},
		{"branch", func(s *Snapshot) { s.TargetBranch = "next" }, true},
		{"revision", func(s *Snapshot) { s.RepositoryRevision = "rev-2" }, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			other := original
			tc.change(&other)
			if original.SameIssueContent(other) != tc.same {
				t.Fatalf("expected same=%v", tc.same)
			}
		})
	}
}
