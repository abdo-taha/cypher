# Engineering conventions

These conventions began in [PR #1](https://github.com/abdo-taha/cypher/pull/1). See [Contributing](../CONTRIBUTING.md) for how to update them during review.

## Name operations at the call site

Read the receiver and method together. Let the receiver supply context and the method describe the operation.

```go
event, found := issue.History.LatestChange(label)
```

Here, `found` means the history identifies a unique latest change. A removal is a valid result.

```go
event, eligible := planningPolicy.Evaluate(issue)
```

Here, `eligible` means the issue qualifies for planning. Use the returned event for deduplication only when eligibility is true. Choose boolean names that make this distinction clear.

Group task operations under the [task application service](../internal/application/task/). Name the operation for what it does and what it produces.

```go
snapshot, verified, err := taskService.CaptureSnapshot(ctx, candidate)
```

The service coordinates the reads. The [domain snapshot](../internal/domain/task/snapshot.go) defines the data and validates its fields without external I/O.

Let the package name supply context too. Prefer `github.Client` and `github.NewClient` over repeating the provider name. Use short, consistent receiver names such as `c` for `*Client`. Choose descriptive names for local variables when several roles are in scope.

## Keep facts, rules and actions separate

- A model owns related facts. Use the same [issue model](../internal/domain/issue/issue.go) for listing and capture. A listing can omit tracker scope and content. Capture calls `ReadIssue` for both, so polling needs no extra requests. Load approval history separately and record whether all pages were read.
- A policy evaluates those facts against configuration. Keep trusted account IDs from the issue source in the planning policy and support multiple accounts through `planning.trusted_labeler_ids`.
- The caller handles side effects such as storing a task or adding it to a queue. Evaluating the same input twice should give the same answer without starting work.

[ADR-0001](decisions/0001-separate-planning-policy.md) explains why the order of these operations matters.

## Encapsulate mutable state at construction

Give policies and configuration objects ownership of their data. Keep mutable fields private and copy caller-owned slices and maps in the constructor. Copy nested mutable values too when needed. Avoid returning references to internal collections. Consumers should be able to share the constructed value without remembering to clone it.

For example, [planning.NewPolicy](../internal/domain/planning/policy.go) copies the trusted IDs and exposes only the label and eligibility decision. Test that changing the original slice cannot change authorization. Keep zero values safe where practical. An empty policy grants no approvals.

Validate required configuration and dependencies in constructors before starting I/O or goroutines. Return `apperrcodes.InvalidConfiguration` for invalid input. Keep ordinary business decisions separate. For example, a missing trust list is a configuration error, while an untrusted actor simply fails the eligibility check.

## Extract helpers around distinct questions

Group related validation checks in a named helper so callers can follow the main operation. For example, [Watch](../internal/application/watcher/watcher.go) calls `validateStartup` before creating a channel or starting a goroutine. Check local inputs and cancellation before making external requests.

Prefer a helper when its name clarifies a step. In [approval history](../internal/domain/approval/history.go), `findLatestChange` finds a candidate and `hasConflictingChange` checks whether a different event shares its timestamp. Keep helpers private when only their package needs them.

Name helpers for the behavior callers rely on. In the [GitHub integration](../internal/infrastructure/integration/github/api.go), `ValidRepository` names a validation rule and `FetchAllPages` makes the pagination guarantee explicit.

## Map API responses inside the integration package

Keep provider-specific response types unexported and use the `Response` suffix, as in `labelResponse` and `eventResponse`. Export the fields that `encoding/json` needs to populate.

When field mapping obscures a loop, extract a conversion method on the response type. Keep filtering in the caller so the conversion only maps data. For example, `ApprovalHistory` maps GitHub label changes to the actions in [ADR-0009](decisions/0009-approval-events.md).

```go
case "labeled":
    history.Events = append(history.Events, row.toApprovalEvent(approval.Applied))
```

## Test behavior at each boundary

Use table-driven tests for variations of one rule. Give each case a name that identifies the scenario.

- [Approval history tests](../internal/domain/approval/history_test.go) cover event ordering, absent data and conflicting timestamps.
- [Policy tests](../internal/domain/planning/policy_test.go) cover trust, current issue state and disagreement between the label list and event history.

When a case crosses both boundaries, verify each result. For example, a removal should be discoverable in history and should block planning.

For paginated reads, test a valid empty array, an empty response and a failure after a valid page. Only mark history complete when every page succeeds. The [GitHub tests](../internal/infrastructure/source/issue/github/client_test.go) also check that a later removal invalidates an earlier approval.

## Keep provider selection at startup

Apply these rules as packages move under [ADR-0006](decisions/0006-domain-boundaries.md).

- Domain packages own business rules and use provider-independent types. Keep configuration, network calls, SQL and CLI output outside them.
- Application packages import the domain and accept small interfaces. Infrastructure implements those interfaces using domain values. Keep concrete adapter imports out of application packages.
- Bootstrap reads validated settings and wires the adapters needed by the command. Keep provider selection out of the watcher and planning policy. Each adapter validates its own settings.

For example, [bootstrap](../internal/bootstrap/providers.go) selects the issue source for `watcher.New(providers.Issues, cfg.Policy)`. Configure providers without I/O and defer repository resolution and opening storage until a command needs them. A separate repository reader can serve capture, even when the issue tracker and code host use different accounts. This lets watcher tests run with a fake issue source alone.

## Define external dependencies through interfaces first

Before implementing an external integration, define the smallest interface the consuming package needs. Use domain types in its method signatures and document what a successful result guarantees. Pass the interface to the consumer and keep provider details in the implementation.

Keep contracts specific to a single use case with its consumer. Put shared application contracts in [application/ports](../internal/application/ports/). Domain contracts such as `task.Repository` stay with their models. Bootstrap selects implementations and infrastructure supplies them. This lets application code use the contracts without importing either package.

For example, [ports.IssueSource](../internal/application/ports/issue_source.go) combines issue listing, approval history and source validation. The [GitHub client](../internal/infrastructure/source/issue/github/client.go) handles CLI arguments, JSON and pagination. Its tests exercise both operations through the interface so a signature mismatch fails at compile time.

Define a repository per aggregate root as persistence needs arise. Give services only the domain repository they use. For example, pass `storage.Tasks()` to the task service so it can enqueue snapshots without owning the database lifetime. Keep generic CRUD operations out of the contract. See [ADR-0008](decisions/0008-task-repository.md).

Keep storage details inside the backend adapter. For example, the [SQLite adapter](../internal/infrastructure/storage/sqlite/task_repository.go) implements [task.Repository](../internal/domain/task/repository.go) and calls `snapshot.Validate()`. This lets another backend reuse the same validation rules and keeps driver types out of the repository contract. See [ADR-0004](decisions/0004-queue-snapshots.md).

Keep SQL used by a single method inside that method. For example, `TaskRepository.Enqueue` and `TaskRepository.Snapshot` each define a local `const query` so reviewers can compare the placeholders with the arguments at the call site.

## Classify external errors at the integration boundary

Translate provider failures to [application errors](../internal/apperr/error.go) with a stable, provider-independent code and a safe message. Use `apperr.Wrap(err, operation)` to add context to safe errors while preserving their codes. Inspect the code through `errors.As` and use `errors.Is` for cancellation, deadlines and safe underlying causes.

Use typed constants from `apperrcodes`, for example `apperr.New(apperrcodes.InvalidConfiguration, "label is required")`. See [ADR-0002](decisions/0002-unified-application-errors.md).

Preserve context cancellation and deadlines. Prefer documented process exit codes or structured response fields. When a CLI only exposes an HTTP status through diagnostics, isolate that parsing in the adapter and provide a safe fallback. Keep raw output and credentials out of returned errors.

Preserve uncertainty. For example, GitHub can return 403 for insufficient permissions or rate limiting, and 404 for a missing or hidden repository. See the [GitHub error mapping](../internal/infrastructure/integration/github/errors.go).

Test representative output formats, unknown failures and conflicting signals. Verify that error identities survive wrapping, sensitive output stays private and failed commands cannot return partial results. See the [command error tests](../internal/infrastructure/source/issue/github/errors_test.go).

## Validate configuration after decoding

Use struct tags for automatic field mapping. Keep decoded settings separate from validated configuration. Use native Go fields and validate values after decoding. For example, the [configuration loader](../internal/config/config.go) reads account IDs as text. The [planning policy](../internal/domain/planning/policy.go) rejects blank IDs and compares the remaining strings exactly. Each source adapter handles its own ID format.

Treat issue, repository and approval event identifiers as opaque strings in the domain, application and storage adapters. Keep the tracker scope in [issue.Ref](../internal/domain/issue/issue.go) separate from the target [repository.Ref](../internal/domain/repository/ref.go). Reject blank IDs and preserve all other values exactly. For example, `0012` and `12` can identify different repositories, so converting them to integers could suppress a valid task.

Keep source-specific validation in the adapter. The configuration loader validates provider type fields and preserves repository identifiers unchanged. [github.NewClient](../internal/infrastructure/source/issue/github/client.go) enforces GitHub’s `owner/name` format before making any requests.

## Let each CLI command parse its own arguments

Keep dispatch in [main.go](../cmd/cypher/main.go). Pass the arguments after the command name and both output writers to a handler in the command's own file. For example, `runWatch(args[1:], stdout, stderr)` receives only the options for [watch](../cmd/cypher/watch.go).

Give each handler its own `flag.FlagSet`, help text and argument validation. Handle help before startup and pass parsed values to the operation. Return errors to `main` so failures print once and only `main` calls `os.Exit`. Test each command alongside its implementation.
