# Cypher

Cypher is a Go command-line tool in development for turning approved GitHub issues into implementation plans. The goal is to let maintainers review a plan before an AI agent changes any code.

**Development status** — The CLI currently supports `--help` and `--version`. The configuration loader, watcher, GitHub client and planning policy are implemented as internal packages. Automatic monitoring, task storage and Codex planning are still in development.

## Build and run

Install [Go](https://go.dev/dl/) 1.22 or later and Git. The current CLI runs without GitHub or Codex credentials. The configuration package uses a Go YAML module, which Go downloads on the first test run.

```sh
git clone https://github.com/abdo-taha/cypher.git
cd cypher
go build -o cypher ./cmd/cypher
./cypher --help
./cypher --version
```

On Windows, build with `go build -o cypher.exe ./cmd/cypher` and run `.\cypher.exe --version`.

## Prepare a configuration

Copy [cypher.example.yaml](cypher.example.yaml) to `cypher.yaml`, set the repository to `owner/name`, set `planning_ready_label` to the label that marks issues ready for planning and replace the placeholder ID with a trusted GitHub account’s numeric ID. To find your own ID, run `gh api user --jq .id` while signed in to GitHub CLI. The placeholder is invalid by design. Keep tokens out of this file.

The loader is available internally. The CLI will start reading the file when the watch command is connected.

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

Read the [contribution guide](CONTRIBUTING.md) and [engineering conventions](docs/conventions.md). The [architecture decisions](docs/decisions/) explain how Cypher separates issue history, planning policy and error handling.

- [Report a bug or suggest a feature](https://github.com/abdo-taha/cypher/issues).
- For suspected vulnerabilities, follow the [security policy](SECURITY.md).

## License

Copyright 2026 Cypher contributors. Licensed under the [Apache License, Version 2.0](LICENSE) (`Apache-2.0`).
