# ADR-0010 — Verify approval and content around revision capture

**Status** — Proposed

## Context

A [watcher candidate](../../internal/application/watcher/scan.go) identifies an
approval observed during polling. While Cypher reads the target repository,
someone can edit the issue, remove its label or apply it again.

## Decision

The task service implements [`CaptureSnapshot`](../../internal/application/task/capture_snapshot.go).
The [domain snapshot](../../internal/domain/task/snapshot.go) owns field validation.
The service coordinates independent
[readers](../../internal/application/ports/) selected by bootstrap. Use the
same tracker and planning policy that produced the candidate.

1. Read the issue identity and content. [ADR-0014](0014-pre-planning-validation.md)
   moves approval verification to the end of capture.
2. Read the target repository's stable identity and the tip of `repository.branch`.
   When omitted, use the repository default. Require the returned branch name
   to match the selected name exactly. A failed lookup blocks capture.
3. Read the issue again. Require the same full issue reference, title, body
   and explicit acceptance criteria. Read complete history once and apply the
   [planning policy](0009-approval-events.md) to match the candidate event.

The GitHub adapter preserves the full issue body and leaves
`AcceptanceCriteria` blank. Criteria written in Markdown remain part of
the body and are covered by the content recheck.

## Consequences

A stale candidate yields no snapshot. A read failure yields an error and no
snapshot. A new approval requires its own candidate. The [enqueue operation](0011-enqueue-candidates.md)
submits verified snapshots to the task repository. [Watch](0012-watch-enqueue.md) queues tasks by default.

Keep the target branch and revision on the snapshot, outside the
[task key](0004-queue-snapshots.md). Retargeting an existing approval cannot
trigger another paid run. A new run on a different branch of the same
repository needs fresh approval. [Migration 003](../../internal/infrastructure/storage/sqlite/migrations/003_target_branch.sql)
preserves the branch recorded on existing snapshots.

Separate requests cannot detect edits before the first read or guarantee
that the issue stays unchanged after verification. The later checks in the
[release workflow](../v0.0.1.md#what-starts-a-run) still apply.
