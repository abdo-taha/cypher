package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/abdo-taha/cypher/internal/domain/task"
)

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

	const query = `INSERT INTO tasks (
			issue_source, issue_project_id, issue_id, repository_source, repository_id, approval_event_id, title, body,
			acceptance_criteria, target_branch, repository_revision, state
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'Queued')
		ON CONFLICT (issue_source, issue_project_id, issue_id, repository_source, repository_id, approval_event_id) DO NOTHING`
	key := snapshot.Key
	result, err := r.db.ExecContext(ctx, query,
		key.Issue.Source, key.Issue.ProjectID, key.Issue.ID,
		key.Repository.Source, key.Repository.ID, key.ApprovalEventID,
		snapshot.Title, snapshot.Body, snapshot.AcceptanceCriteria, snapshot.TargetBranch, snapshot.RepositoryRevision)
	if err != nil {
		return false, storageError(err, "could not queue task")
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, storageError(err, "could not confirm task insertion")
	}
	return rows == 1, nil
}

// Snapshot reads the immutable input even after the task leaves the queue.
func (r *TaskRepository) Snapshot(ctx context.Context, key task.Key) (task.Snapshot, error) {
	if err := key.Validate(); err != nil {
		return task.Snapshot{}, err
	}
	const query = `SELECT title, body, acceptance_criteria, target_branch, repository_revision
		FROM tasks
		WHERE issue_source = ? AND issue_project_id = ? AND issue_id = ?
		  AND repository_source = ? AND repository_id = ? AND approval_event_id = ?`
	row := r.db.QueryRowContext(ctx, query,
		key.Issue.Source, key.Issue.ProjectID, key.Issue.ID,
		key.Repository.Source, key.Repository.ID, key.ApprovalEventID)
	snapshot, found, err := readSnapshot(row, key)
	if err == nil && !found {
		return task.Snapshot{}, storageError(sql.ErrNoRows, "could not read task snapshot")
	}
	return snapshot, err
}

// QueuedSnapshot verifies ownership and workflow state in the same read.
func (r *TaskRepository) QueuedSnapshot(ctx context.Context, lease task.Lease) (task.Snapshot, bool, error) {
	l, ok := lease.(*taskLease)
	if !ok || l == nil || l.db != r.db {
		return task.Snapshot{}, false, nil
	}

	const query = `SELECT title, body, acceptance_criteria, target_branch, repository_revision
		FROM tasks JOIN task_leases USING (
			issue_source, issue_project_id, issue_id, repository_source, repository_id, approval_event_id
		)
		WHERE issue_source = ? AND issue_project_id = ? AND issue_id = ?
		  AND repository_source = ? AND repository_id = ? AND approval_event_id = ?
		  AND state = 'Queued' AND owner_token = ? AND expires_at_ms > ` + nowMillis
	key := l.key
	row := r.db.QueryRowContext(ctx, query,
		key.Issue.Source, key.Issue.ProjectID, key.Issue.ID,
		key.Repository.Source, key.Repository.ID, key.ApprovalEventID, l.token)
	return readSnapshot(row, key)
}

func readSnapshot(row *sql.Row, key task.Key) (task.Snapshot, bool, error) {
	snapshot := task.Snapshot{Key: key}
	err := row.Scan(
		&snapshot.Title, &snapshot.Body, &snapshot.AcceptanceCriteria, &snapshot.TargetBranch, &snapshot.RepositoryRevision)
	if errors.Is(err, sql.ErrNoRows) {
		return task.Snapshot{}, false, nil
	}
	if err != nil {
		return task.Snapshot{}, false, storageError(err, "could not read task snapshot")
	}
	if err := snapshot.Validate(); err != nil {
		return task.Snapshot{}, false, storageError(err, "invalid stored task snapshot")
	}
	return snapshot, true, nil
}
