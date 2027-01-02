-- +goose Up
ALTER TABLE tasks ADD COLUMN lease_token TEXT;
ALTER TABLE tasks ADD COLUMN lease_until_ms INTEGER
    CHECK ((lease_token IS NULL) = (lease_until_ms IS NULL));
