# ADR-0005 — Version the SQLite queue schema

**Status** — Proposed

## Context

The [queue](0004-queue-snapshots.md) must preserve approvals across upgrades.
Creating a table if it is missing leaves existing tables unchanged. An old schema
can therefore cause the first enqueue to fail after startup.

## Decision

The [SQLite adapter](../../internal/infrastructure/storage/sqlite/migrate.go) runs
[Goose](https://github.com/pressly/goose) against the caller's database handle
before returning a store. Embed numbered SQL files in the binary and use
`goose_db_version` as the single migration history. Each migration runs in its
own transaction. A failure rolls back that migration and stops initialization.
The next startup resumes from the last committed version. Reject databases
newer than the migrations bundled with Cypher.

[Migration 001](../../internal/infrastructure/storage/sqlite/migrations/001_create_tasks.sql)
creates the current tasks table or checks that an unversioned table has the
required columns. Older prototypes lacking source or revision fields need
explicit conversion. Cypher cannot infer missing source identities safely.

## Consequences

Users need no separate migration tool. Keep released migrations unchanged and
add a higher-numbered SQL file for each schema change. Test upgrades with
existing rows, rollback on failure and reopening after success. Other storage
adapters can choose their own migration mechanism.
