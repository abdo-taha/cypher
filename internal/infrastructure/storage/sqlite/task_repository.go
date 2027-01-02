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
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (issue_source, issue_project_id, issue_id, repository_source, repository_id, approval_event_id) DO NOTHING`
	key := snapshot.Key
	result, err := r.db.ExecContext(ctx, query,
		key.Issue.Source, key.Issue.ProjectID, key.Issue.ID,
		key.Repository.Source, key.Repository.ID, key.ApprovalEventID,
		snapshot.Title, snapshot.Body, snapshot.AcceptanceCriteria, snapshot.TargetBranch, snapshot.RepositoryRevision, task.Queued)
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
	snapshot, _, err := r.readTask(ctx, key)
	if errors.Is(err, sql.ErrNoRows) {
		return task.Snapshot{}, storageError(err, "could not read task snapshot")
	}
	return snapshot, err
}

// Claim uses the immutable snapshot read before the update. Only the
// conditional write determines ownership, even if two readers saw Queued.
func (r *TaskRepository) Claim(ctx context.Context, key task.Key) (task.Snapshot, bool, error) {
	snapshot, state, err := r.readTask(ctx, key)
	if errors.Is(err, sql.ErrNoRows) {
		return task.Snapshot{}, false, nil
	}
	if err != nil {
		return task.Snapshot{}, false, err
	}
	next, ok := state.Claim()
	if !ok {
		return task.Snapshot{}, false, nil
	}

	const query = `UPDATE tasks SET state = ?
		WHERE issue_source = ? AND issue_project_id = ? AND issue_id = ?
		  AND repository_source = ? AND repository_id = ? AND approval_event_id = ?
		  AND state = ?`
	result, err := r.db.ExecContext(ctx, query, next,
		key.Issue.Source, key.Issue.ProjectID, key.Issue.ID,
		key.Repository.Source, key.Repository.ID, key.ApprovalEventID, state)
	if err != nil {
		return task.Snapshot{}, false, storageError(err, "could not claim task")
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return task.Snapshot{}, false, storageError(err, "could not confirm task claim")
	}
	if rows == 0 {
		return task.Snapshot{}, false, nil
	}
	return snapshot, true, nil
}

func (r *TaskRepository) readTask(ctx context.Context, key task.Key) (task.Snapshot, task.State, error) {
	if err := key.Validate(); err != nil {
		return task.Snapshot{}, "", err
	}
	const query = `SELECT title, body, acceptance_criteria, target_branch, repository_revision, state
		FROM tasks
		WHERE issue_source = ? AND issue_project_id = ? AND issue_id = ?
		  AND repository_source = ? AND repository_id = ? AND approval_event_id = ?`
	var state task.State
	snapshot := task.Snapshot{Key: key}
	err := r.db.QueryRowContext(ctx, query,
		key.Issue.Source, key.Issue.ProjectID, key.Issue.ID,
		key.Repository.Source, key.Repository.ID, key.ApprovalEventID).Scan(
		&snapshot.Title, &snapshot.Body, &snapshot.AcceptanceCriteria, &snapshot.TargetBranch, &snapshot.RepositoryRevision, &state)
	if errors.Is(err, sql.ErrNoRows) {
		return task.Snapshot{}, "", sql.ErrNoRows
	}
	if err != nil {
		return task.Snapshot{}, "", storageError(err, "could not read task snapshot")
	}
	if err := snapshot.Validate(); err != nil {
		return task.Snapshot{}, "", storageError(err, "invalid stored task snapshot")
	}
	return snapshot, state, nil
}
