package sqlite

import (
	"context"
	"database/sql"

	"github.com/abdo-taha/cypher/internal/domain/task"
)

const enqueue = `INSERT INTO tasks (
	issue_source, issue_project_id, issue_id, repository_source, repository_id, approval_event_id, title, body,
	acceptance_criteria, default_branch, repository_revision, state
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'Queued')
ON CONFLICT (issue_source, issue_project_id, issue_id, repository_source, repository_id, approval_event_id) DO NOTHING`

// TaskRepository persists tasks using the database's connection pool.
type TaskRepository struct {
	db *sql.DB
}

var _ task.Repository = (*TaskRepository)(nil)

// Enqueue saves the key and snapshot in one atomic statement. A duplicate
// cannot overwrite the original content or reset a task's state.
func (r *TaskRepository) Enqueue(ctx context.Context, snapshot task.Snapshot) (bool, error) {
	if err := snapshot.Validate(); err != nil {
		return false, err
	}

	key := snapshot.Key
	result, err := r.db.ExecContext(ctx, enqueue,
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
