# ADR-0012 — Opt into queueing from watch

**Status** — Proposed

## Context

An operator can use watch to inspect issue eligibility before configuring a
target repository or opening a database. Saving issue bodies locally requires
an explicit choice, even when a shared configuration includes storage.

## Decision

Keep one [watch command](../../cmd/cypher/watch.go). Plain `cypher watch`
continues to report candidates. With `--enqueue`, require repository and storage
settings, open storage once and pass `storage.Tasks()` to the task service.
The command owns the [storage lifetime](0008-task-repository.md) and closes
it on shutdown or startup failure after opening.

Both modes consume the same [watcher channel](0003-watcher-channel.md).
In enqueue mode, call [Enqueue](0011-enqueue-candidates.md) sequentially for
each candidate. Print the issue number and outcome on standard output.
Report per-issue failures and partial scan errors on standard error. Continue
with other candidates and future scans until cancellation.

## Consequences

Only enqueue mode persists private issue text. A slow capture can delay
consumption of subsequent scans. Stopping the command cancels in-flight
reads and leaves committed tasks available on restart. Neither mode claims
tasks or invokes a planner.
