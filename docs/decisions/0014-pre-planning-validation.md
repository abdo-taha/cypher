# ADR-0014 — Validate a queued task under the planner's lease

**Status** — Proposed

## Context

The watcher has already identified an approval when capture starts. Reading
the entire history twice during capture adds a request for every page. Even
those reads cannot tell us whether approval still holds hours later.

## Decision

During [capture](0010-snapshot-capture.md), compare issue identity and text
across the repository lookup. If they match, read history once and require
the watcher's exact event under the current policy. This replaces the initial
history read in ADR-0010. A stale candidate can now incur a repository lookup.

The future planning operation owns the [lease](0013-task-lease.md) from
acquisition through release on every exit. Its [private validation step](../../internal/application/task/validate_for_planning.go)
calls `tasks.QueuedSnapshot(ctx, lease)`. The task repository checks state,
owner token and expiry in one read. The lease manages expiry, renewal and
release. Bound tracker reads by the lease deadline and renew between reads
and before returning the original snapshot.

- Return `READY` only for the same tracker identity, eligible event ID and text.
- Return `REAPPROVAL_REQUIRED` for edited text under that approval.
- Skip other states, lost ownership and ineligible or replaced approvals.
  Propagate provider errors, storage failures and cancellation.

## Consequences

Validation never reads a new branch tip or changes task state. The result
expires with ownership. Future writes must verify ownership in their transaction
and paid calls must follow the [recovery rules](../v0.0.1.md#cli-and-recovery).
