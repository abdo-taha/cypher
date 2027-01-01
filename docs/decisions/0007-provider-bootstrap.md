# ADR-0007 — Select providers at startup and defer I/O

**Status** — Proposed

## Context

The tracker and target in [ADR-0006](0006-domain-boundaries.md) can be
different repositories. Watching issues requires neither a code checkout nor
a writable database. Selecting all dependencies by opening them would add
unrelated failure modes to a read-only command.

## Decision

Use separate `issue_source`, `repository`, `storage` and `planning` settings.
The [configuration loader](../../internal/config/config.go) decodes one strict
YAML document. [Bootstrap](../../internal/bootstrap/providers.go) selects each
configured adapter by type. Constructors check local arguments. Reject
unsupported providers before starting external work.

[Application ports](../../internal/application/ports/) define the shared contracts.
Bootstrap supplies implementations for configured providers and returns
configuration errors on use for omitted providers. The storage contract adds
resource cleanup to the domain's [task.Queue](../../internal/domain/task/queue.go).

Watch uses the issue source alone. The `RepositorySource` interface exposes
`providers.Repository.Resolve(ctx)` to resolve the target by its
stable repository ID even when that repository has issues disabled. Both
GitHub adapters use the same [read-only CLI integration](../../internal/infrastructure/integration/github/api.go).

Create one `Providers` per command and defer `providers.Close()` until all
consumers have stopped. The first successful `providers.Queue(ctx)` opens
storage through the private `ports.StorageProvider`. Subsequent calls share
that handle. Services receive only `task.Queue`. A failed open can be retried.
Closing unused providers performs no storage I/O.

The [SQLite opener](../../internal/infrastructure/storage/sqlite/open.go)
creates the parent directory, configures the connection pool and runs
[migrations](0005-sqlite-migrations.md). It closes the handle on startup
failure. On success bootstrap owns the handle until command shutdown. Tests and callers
that inject a database through `sqlite.New` retain ownership of that handle.

## Consequences

Watch can omit the target and storage. Commands that need either must request
it from bootstrap and handle missing settings. Existing flat YAML files need
a [one-time update](../../README.md#upgrading-a-flat-configuration). The
[engineering conventions](../conventions.md#keep-provider-selection-at-startup)
describe how to add adapters.
