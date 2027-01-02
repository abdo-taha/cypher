# ADR-0013 — Claim a queued task once

**Status** — Proposed

## Context

[Enqueueing](0011-enqueue-candidates.md) preserves one task per approval and
target. Two workers can still read the same queued task. A worker can also
stop after starting a paid call, leaving the outcome unknown.

## Decision

The [task service](../../internal/application/task/claim.go) accepts the full
[task key](../../internal/domain/task/task.go). The [domain state](../../internal/domain/task/state.go)
permits a claim only from `Queued` to `Planning`. Missing tasks and tasks in
any other state return no claim. Invalid inputs and storage failures return
errors.

The [SQLite repository](../../internal/infrastructure/storage/sqlite/task_repository.go)
reads and validates the immutable snapshot before changing state. It updates
the row only when all six key fields and the previous state still match.
If two workers observed `Queued`, only the first update can affect the row.
Only that worker receives the saved snapshot from `Claim`.

## Consequences

Reopening the database and receiving the same approval again preserve
`Planning`. A crash after the update can leave a task in that state.
Recovery must be explicit because starting another attempt could repeat a
paid call.

A claim reserves the run. Before sending anything to a planner the worker
must recheck approval and issue content and use the captured revision.
[Watch](0012-watch-enqueue.md) continues to enqueue only. Worker selection,
planner calls, completion and recovery are separate work.
