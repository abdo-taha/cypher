# ADR-0006 — Separate issue tracking, repository access and task storage

**Status** — Proposed

## Context

Originally the [watch command](../../cmd/cypher/watch.go) built a GitHub client
from one repository setting. That repository supplied the issues and was
implicitly the target for planning. The original queue schema stored one source and one repository ID.

Consider a team that tracks work in ClickUp and keeps code on GitHub. The
tracker identifies who approved a task. The Git host identifies which code to
inspect. Even on GitHub alone, issue #42 in a support repository can describe
work in a separate code repository. Looking up #42 in the target repository
could select an unrelated issue.

## Decision

Keep Cypher a single Go executable. Use domain-driven design to name business
concepts and ports and adapters to isolate external systems. The following
boundaries describe the target design. The current CLI and
[configuration](../v0.0.1.md) remain unchanged during the package moves.

### Domain language

| Term | Meaning |
| --- | --- |
| Issue | A request for work, including its content, current state and history. Its identity includes the tracker installation, the scope in which the ID is unique, and the issue ID. |
| Target repository | The codebase selected by configuration. Its identity includes the host installation and stable repository ID. |
| Repository revision | The exact version of that codebase observed during capture. A branch may move after capture. |
| Approval | A policy decision based on current issue state and a uniquely identifiable event from a trusted tracker account. |
| Snapshot | The verified issue text, explicit acceptance criteria, approval identity, target branch and repository revision captured for planning. |
| Task | One planning run for an issue, approval event and target repository. It owns the rules for changing its state. |
| Plan | A proposed implementation for human review. A plan grants no permission to execute changes. |

Trust belongs to the issue source. An account on the code host with the same
ID cannot authorize planning. An adapter reports what happened and whether
the history is complete. The policy checks eligibility using
[ADR-0001](0001-separate-planning-policy.md). If a tracker cannot establish
who made the latest change, planning stays blocked.

### Package responsibilities

| Target package | Responsibility |
| --- | --- |
| `internal/domain` | Issue and repository identities, approval rules, task transitions and plan values. |
| `internal/application` | Watch, capture and orchestration. Each use case defines the interfaces it consumes. |
| `internal/infrastructure` | Issue and repository adapters, storage and planners. Share provider transport and authentication here when needed. |
| `internal/config` | Decode local settings and validate common fields. |
| `internal/bootstrap` | Select providers, construct dependencies and arrange cleanup for the requested command. |
| `cmd/cypher` | Parse arguments, handle signals and present results. |

Follow the [dependency rules](../conventions.md#keep-provider-selection-at-startup).
For example, watching requires issue reads and approval history. It can run
without opening SQLite or validating a code checkout. Capture also needs a
repository reader. A GitHub client may implement both roles, each configured
independently. [ADR-0007](0007-provider-bootstrap.md) describes provider selection. Bootstrap rejects unsupported providers with
`InvalidConfiguration` before starting work.

### Identity and persistence

Use the full issue reference, approval event ID and target repository reference
as the task key. Keep the revision in the snapshot. A branch update alone
must never trigger another paid run. A fresh approval or a different configured
target gives a distinct key. Issue text cannot select a new target.

Preserve the [atomic enqueue guarantee](0004-queue-snapshots.md). The [task key](../../internal/domain/task/task.go) stores both references.
[Migration 002](../../internal/infrastructure/storage/sqlite/migrations/002_separate_task_identities.sql)
uses the original repository ID for both roles for version 1 rows from
`github.com`. Other sources require explicit conversion. The
[migration transaction](0005-sqlite-migrations.md) rolls back the entire
upgrade if any row has an unknown mapping.

## Consequences

Introduce the boundaries in reviewable steps.

1. Move the existing issue, planning policy and task packages into the domain,
   the watcher into application, and GitHub and SQLite into infrastructure.
   Preserve CLI output, schema, configuration and the current queue contract.
2. Separate issue and target identities. Carry opaque IDs through the watcher.
   Test two trackers with equal local IDs, two target repositories, duplicate
   delivery and upgrades with existing tasks.
3. Move provider construction into bootstrap. Test unsupported types and a
   read-only watch using local fixtures with no database or planner.
4. Translate provider events into [common approval facts](0009-approval-events.md). Keep tests for
   revocation, ambiguous ordering, incomplete history and untrusted actors.
5. Add [capture](0010-snapshot-capture.md) using independent issue and repository fixtures. Read the
   issue content and recheck approval before handing a snapshot to the queue.

The [watcher channel](0003-watcher-channel.md) and
[safe error handling](0002-unified-application-errors.md) remain in force.
ClickUp is a design example. Enabling it requires verifying the approval
evidence available from that tracker.
