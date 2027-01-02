# ADR-0013 — Share one renewable lease per task

**Status** — Proposed

## Context

Planning and later operations may compete for the same task. A worker can
also stop before it finishes. Other workers need a way to resume safely
while preserving the task's workflow state and original snapshot.

## Decision

Use the existing `task.Key` as the lock identity. It identifies the issue,
target repository and approval event. All operations on that task share
one lease, regardless of the workflow state.

```go
lease, acquired, err := taskService.Lock(ctx, key, time.Minute)
```

Only start work when acquisition succeeds. A missing task or a busy lease
returns `nil, false, nil`. SQLite stores a fresh owner token and deadline
in a separate `task_leases` table keyed by the full task identity. One
statement inserts a lease for an existing task or replaces an expired
lease. Release deletes the lease row. SQLite uses its clock at write time
and rounds positive durations up to whole milliseconds.

Call `lease.Renew(ctx)` before expiry to reset the original duration from
the time of renewal. Stop work if renewal fails or the deadline passes.
Call `lease.Release(ctx)` when finished. Both methods require the original
token and an unexpired lease. An expired lease can be replaced immediately.

## Consequences

A crash leaves the lock in place until its deadline. Workers manage renewal
explicitly. The watcher only queues tasks and does not acquire leases.

A lease cannot stop an external call already in progress. Future workers
must check ownership in the same transaction as protected writes and
check durable progress before retrying paid work. Expiry alone never
authorizes repeating a planner call.
