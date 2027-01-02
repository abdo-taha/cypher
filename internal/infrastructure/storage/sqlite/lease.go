package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"sync/atomic"
	"time"

	"github.com/abdo-taha/cypher/internal/apperr"
	"github.com/abdo-taha/cypher/internal/apperr/apperrcodes"
	"github.com/abdo-taha/cypher/internal/domain/task"
)

// Evaluate time inside the write so waiting for SQLite's writer lock does
// not consume the lease or let an expired owner renew it.
const nowMillis = `CAST(round(unixepoch('subsec') * 1000) AS INTEGER)`

type taskLease struct {
	db        *sql.DB
	key       task.Key
	token     string
	ttlMillis int64
	until     atomic.Int64
}

func (r *TaskRepository) Lock(ctx context.Context, key task.Key, ttl time.Duration) (task.Lease, bool, error) {
	if err := key.Validate(); err != nil {
		return nil, false, err
	}
	if ttl <= 0 {
		return nil, false, apperr.New(apperrcodes.InvalidConfiguration, "task lease duration must be positive")
	}
	// Round up to the database clock's millisecond precision.
	millis := 1 + (ttl - time.Nanosecond).Milliseconds()
	const query = `INSERT INTO task_leases (
			issue_source, issue_project_id, issue_id,
			repository_source, repository_id, approval_event_id, owner_token, expires_at_ms
		)
		SELECT issue_source, issue_project_id, issue_id,
		       repository_source, repository_id, approval_event_id, hex(randomblob(16)), ` + nowMillis + ` + ?
		FROM tasks
		WHERE issue_source = ? AND issue_project_id = ? AND issue_id = ?
		  AND repository_source = ? AND repository_id = ? AND approval_event_id = ?
		ON CONFLICT DO UPDATE SET
			owner_token = excluded.owner_token, expires_at_ms = excluded.expires_at_ms
		WHERE task_leases.expires_at_ms <= ` + nowMillis + `
		RETURNING owner_token, expires_at_ms`
	lease := &taskLease{db: r.db, key: key, ttlMillis: millis}
	var until int64
	err := r.db.QueryRowContext(ctx, query, millis,
		key.Issue.Source, key.Issue.ProjectID, key.Issue.ID,
		key.Repository.Source, key.Repository.ID, key.ApprovalEventID).Scan(&lease.token, &until)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, storageError(err, "could not lock task")
	}
	lease.until.Store(until)
	return lease, true, nil
}

func (l *taskLease) ExpiresAt() time.Time { return time.UnixMilli(l.until.Load()).UTC() }

func (l *taskLease) Renew(ctx context.Context) (bool, error) {
	const query = `UPDATE task_leases SET expires_at_ms = ` + nowMillis + ` + ?
		WHERE issue_source = ? AND issue_project_id = ? AND issue_id = ?
		  AND repository_source = ? AND repository_id = ? AND approval_event_id = ?
		  AND owner_token = ? AND expires_at_ms > ` + nowMillis + `
		RETURNING expires_at_ms`
	key := l.key
	var until int64
	err := l.db.QueryRowContext(ctx, query, l.ttlMillis,
		key.Issue.Source, key.Issue.ProjectID, key.Issue.ID,
		key.Repository.Source, key.Repository.ID, key.ApprovalEventID, l.token).Scan(&until)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, storageError(err, "could not renew task lease")
	}
	l.until.Store(until)
	return true, nil
}

func (l *taskLease) Release(ctx context.Context) (bool, error) {
	const query = `DELETE FROM task_leases
		WHERE issue_source = ? AND issue_project_id = ? AND issue_id = ?
		  AND repository_source = ? AND repository_id = ? AND approval_event_id = ?
		  AND owner_token = ? AND expires_at_ms > ` + nowMillis
	key := l.key
	result, err := l.db.ExecContext(ctx, query,
		key.Issue.Source, key.Issue.ProjectID, key.Issue.ID,
		key.Repository.Source, key.Repository.ID, key.ApprovalEventID, l.token)
	if err != nil {
		return false, storageError(err, "could not release task lease")
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, storageError(err, "could not confirm task lease release")
	}
	return rows == 1, nil
}

func (l *taskLease) QueuedSnapshot(ctx context.Context) (task.Snapshot, bool, error) {
	const query = `SELECT title, body, acceptance_criteria, target_branch, repository_revision
		FROM tasks JOIN task_leases USING (
			issue_source, issue_project_id, issue_id, repository_source, repository_id, approval_event_id
		)
		WHERE issue_source = ? AND issue_project_id = ? AND issue_id = ?
		  AND repository_source = ? AND repository_id = ? AND approval_event_id = ?
		  AND state = 'Queued' AND owner_token = ? AND expires_at_ms > ` + nowMillis
	key := l.key
	row := l.db.QueryRowContext(ctx, query,
		key.Issue.Source, key.Issue.ProjectID, key.Issue.ID,
		key.Repository.Source, key.Repository.ID, key.ApprovalEventID, l.token)
	return readSnapshot(row, key)
}
