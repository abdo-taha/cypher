-- +goose Up
CREATE TABLE task_leases (
	issue_source TEXT NOT NULL,
	issue_project_id TEXT NOT NULL,
	issue_id TEXT NOT NULL,
	repository_source TEXT NOT NULL,
	repository_id TEXT NOT NULL,
	approval_event_id TEXT NOT NULL,
	owner_token TEXT NOT NULL,
	expires_at_ms INTEGER NOT NULL,
	PRIMARY KEY (issue_source, issue_project_id, issue_id,
	             repository_source, repository_id, approval_event_id),
	FOREIGN KEY (issue_source, issue_project_id, issue_id,
	             repository_source, repository_id, approval_event_id)
	REFERENCES tasks (issue_source, issue_project_id, issue_id,
	                  repository_source, repository_id, approval_event_id)
	ON DELETE CASCADE
);
