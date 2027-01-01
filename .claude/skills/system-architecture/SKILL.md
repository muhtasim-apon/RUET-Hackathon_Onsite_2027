---
name: system-architecture
description: Use when adding a package, table, job type or case state to Golden Hour, deciding where code belongs, designing data flow, or checking that a change keeps the agreed structure.
---

# System architecture

`docs/ARCHITECTURE.md` holds the diagrams, packages, states and tables. `docs/DECISIONS.md` holds the reasons. Update them in the same change as the code.

## Where code goes

| Code that... | Goes in |
|---|---|
| Decides something about a case, money, fraud or rules | `internal/core/...` |
| Talks to the city, a model or the database | `internal/adapters/...` |
| Handles HTTP requests and sessions | `internal/httpapi` |
| Connects the parts at start-up | `cmd/server` |

`internal/core` imports no HTTP, SQL or LLM package. It receives facts and returns decisions as plain values.

## Shape of one step

Each time a case wakes: load its state, load new facts, work out **one** next step, save the decision and intended actions, then perform them. Small steps make restart simple, because the saved state always says what comes next.

## Rules

- One worker at a time per case. Different cases run in parallel.
- Waiting is saved state plus a due time. Never sleep in a worker.
- Every run-owned row and query includes `run_uid`.
- State changes, timeline steps and new jobs are saved in one transaction.
- Never hold a transaction open during an LLM or city call.

## Before adding a part

Ask which requirement needs it, and whether Postgres or the standard library already does it. If a new service, queue or cache still seems necessary, write the reason in `docs/DECISIONS.md` first.
