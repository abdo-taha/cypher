# ADR-0012 — Queue verified tasks by default in watch

**Status** — Proposed

## Context

The normal workflow saves verified snapshots for planning. Operators also
need a way to inspect eligibility before configuring a target repository
or storing private issue text.

## Decision

Keep one [watch command](../../cmd/cypher/watch.go). Plain `cypher watch`
queues verified tasks. Use `--enqueue=false` to report eligible issues using
the issue source alone.

For queueing, require repository and storage
settings, open storage once and pass `storage.Tasks()` to the task service.
The command owns the [storage lifetime](0008-task-repository.md) and closes
it on shutdown or startup failure after opening.

Both modes consume the same [watcher channel](0003-watcher-channel.md).
In enqueue mode, call [Enqueue](0011-enqueue-candidates.md) sequentially for
each candidate. Print the issue number and outcome on standard output.
Report per-issue failures and partial scan errors on standard error. Continue
with other candidates and future scans until cancellation.

## Consequences

Existing issue-only configurations need `--enqueue=false` or the two additional
sections. Plain watch now persists private issue text locally. A slow capture can delay
consumption of subsequent scans. Stopping the command cancels in-flight
reads and leaves committed tasks available on restart. Neither mode claims
tasks or invokes a planner.
