# ADR-0001 — Separate issue history from planning policy

**Status** — Proposed in [PR #1](https://github.com/abdo-taha/cypher/pull/1).

## Context

A trusted account adds `agent-ready`. Someone removes it and an untrusted account adds it again. A search restricted to trusted actors would find the original addition and incorrectly authorize planning.

The issue history must answer which change happened last, even when that change makes the issue ineligible.

## Decision

1. [Issue](../../internal/domain/issue/issue.go) carries the [approval history](0009-approval-events.md). `History.LatestChange` considers additions and removals from all actors. It returns no event when the history is incomplete or distinct events tie for the latest timestamp.
2. [Planning policy](../../internal/domain/planning/policy.go) checks the issue state, current label, latest action and trusted account list. `Evaluate` returns the qualifying event and a boolean. An empty trust list grants no approval.
3. The orchestrator will use the event ID together with the [issue and target repository references](0006-domain-boundaries.md) to deduplicate work before queueing it. Persistence and workflow transitions remain outside the policy.

## Consequences

The same issue snapshot can be evaluated against different trusted accounts without fetching its history again. A later untrusted addition invalidates the earlier approval.

The caller must fetch every page before marking history complete. A timestamp tie can delay planning until a later, unambiguous label change. The boolean result alone cannot tell the caller which eligibility check failed.
