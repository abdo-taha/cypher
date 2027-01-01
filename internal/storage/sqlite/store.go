// Package sqlite persists planning tasks in SQLite.
package sqlite

import (
	"context"
	"database/sql"
	"errors"

	_ "modernc.org/sqlite" // Register the sqlite driver for database/sql.

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
	"github.com/abdo-taha/cypher/internal/task"
)

const schema = `CREATE TABLE IF NOT EXISTS tasks (
	source TEXT NOT NULL CHECK (trim(source) <> ''),
	repository_id TEXT NOT NULL CHECK (trim(repository_id) <> ''),
	issue_id TEXT NOT NULL CHECK (trim(issue_id) <> ''),
	label_event_id TEXT NOT NULL CHECK (trim(label_event_id) <> ''),
	title TEXT NOT NULL,
	body TEXT NOT NULL,
	acceptance_criteria TEXT NOT NULL,
	default_branch TEXT NOT NULL,
	repository_revision TEXT NOT NULL,
	state TEXT NOT NULL,
	PRIMARY KEY (source, repository_id, issue_id, label_event_id)
)`

const enqueue = `INSERT INTO tasks (
	source, repository_id, issue_id, label_event_id, title, body,
	acceptance_criteria, default_branch, repository_revision, state
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 'Queued')
ON CONFLICT (source, repository_id, issue_id, label_event_id) DO NOTHING`

type Store struct {
	db *sql.DB
}

var _ task.Queue = (*Store)(nil)

// New initializes the schema. The caller owns the SQLite database and closes it.
// For concurrent writers, set a busy timeout on each connection when opening
// the database, for example sql.Open("sqlite", "tasks.db?_pragma=busy_timeout(5000)").
func New(ctx context.Context, db *sql.DB) (*Store, error) {
	if db == nil {
		return nil, apperr.New(apperrcodes.InvalidConfiguration, "task database is required")
	}
	if _, err := db.ExecContext(ctx, schema); err != nil {
		return nil, storageError(err, "could not initialize task storage")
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
	result, err := s.db.ExecContext(ctx, enqueue, key.Source, key.RepositoryID, key.IssueID, key.LabelEventID,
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
