# ADR-0003 — Deliver scan results through a channel

**Status** — Proposed

## Context

One issue's label history may be unavailable while another issue qualifies for planning. The caller needs both outcomes. It must also be able to stop the watcher when it stops consuming results.

## Decision

[Scan](../../internal/application/watcher/scan.go) performs a single synchronous pass. Its result carries eligible issue IDs and approval events alongside any errors. A failed listing produces an error and no candidates. A failed history lookup affects only that issue.

[Watch](../../internal/application/watcher/watcher.go) validates access before starting one polling goroutine. It scans immediately, then on each ticker interval. It sends one result per completed scan on an unbuffered, receive-only channel. The caller handles both fields even when the error is non-nil. The caller cancels the context on early exit. The producer stops its ticker and closes the channel.

## Consequences

Scans are sequential. A slow reader delays the next scan and the ticker can skip ticks. Waiting for a receiver or a tick is cancellable. Source implementations must respect the supplied context during I/O.

The channel is in memory. A candidate may recur on every scan. The [task store](0004-queue-snapshots.md) must deduplicate by issue reference, target repository reference and approval event ID before starting work.
