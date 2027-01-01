-- +goose Up
CREATE TABLE IF NOT EXISTS tasks (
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
);

-- Check the columns of unversioned prototype tables before recording version 1.
SELECT source, repository_id, issue_id, label_event_id, title, body,
       acceptance_criteria, default_branch, repository_revision, state
FROM tasks LIMIT 0;
