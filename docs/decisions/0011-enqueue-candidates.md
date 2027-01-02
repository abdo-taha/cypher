# ADR-0011 — Enqueue verified candidates and compare repeated approvals

**Status** — Proposed

## Context

A watcher can deliver an approval repeatedly. Two callers may observe different
issue text for the same approval before either saves it. A lookup before the
insert cannot tell which snapshot will be stored.

## Decision

The [task service](../../internal/application/task/enqueue.go) accepts one
watcher candidate at a time. It runs [snapshot capture](0010-snapshot-capture.md)
and submits only verified snapshots to the [task repository](0008-task-repository.md).
The [atomic insert](0004-queue-snapshots.md) determines which caller creates the task.
On a conflict, the service reads the original snapshot by the full task key,
regardless of the current task state.

| Result | Meaning |
| --- | --- |
| `QUEUED` | This call created the task. |
| `SKIPPED` | Capture could not verify the candidate, for example because the issue changed between reads. Storage was never called. |
| `DUPLICATE` | The approval already has a task with matching issue content. |
| `REAPPROVAL_REQUIRED` | The approval already has a task with different issue content. |

The [domain snapshot](../../internal/domain/task/snapshot.go) compares title,
body and acceptance criteria exactly. A branch or revision change alone leaves
the original task intact. These results describe the enqueue attempt. They do
not change the state of an existing task.

## Consequences

A fresh approval can queue the edited issue under a new key. Repeated candidates
still incur capture reads. Provider failures, storage failures and cancellation
return an error. A missing snapshot after an insert conflict is a storage failure
because the service cannot determine whether the content changed.

The command owns storage and injects `storage.Tasks()` into the service.
The watcher remains read-only. [Locking a task](0013-task-lease.md) and
calling a planner remain separate operations.
