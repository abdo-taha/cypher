-- +goose Up
CREATE TABLE tasks_v2 (
	issue_source TEXT NOT NULL CHECK (trim(issue_source) <> ''),
	issue_project_id TEXT NOT NULL CHECK (trim(issue_project_id) <> ''),
	issue_id TEXT NOT NULL CHECK (trim(issue_id) <> ''),
	repository_source TEXT NOT NULL CHECK (trim(repository_source) <> ''),
	repository_id TEXT NOT NULL CHECK (trim(repository_id) <> ''),
	approval_event_id TEXT NOT NULL CHECK (trim(approval_event_id) <> ''),
	title TEXT NOT NULL,
	body TEXT NOT NULL,
	acceptance_criteria TEXT NOT NULL,
	default_branch TEXT NOT NULL,
	repository_revision TEXT NOT NULL,
	state TEXT NOT NULL,
	PRIMARY KEY (issue_source, issue_project_id, issue_id,
	             repository_source, repository_id, approval_event_id)
);

-- Only github.com had a known same-repository mapping in v1. An unknown
-- source yields NULL so the NOT NULL constraint rolls back the whole upgrade.
INSERT INTO tasks_v2 (
	issue_source, issue_project_id, issue_id,
	repository_source, repository_id, approval_event_id,
	title, body, acceptance_criteria, default_branch, repository_revision, state
)
SELECT CASE WHEN source = 'github.com' THEN source END, repository_id, issue_id,
       source, repository_id, label_event_id,
       title, body, acceptance_criteria, default_branch, repository_revision, state
FROM tasks;

DROP TABLE tasks;
ALTER TABLE tasks_v2 RENAME TO tasks;
