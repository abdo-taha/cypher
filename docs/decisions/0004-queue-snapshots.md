# ADR-0004 — Queue each verified approval once

**Status** — Proposed

## Context

The [watcher](0003-watcher-channel.md) may report the same approval on every scan.
A crash between reserving an event and saving its snapshot could lose that approval.

## Decision

The caller verifies the snapshot and submits it to [task.Queue](../../internal/domain/task/queue.go).
The task package owns the queue contract, approval key and snapshot validation.
Each backend lives under `internal/infrastructure/storage` and implements the same contract.
The application selects the backend and passes the queue to consumers.

The [SQLite adapter](../../internal/infrastructure/storage/sqlite/store.go) owns the schema,
driver and SQL statements. [ADR-0005](0005-sqlite-migrations.md) describes schema upgrades.
SQLite stores the snapshot and initial queued state in a single insert. The primary
key combines source, repository ID, issue ID and label event ID. The source
identifies the provider or installation so identical IDs from different sources
can coexist. Store all four fields as text and compare them exactly. Only a conflict on
that key is a successful no-op. The first snapshot and its state stay unchanged.

Use `modernc.org/sqlite` so the store and its file-backed tests run without cgo.
The caller owns the database handle and configures a busy timeout on each
connection so concurrent writers can wait for a lock. A lock timeout is a
storage failure and does not indicate a duplicate.

## Consequences

A new label application can queue a new run. A duplicate tells the caller only
that the key exists. The caller must compare saved content before deciding whether
reapproval is required. The watcher has no database dependency. The application
will open and close the database when capture is connected.
