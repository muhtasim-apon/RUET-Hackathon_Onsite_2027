---
name: go-backend
description: Use when writing, reviewing or refactoring Go code in Golden Hour - project layout, HTTP handlers, errors, contexts, goroutines, database access, configuration, logging and clean code.
---

# Go backend

For general technique, use the installed `golang-error-handling`, `golang-concurrency` and `golang-testing` skills. These are the project's choices.

## Choices

- Standard library `net/http` with its method-and-path routes, `log/slog`, `encoding/json`, `embed`.
- `pgx/v5` with hand-written SQL. `anthropic-sdk-go/v2` for models. `golang.org/x/time/rate` for limits.
- Add another dependency only if it saves real time and both of us can explain it.

## Code rules

- Names say what a thing means to a bank: `TracedAmount`, `RuleInForce`, not `data` or `helper`.
- One job per function. Decision functions take facts and return a result with reasons, with no side effects.
- Money is `int64` whole Taka. Never use floating point.
- Different ids get different types (`AccountID`, `TransferID`, `RunUID`), so they cannot be swapped.
- Wrap errors with what was being done: `fmt.Errorf("look up account %s: %w", id, err)`. Handle or return an error, never both.
- Pass `context.Context` first, and give every outside call a deadline.
- Every goroutine has an owner that can stop it. On `SIGTERM`, stop taking jobs, finish or release current ones, and exit.
- Inject the clock into code that depends on time.
- Use query parameters, never SQL built from strings.
- Limit request body sizes. Recover from a panic per job and per request, and record it.
- Comments explain why. Delete dead code.

## Before merging

Run these in parallel:

    gofmt -l .
    go vet ./...
    go test ./internal/core/...

Run `go test -race ./...` before each deployment. On Windows `-race` needs a C compiler; if it is missing, run it in the `golang` Docker image.
