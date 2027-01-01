# Architecture

One Go program and one PostgreSQL database. This describes the design to build; update it when the code differs.

## Context

```mermaid
flowchart LR
  City["Byte City<br/>Test Runner or Evaluator"] -- "events" --> API["Golden Hour<br/>Go service"]
  API -- "look up, ask, freeze, close" --> City
  API -- "read text and PDFs, draft replies" --> Meta["Meta Muse"]
  API -. "fallback" .-> Haiku["Claude Haiku"]
  Officer["Bank officer"] --> API
  Admin["Our admin"] --> API
  API <--> DB[("PostgreSQL")]
```

## Inside the service

```mermaid
flowchart TB
  EV["POST /events<br/>check key, save, 200"] --> Q[("events + jobs")]
  Q --> W["Case workers<br/>one at a time per case"]
  W --> U["Understand<br/>LLM: claims only"]
  U --> I["Investigate<br/>City lookups, money trace"]
  I --> P["Policy<br/>document in force, evidence needed"]
  P --> D["Decide<br/>plain Go rules"]
  D --> A["Act<br/>save intent, call, save result"]
  A --> Q
  D --> R[("steps, decisions, costs")]
  R --> UI["Portal API + React"]
```

## Packages

```
cmd/server/             start-up and wiring only
internal/core/cases/    case state, routing messages to cases, next step
internal/core/fraud/    signals, certainty, freeze/release decision
internal/core/money/    trace graph and amounts
internal/core/policy/   rules in force, evidence check
internal/adapters/city/      City API client, rate limit, errors
internal/adapters/llm/       providers, prompts, schemas, cost
internal/adapters/postgres/  queries, jobs, migrations
internal/httpapi/       events, sessions, admin, portal, static files
web/                    React + Vite
```

`internal/core` imports no HTTP, SQL or LLM package, so decisions can be tested in milliseconds without a network. Core packages declare the small interfaces they need; adapters implement them.

## From message to freeze

```mermaid
sequenceDiagram
  participant C as City
  participant E as Event API
  participant DB as PostgreSQL
  participant W as Worker
  participant L as LLM
  C->>E: MESSAGE
  E->>DB: save event + job, one transaction
  E-->>C: 200
  W->>DB: take job, lock case
  W->>L: extract claims as JSON
  W->>C: look up transfer and accounts
  W->>W: trace, apply policy, decide
  W->>DB: save decision + intended action
  W->>C: REQUEST_FREEZE
  C-->>W: 202 action_id, ready_at
  W->>DB: save action_id
  C->>E: ACTION_RESULT
  E->>DB: save event + job
  W->>C: CONFIRM_FREEZE when the evidence is complete
  W->>C: close with outcome and explanations
```

Waiting never holds a worker. A case that waits for a result or a time stores what it is waiting for, and a later event or timed job wakes it.

## Case states

```mermaid
stateDiagram-v2
  [*] --> TRIAGE
  TRIAGE --> ANSWERED: needs no case
  TRIAGE --> INVESTIGATING: case opened
  INVESTIGATING --> WAITING: asked caller or started watch
  WAITING --> INVESTIGATING: answer, transfer or timeout
  INVESTIGATING --> ACTING: decision made
  ACTING --> INVESTIGATING: rejected, lapsed, rule changed
  ACTING --> CLOSING: no open work left
  INVESTIGATING --> CLOSING: refuse, lost, duplicate
  CLOSING --> CLOSED
```

Before `CLOSING`, all of these hold: no temporary freeze we still want, no freeze under review, no action with an unknown outcome, and no traced money still worth chasing. As the run's end nears, cases close with the best true outcome.

## Data model

Every run-owned table carries `run_uid`.

| Table | Purpose | Important constraint |
|---|---|---|
| `runs` | One play: environment, key fingerprint, city `run_id`, clock, status | Unique on those three identity fields |
| `events` | Raw events exactly as received | Unique (`run_uid`, `n`) |
| `jobs` | Work to do, due time, lease, attempts | Claimed with `FOR UPDATE SKIP LOCKED` |
| `messages` | Text, customer, chosen case | Unique (`run_uid`, `message_id`) |
| `cases` | State, city `case_id`, certainty, urgency, outcome | |
| `actions` | Intent, idempotency key, status, `action_id`, result | Unique idempotency key |
| `freezes` | Amount, kind, status, basis | Unique (`run_uid`, `freeze_id`) |
| `transfers`, `accounts` | Facts we looked up, with time seen | Unique (`run_uid`, id) |
| `trace_edges` | Stolen amount per transfer per case | |
| `case_steps` | Append-only timeline | Ordered by sequence |
| `decisions` | Choice, reasons, evidence, documents, doubts, alternatives | |
| `llm_calls` | Purpose, model, tokens, cost, time, case | |
| `policy_docs`, `policy_rules` | Library by content hash, extracted rules | |
| `run_policy_changes` | Replacement rules for one run | |
| `case_banks` | Which banks a case concerns | Used in every portal query |
| `banks`, `users`, `sessions`, `notices` | Portal | |
| `case_links`, `corrections` | Optional tasks | |

`actions.status`: `INTENDED` then `SENT`, then `DONE`, `REJECTED`, `UNKNOWN` or `FAILED`.

**Run identity.** `run_uid` comes from the environment (`test-runner` or `evaluator`), a fingerprint of `CITY_KEY`, and `run_id`. A new Test Runner container restarts at `R-1`; registering again should give a new key and so a new `run_uid`. **Check this**; if the key repeats, also store the first `BANK_JOINED` token's hash and start a new run when it differs.

## Deployment

One Docker image (Go binary plus built React files) on an always-on Render web service with Render Postgres. Health check at `/healthz`. Migrations run at start-up under a database lock. During a deploy two copies may overlap, which the job leases already handle.
