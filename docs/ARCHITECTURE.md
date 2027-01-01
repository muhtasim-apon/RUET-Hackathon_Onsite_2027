# Architecture

One Go program and one PostgreSQL database.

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
internal/core/fraud/    signs for and against an account, certainty
internal/core/money/    trace graph and amounts
internal/core/policy/   rules in force (rules.json), evidence needed
internal/engine/        the life of a case: routing, trace, freeze, confirm, release, close
internal/library/       the bank documents, prepared before a run
internal/intake/        saves an event and its job together
internal/worker/        job pool, bank connection, catching up from the inbox
internal/adapters/city/      City API client, rate limit, errors
internal/adapters/llm/       providers, prompts, schemas, cost
internal/adapters/postgres/  queries, jobs, migrations
internal/httpapi/       events, sessions, admin, portal, privacy per bank, static files
internal/fakecity/      a stand-in city for tests, which can lose answers and refuse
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
  [*] --> INVESTIGATING: case opened
  INVESTIGATING --> WAITING: asked caller or started watch
  WAITING --> INVESTIGATING: answer, transfer or timeout
  INVESTIGATING --> ACTING: decision made
  ACTING --> INVESTIGATING: rejected, lapsed, rule changed
  ACTING --> CLOSED: no open work left
  INVESTIGATING --> CLOSED: refuse, lost, duplicate
  WAITING --> CLOSED: the run is about to end
```

A message that needs no case is answered directly. Before a case closes, all of these hold: no temporary freeze we still want, no freeze under review, no action with an unknown outcome, and no traced money still worth chasing. As the run's end nears, cases close with the best true outcome.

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
| `trace_edges`, `case_accounts` | Stolen amount per transfer, and our judgement of each account | |
| `caller_answers` | What callers told us when asked, and what it says | |
| `case_steps` | Append-only timeline | Ordered by sequence |
| `decisions` | Choice, reasons, evidence, documents, doubts, alternatives | |
| `llm_calls` | Purpose, model, tokens, cost, time, case | |
| `run_policy_changes` | Replacement rules for one run | |
| `case_banks` | Which banks a case concerns | Used in every portal query |
| `banks`, `users`, `sessions`, `notices` | Portal | |
| `case_links`, `corrections` | Cases with a shared account; officers' corrections | |

`actions.status`: `INTENDED` then `SENT`, then `DONE`, `REJECTED`, `UNKNOWN` or `FAILED`.

**Run identity.** `run_uid` comes from the environment (`test-runner` or `evaluator`), a fingerprint of `CITY_KEY`, and `run_id`. A new Test Runner container restarts at `R-1`; registering again should give a new key and so a new `run_uid`. **Check this**; if the key repeats, also store the first `BANK_JOINED` token's hash and start a new run when it differs.

## Deployment

One Docker image (Go binary plus built React files) on a free Render web service with free Render Postgres, in Singapore. The service sleeps after 15 minutes without requests and takes about a minute to wake, so wake it with `/healthz` before a run. The portal is also on Vercel, which passes `/api` on to Render (`web/vercel.json`), so the browser sees one site and the session cookie works. Health check at `/healthz`. Migrations run at start-up under a database lock. During a deploy two copies may overlap, which the job leases already handle.
