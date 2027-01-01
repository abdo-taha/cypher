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
		Title: "Fix pagination", DefaultBranch: "main", RepositoryRevision: "deadbeef",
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
		"missing default branch":      func(s *Snapshot) { s.DefaultBranch = "" },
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
