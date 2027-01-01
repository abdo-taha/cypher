package task

import (
	"errors"
	"testing"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
)

func TestSnapshotValidate(t *testing.T) {
	valid := Snapshot{
		Key:   Key{RepositoryID: 1, IssueNumber: 2, LabelEventID: 3},
		Title: "Fix pagination", DefaultBranch: "main", CommitSHA: "deadbeef",
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("snapshot without optional text: %v", err)
	}
	for name, invalidate := range map[string]func(*Snapshot){
		"missing repository ID":  func(s *Snapshot) { s.Key.RepositoryID = 0 },
		"negative issue number":  func(s *Snapshot) { s.Key.IssueNumber = -1 },
		"missing label event ID": func(s *Snapshot) { s.Key.LabelEventID = 0 },
		"blank title":            func(s *Snapshot) { s.Title = " " },
		"missing default branch": func(s *Snapshot) { s.DefaultBranch = "" },
		"missing commit SHA":     func(s *Snapshot) { s.CommitSHA = "" },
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
