# ADR-0008 — Separate task persistence from database ownership

**Status** — Proposed

## Context

The [storage port](../../internal/application/ports/storage.go) previously
exposed task operations directly. As more aggregates need persistence, that
would give each service access to unrelated operations and database shutdown.
Polling also needs a way to share a pool without running migrations every scan.

## Decision

The task domain defines [task.Repository](../../internal/domain/task/repository.go).
Its first operation preserves the [atomic enqueue contract](0004-queue-snapshots.md).
The [SQLite task repository](../../internal/infrastructure/storage/sqlite/task_repository.go)
implements it using the pool supplied by the database.

[Bootstrap](0007-provider-bootstrap.md) selects a storage provider per command.
A command that needs persistence opens storage once and gives each service
its specific repository. For example, a command can use the following sequence
inside a function that returns an error.

```go
storage, err := providers.Storage.Open(ctx)
if err != nil {
    return err
}
defer storage.Close()

return run(ctx, storage.Tasks())
```

The [SQLite provider](../../internal/infrastructure/storage/sqlite/provider.go)
shares the first successful open across callers. It allows retries after failed
initialization and rejects requests after shutdown. The command waits for its
workers to stop before closing storage. A new command gets its own provider.

## Consequences

Task services can be tested using a fake repository. The database owns the
pool, connection settings and migration lifecycle. Borrowed handles passed
to `sqlite.New` remain caller-owned. Read-only watch continues to skip storage.
Future repositories follow the [engineering conventions](../conventions.md#define-external-dependencies-through-interfaces-first).
