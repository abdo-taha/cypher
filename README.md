# Cypher

Cypher is a Go command-line tool in development for turning approved GitHub issues into implementation plans. The goal is to let maintainers review a plan before an AI agent changes any code.

**Development status** — `cypher watch` reports eligible issues. Add [`--enqueue`](#queue-verified-tasks) to save verified snapshots in SQLite. Planning is still under development.

## Build and run

Install [Go](https://go.dev/dl/) 1.22 or later and Git. Help and version commands run without credentials. The configuration package uses a Go YAML module, which Go downloads on the first build or test run.

```sh
git clone https://github.com/abdo-taha/cypher.git
cd cypher
go build -o cypher ./cmd/cypher
./cypher --help
./cypher --version
```

On Windows, build with `go build -o cypher.exe ./cmd/cypher` and run `.\cypher.exe --version`.

## Prepare a configuration

Copy [cypher.example.yaml](cypher.example.yaml) to `cypher.yaml`. Set `issue_source.repository` to the GitHub repository that holds the issues and `planning.ready_label` to the approval label. Replace the blank entry in `planning.trusted_labeler_ids` with a trusted GitHub account’s numeric ID. To find your own ID, run `gh api user --jq .id` while signed in to GitHub CLI. Keep tokens out of this file.

The optional `repository` section identifies the target codebase, which may differ from the issue tracker. Set `repository.branch` to a branch name such as `release/1.2` for all issues in this configuration. Omit it to capture the repository’s default branch. If the configured branch is missing or redirects to another branch, capture fails.

The `storage` section selects a SQLite file. Plain `watch` checks any supplied settings locally and contacts only the issue source. The `--enqueue` option requires both `repository` and `storage`.

### Upgrading a flat configuration

The old flat format is no longer accepted. Start from the example and set `issue_source.type` to `github`. Move the old values as follows.

| Previous key | New key |
| --- | --- |
| `repository` | `issue_source.repository` and, if targeting the same codebase, `repository.name` with `repository.type: github` |
| `planning_ready_label` | `planning.ready_label` |
| `trusted_labeler_ids` | `planning.trusted_labeler_ids` |
| `planner_timeout_minutes` | `planning.timeout_minutes` |
| `poll_seconds` | `poll_seconds` |

## Watch a repository

Install GitHub CLI and sign in with `gh auth login` using an account with read access to the repository. By default, Cypher reads `cypher.yaml` from the current working directory.

```sh
./cypher watch
```

Run `cypher watch --help` to see watch options. Use `--config` to select another file. Relative paths start in the current working directory.

```sh
./cypher watch --config ./configs/production.yaml
```

Cypher validates access, scans immediately and repeats every `poll_seconds` (60 seconds by default). Press Ctrl+C to stop.

Eligible issue numbers appear on standard output and may repeat on each scan. Startup failures stop the command. During polling, errors go to standard error and Cypher continues reporting eligible issues and polling. By default the command leaves storage unopened.

### Queue verified tasks

Configure the target repository and SQLite file in [cypher.yaml](cypher.example.yaml). Use a GitHub account that can read both the issue tracker and the target repository.

```sh
./cypher watch --enqueue
```

Cypher opens the database once, applying migrations as needed. It saves issue text and the exact target revision locally, so choose a private storage path. Both watch modes use read-only GitHub requests and neither calls Codex.

| Output | Meaning |
| --- | --- |
| `Issue #42 QUEUED` | Cypher saved a verified snapshot and queued a new task. |
| `Issue #42 DUPLICATE` | The same approval and issue content are already recorded for this target. |
| `Issue #42 SKIPPED` | The candidate failed verification, for example because the issue closed during capture. |
| `Issue #42 REAPPROVAL_REQUIRED` | The issue text changed since it was saved. A trusted account must remove and reapply the label to queue a new task. |

A repeat scan or restart preserves the first snapshot and task state. Changing only the branch or revision cannot queue another task for that approval. See [enqueue outcomes](docs/decisions/0011-enqueue-candidates.md).

## Planned workflow for v0.0.1

1. Watch one repository for open issues with a configured label such as `agent-ready`.
2. Verify that a trusted account applied the label most recently. Anyone can author the issue.
3. Record the approval once and capture the issue text and repository revision.
4. Ask Codex to draft a Markdown plan using read-only access to that revision.
5. Save the plan locally for review. Changes to the recorded issue require fresh approval.

See the [v0.0.1 specification](docs/v0.0.1.md) for proposed configuration, approval rules and failure handling.

## Contributing

Run the checks from the repository root.

```sh
go test ./...
go vet ./...
```

The store applies [embedded SQLite migrations](docs/decisions/0005-sqlite-migrations.md) when it opens. The [SQLite queue](docs/decisions/0004-queue-snapshots.md) tests use temporary database files and the same pure Go SQLite driver as the store. They run without Python, a C compiler or a separate SQLite installation.

Read the [contribution guide](CONTRIBUTING.md) and [engineering conventions](docs/conventions.md). The [proposed architecture](docs/decisions/0006-domain-boundaries.md) explains how issue tracking, repository access and storage fit together. See the [architecture decisions](docs/decisions/) for individual design choices.

- [Report a bug or suggest a feature](https://github.com/abdo-taha/cypher/issues).
- For suspected vulnerabilities, follow the [security policy](SECURITY.md).

## License

Copyright 2026 Cypher contributors. Licensed under the [Apache License, Version 2.0](LICENSE) (`Apache-2.0`).
