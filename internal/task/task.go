// Package task describes the input to a planning run.
package task

import "context"

// Key identifies one approval, even if the repository is renamed.
type Key struct {
	RepositoryID int64
	IssueNumber  int
	LabelEventID int64
}

// Snapshot holds the issue text and repository revision verified at capture.
type Snapshot struct {
	Key                Key
	Title              string
	Body               string
	AcceptanceCriteria string
	DefaultBranch      string
	CommitSHA          string
}

// Queue records a verified snapshot once. Enqueue returns false with no
// error when the approval already exists, preserving the original snapshot.
type Queue interface {
	Enqueue(ctx context.Context, snapshot Snapshot) (created bool, err error)
}
