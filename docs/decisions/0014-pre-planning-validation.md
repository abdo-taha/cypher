# ADR-0014 — Validate a queued task under its lease

**Status** — Proposed

## Context

An issue can change after [enqueue](0011-enqueue-candidates.md). Another worker
can also advance the task or acquire an expired lease while a tracker request
is in flight. A successful check followed by unlocking would leave a gap
before planning.

## Decision

Call [ValidateForPlanning](../../internal/application/task/validate_for_planning.go)
with one existing task key and a lease duration. The [lease](0013-task-lease.md)
reads the original snapshot only when the persisted state is `Queued` and the
owner token and deadline are valid. Check the full tracker identity, apply the
current planning policy to fresh issue and history reads, then compare the
eligible event ID with the stored ID. The snapshot retains the ID alone.
Never resolve the target branch again.

Limit each tracker request to the lease deadline. Renew between requests and
before handing the lease to the caller. Return the following outcomes.

| Result | Meaning |
| --- | --- |
| `READY` | Approval and content match. The caller receives the original snapshot and owns the live lease. |
| `REAPPROVAL_REQUIRED` | The same approval is eligible but title, body or explicit acceptance criteria differ. |
| `SKIPPED` | The task is missing, busy or no longer queued, ownership was lost, or identity or approval did not match. |

Read failures, cancellation, deadlines and storage errors return an error.
On every outcome other than `READY`, attempt to release any acquired lease
even if the request was canceled.

## Consequences

The caller must renew and release the lease. Loss, expiry or release invalidates
the check. Validation changes no workflow state and starts no planner. Separate
tracker reads cannot guarantee that the issue stays unchanged. Future protected
writes must verify ownership in their transaction. Follow the
[recovery rules](../v0.0.1.md#cli-and-recovery) before attempting paid work.
