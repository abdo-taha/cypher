# Cypher

Cypher is a planned Go CLI that watches GitHub issues and drafts implementation plans for human review. See the [v0.0.1 specification](docs/v0.0.1.md).

## Lesson 1 — Run the CLI

Install [Go](https://go.dev/dl/) and run these commands from the directory containing `go.mod`. The CLI currently supports help and version output. Watching and planning are upcoming milestones.

```sh
go version
go run ./cmd/cypher --version
go run ./cmd/cypher --help
go test ./...
go build -o cypher ./cmd/cypher
./cypher --version
```

Both version commands should print `Cypher 0.0.1-dev`. On Windows, build with `-o cypher.exe` and run `.\cypher.exe --version`.

### Read the code

1. [go.mod](go.mod) names the module and declares Go 1.22.0 as the minimum version. The module path is the proposed GitHub address. This first build uses only the standard library.
2. [main.go](cmd/cypher/main.go) declares `package main`, which tells Go to build a command. Execution starts in `func main()`.
3. `flag.Bool` registers the flag and returns a pointer to a boolean. After `flag.Parse()` reads the arguments, `*showVersion` reads the value at that pointer.
4. [main_test.go](cmd/cypher/main_test.go) gives Go an executable example. The test runner compares printed text with the expected output.

Try changing the version constant to `0.0.1-local`. Predict which command will show the new value before you rebuild. `go run` compiles the current source each time you invoke it. The saved executable keeps its previous value until you run `go build` again. Restore the constant and rerun the tests.

## Learn Go by building Cypher

| Milestone | Go concepts | Checkpoint |
| --- | --- | --- |
| Decide whether an issue qualifies | Structs, functions, slices, table-driven tests | An untrusted relabel blocks planning |
| Read issues through GitHub CLI | Packages, JSON, subprocesses, errors | Decode a local fixture before querying GitHub |
| Watch for changes | Context, timers, cancellation | Scan immediately and stop on Ctrl+C |
| Remember tasks in SQLite | Interfaces, SQL, transactions | Restart without duplicating work |
| Generate a plan | Process timeouts, dependency injection | Test success and timeout with a fake planner |

## Lesson 2 — Decide which label events qualify

Start with a decision that needs no credentials or network access. Assume the caller already verified the complete history and selected the latest event for the configured label.

```go
type LabelEvent struct {
    ActorID int64
    Applied bool
}

func trustedApplication(event LabelEvent, trustedID int64) bool {
    return trustedID > 0 && event.Applied && event.ActorID == trustedID
}
```

A struct groups related values. Go puts the type after the name. The final `bool` is the function's return type. All three checks must pass.

Predict what happens when an issue owner removes a label and someone else adds it back. Then write tests for a trusted addition, a removal, an untrusted addition and a missing ID. The useful Go detail here is that an uninitialized integer is zero. Without the positive ID check, two missing IDs could incorrectly count as a match.

Next, write the function that selects the latest relevant event. Test it with unrelated labels and events returned in reverse order.
