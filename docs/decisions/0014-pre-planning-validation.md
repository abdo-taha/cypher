# ADR-0014 — Validate a queued task under the planner's lease

**Status** — Proposed

## Context

The watcher identifies an approval during polling. A task can sit in the
queue for hours after capture, so planning needs fresh evidence.

## Decision

[Capture](0010-snapshot-capture.md) resolves the revision first, then reads
the issue and approval history once each. The issue text at that point is
the baseline for comparing later edits. A stale candidate can still incur
a repository lookup.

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
