-- +goose Up
-- Earlier snapshots always targeted the default branch.
ALTER TABLE tasks RENAME COLUMN default_branch TO target_branch;
