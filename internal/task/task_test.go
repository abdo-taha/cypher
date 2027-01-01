package task

import (
	"errors"
	"testing"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
)

func TestSnapshotValidate(t *testing.T) {
	valid := Snapshot{
		Key:   Key{Source: "tracker.example", RepositoryID: "project-42", IssueID: "PROJ-2", LabelEventID: "evt-3"},
		Title: "Fix pagination", DefaultBranch: "main", RepositoryRevision: "deadbeef",
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("snapshot without optional text: %v", err)
	}
	for name, invalidate := range map[string]func(*Snapshot){
		"blank source":                func(s *Snapshot) { s.Key.Source = " " },
		"missing repository ID":       func(s *Snapshot) { s.Key.RepositoryID = "" },
		"blank repository ID":         func(s *Snapshot) { s.Key.RepositoryID = " \t\n" },
		"blank issue ID":              func(s *Snapshot) { s.Key.IssueID = " " },
		"blank label event ID":        func(s *Snapshot) { s.Key.LabelEventID = "\t" },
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
