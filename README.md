# Cypher

Cypher is a Go CLI for turning approved GitHub issues into implementation plans for human review.

**Status** — The current development build supports `--help` and `--version`. GitHub monitoring and Codex planning are planned for v0.0.1.

## Build and run

Requires Go 1.22 or later. From the repository root, run

```sh
go build -o cypher ./cmd/cypher
./cypher --help
./cypher --version
```

## Planned workflow

1. Watch a repository for open issues labeled by a trusted GitHub user.
2. Record each approval once and capture the issue and repository revision.
3. Ask Codex to prepare a plan with read-only access to that revision.
4. Save the plan locally for review. If the issue changes, require fresh approval.

See the [v0.0.1 specification](docs/v0.0.1.md) for configuration, approval rules and failure handling.

## Development checks

```sh
go test ./...
go vet ./...
```
