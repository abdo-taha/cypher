// Package sqlite persists planning tasks in SQLite.
package sqlite

import (
	"context"
	"database/sql"
	"errors"

	_ "modernc.org/sqlite" // Register the sqlite driver for database/sql.

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
	"github.com/abdo-taha/cypher/internal/domain/task"
)

const enqueue = `INSERT INTO tasks (
	issue_source, issue_project_id, issue_id, repository_source, repository_id, approval_event_id, title, body,
	acceptance_criteria, default_branch, repository_revision, state
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'Queued')
ON CONFLICT (issue_source, issue_project_id, issue_id, repository_source, repository_id, approval_event_id) DO NOTHING`

type Store struct {
	db *sql.DB
}

var _ task.Queue = (*Store)(nil)

// New applies pending migrations. The caller owns the SQLite database and closes it.
// For concurrent writers, set a busy timeout on each connection when opening
// the database, for example sql.Open("sqlite", "tasks.db?_pragma=busy_timeout(5000)").
func New(ctx context.Context, db *sql.DB) (*Store, error) {
	if db == nil {
		return nil, apperr.New(apperrcodes.InvalidConfiguration, "task database is required")
	}
	if err := migrate(ctx, db, migrations); err != nil {
		return nil, err
	}
	return &Store{db: db}, nil
}

// Enqueue saves the key and snapshot in one atomic statement. A duplicate
// cannot overwrite the original content or reset a task's state.
func (s *Store) Enqueue(ctx context.Context, snapshot task.Snapshot) (bool, error) {
	if err := snapshot.Validate(); err != nil {
		return false, err
	}

	key := snapshot.Key
	result, err := s.db.ExecContext(ctx, enqueue,
		key.Issue.Source, key.Issue.ProjectID, key.Issue.ID,
		key.Repository.Source, key.Repository.ID, key.ApprovalEventID,
		snapshot.Title, snapshot.Body, snapshot.AcceptanceCriteria, snapshot.DefaultBranch, snapshot.RepositoryRevision)
	if err != nil {
		return false, storageError(err, "could not queue task")
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, storageError(err, "could not confirm task insertion")
	}
	return rows == 1, nil
}

func storageError(err error, message string) error {
	if errors.Is(err, context.Canceled) {
		return context.Canceled
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return context.DeadlineExceeded
	}
	return apperr.New(apperrcodes.StorageFailed, message)
}
