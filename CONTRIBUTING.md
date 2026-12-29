# Contributing to Cypher

Start with the [README](README.md) for the current CLI and the [v0.0.1 specification](docs/v0.0.1.md) for planned behavior. The [Go module](go.mod) requires Go 1.22 or later.

## Prepare a change

1. Create a focused branch from `main`. Describe the behavior you want to change and how a reviewer can verify it.
2. Read the [engineering conventions](docs/conventions.md) and any relevant [architecture decisions](docs/decisions/).
3. Add tests for changed behavior. Use fixtures for GitHub events so unit tests can run offline.
4. Format changed Go files with `gofmt -w`. From the repository root, run

```sh
go test ./...
go vet ./...
git diff --check
```

## Capture decisions during review

When reviewers agree on a rule that should apply again, add it to [conventions.md](docs/conventions.md) in the same pull request. Include a small example and the reason for the rule. Keep one-off preferences in the review discussion.

For a lasting change to package responsibilities or system behavior, add a numbered Markdown file under [docs/decisions](docs/decisions/). Follow [ADR-0001](docs/decisions/0001-separate-planning-policy.md) for structure. Mark the decision proposed during review and accepted when agreed. If a later decision replaces it, link the two records so readers can follow the change.

## Before requesting review

- [ ] Summarize the behavior change and any limitations.
- [ ] Report the checks you ran and any you could not run.
- [ ] Update affected documentation and link any new conventions or decisions.
- [ ] Check the diff for credentials, local configuration and unrelated files.
