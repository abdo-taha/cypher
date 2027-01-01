# ADR-0009 — Represent approval evidence independently of the tracker

**Status** — Proposed

## Context

Step 4 of [ADR-0006](0006-domain-boundaries.md) moves GitHub action names out
of planning policy. A tracker can report that someone applied a label without
establishing whether that person can authorize planning.

## Decision

The [issue reader](../../internal/application/ports/issue_source.go) returns
approval history for one issue across all actors. The GitHub adapter maps
`labeled` and `unlabeled` to `approval.Applied` and `approval.Removed`.
Each event retains the label name as its trigger, the event and actor IDs,
and the time of the change.

The issue carries [approval.History](../../internal/domain/approval/history.go).
History selects the unique latest change for the exact configured trigger.
It ignores other named triggers. A missing trigger could hide a removal,
so it blocks selection. Identical deliveries of one event count once.

[Planning policy](../../internal/domain/planning/policy.go) checks the current
issue and requires a latest application by a trusted tracker account, as in
[ADR-0001](0001-separate-planning-policy.md).

## Consequences

A watcher candidate carries the original event ID for deduplication. The
approval package has no dependency on the issue model or tracker. A future
adapter must establish complete history and identify the latest actor before
a current tag can qualify an issue for planning.
