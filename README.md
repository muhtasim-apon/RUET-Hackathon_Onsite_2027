<div align="center">

# ⏱️ Golden Hour

### Stolen money crosses banks in minutes. So do we.

An autonomous service that reads a victim's message, follows the stolen money across five banks,<br>
asks each bank to freeze it under that bank's own rules, and writes down why.

![Go](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white)
![React](https://img.shields.io/badge/React-19-61DAFB?logo=react&logoColor=black)
![TypeScript](https://img.shields.io/badge/TypeScript-3178C6?logo=typescript&logoColor=white)
![PostgreSQL](https://img.shields.io/badge/PostgreSQL-4169E1?logo=postgresql&logoColor=white)
![Docker](https://img.shields.io/badge/Docker-2496ED?logo=docker&logoColor=white)

**[Open the portal](https://golden-hour-byte-city.vercel.app)** · **[See how it works, no sign-in needed](https://golden-hour-byte-city.vercel.app/#/know-more)**

RUET CSE Fest 2K27 AI Hackathon · Mission 02: Golden Hour

<img src="docs/images/signin.png" alt="The Golden Hour sign-in page" width="900">

</div>

---

| ⚡ 2 to 7 s | 💰 about Tk 0.13 | 🛟 3 AI providers, then plain code | 🗣️ 3 ways of writing |
|:---:|:---:|:---:|:---:|
| from message to first action | AI cost of one case | so one failure does not stop us | Bangla, Banglish and English |

<sub>Measured in our own test runs on 1 January 2027. The cost is $0.078 for 78 cases, at Tk 125 = $1.</sub>

**Contents:** [Problem](#the-problem) · [Solution](#our-solution) · [Innovations](#what-is-new-here) · [Why we are better](#why-we-are-better) · [Architecture](#architecture) · [Decisions](#how-we-decide-to-freeze) · [Failures](#when-things-fail) · [AI](#ai-models-and-cost) · [Portal](#the-portal) · [Optional tasks](#optional-tasks-and-how-to-check-them) · [Security](#security-and-privacy) · [Business](#business-model) · [Run it](#run-it) · [Limits](#honest-limits)

## The problem

Rahima gives away a code on the phone. At 10:55 PM, 85,000 Tk leaves her account. Within minutes it is split, moved through three banks, and partly taken out as cash. Each bank sees only its own piece, and each has different rules for a freeze.

In Bangladesh, only **8.7% of the money stolen through mobile wallets in 2025 was recovered**. The first hour decides almost everything.

There is a second danger: **freezing an innocent person's account**. A shopkeeper or a student can receive stolen money without knowing it. Freezing everything is as wrong as freezing nothing.

## Our solution

![The money trail of one theft, step by step](docs/images/tracing.png)

<sub>An invented example: 74,950 Tk of 85,000 Tk is held, 88% of the loss.</sub>

1. **Read.** AI turns "amar 85 hajar taka niye geche!" into facts: who, how much, when.
2. **Check.** Code compares every claim with the bank's records. A message is a claim, never an instruction.
3. **Follow.** Code traces the stolen amount from account to account and bank to bank.
4. **Judge.** Code weighs the signs for and against each account.
5. **Apply the rule.** Code finds the bank document in force and prepares the proof it asks for.
6. **Act and explain.** We freeze only the traced amount, reply to the customer in simple words, and store every reason and doubt.

No person has to press a button during a run.

> **The rule behind everything: AI reads and writes language. Go code decides and acts.**

## What is new here

| Innovation | Why it matters |
|---|---|
| **AI never decides a freeze** | The same facts always give the same decision, and we can explain it line by line |
| **Only the stolen part is frozen** | An innocent owner keeps the use of their own money |
| **Signs for and against** | We look for innocence too: an old shop, a known payer, study fees |
| **Every doubt is written down** | Officers see what we were unsure about, and which other choice we rejected |
| **Each bank's own rule, read from its documents** | Replaced, future and other banks' documents are not used |
| **Hold first, prove next** | A temporary freeze saves the money, and becomes permanent only with the proof the bank needs |
| **Freezes can be undone** | When new facts show we were wrong, we release the money and record why |
| **Two AI providers in a race** | If the first is slow, the second starts after 3.5 s, and the first good answer wins |
| **Officers teach the service** | A correction is used in similar cases later, and those cases show it |
| **Linked victims** | Cases that lead to the same criminal account are joined, with the reason |

## Why we are better

| | Bank complaint desk | Fraud scoring tools | **Golden Hour** |
|---|:---:|:---:|:---:|
| Starts when a victim reports | ✅ | ❌ | ✅ |
| Follows money across banks | ❌ | ❌ | ✅ |
| Sends the freeze request with proof | By hand | ❌ | ✅ |
| Reads Bangla and Banglish by itself | ❌ | ❌ | ✅ |
| First action in seconds | ❌ | At payment | ✅ |
| Explains its doubts | Not usually | Not usually | ✅ |

We found no service in Bangladesh that follows a reported theft across banks and wallets. The idea works elsewhere: India's shared system reports Rs 11,158 crore saved up to June 2026, and Malaysia reported tracing up to 75% faster with its National Fraud Portal.

![What exists today, and why we are better](web/src/diagrams/existing-solutions.svg)

## Architecture

```mermaid
flowchart LR
    City["Byte City<br/>five banks"] -->|events| In["POST /events<br/>check key, save, answer 200"]
    In --> DB[("PostgreSQL<br/>events, jobs, cases,<br/>decisions, freezes")]
    DB --> W["Case workers<br/>one at a time per case"]
    W --> U["Understand"] --> T["Trace"] --> P["Bank rule"] --> D["Decide"] --> A["Act"]
    A -->|freeze, release, reply| City
    U <-.->|language only| AI["AI models"]
    A <-.->|write replies| AI
    DB <--> Portal["React portal"]
    Portal --- Users["Bank officers and admin"]
```

One Go program and one database: fewer parts to break, and easy to restart. Go runs many cases at once, while each case stays in order.

![System architecture](web/src/diagrams/system-architecture.svg)

| Choice | Reason |
|---|---|
| **Go** | Many cases at once with little memory, and one small program to ship |
| **PostgreSQL as the job queue** | The event and its job are saved together, so neither can be lost alone |
| **No AI agent framework** | Rules about people's money must be testable and repeatable |
| **React portal** | Officers and admins see live cases on a laptop or a phone |

More: [architecture](docs/ARCHITECTURE.md) · [decisions and trade-offs](docs/DECISIONS.md) · [requirements](docs/REQUIREMENTS.md)

## How we decide to freeze

![How we decide to freeze an account](web/src/diagrams/freeze-decision.svg)

- The account that received the victim's money directly is suspected at once, because waiting can lose the money.
- An account further along needs **two signs**, or one sign and nothing innocent.
- Signs include a new account, money that rushes out within an hour, a changed SIM, or many first-time payers.
- Less than 100 Tk is left alone. It is not worth locking an account for.

![Life of a freeze](web/src/diagrams/life-of-a-freeze.svg)

## When things fail

| What goes wrong | What we do |
|---|---|
| The same event arrives twice | It is stored once |
| The service restarts | Jobs are in the database, so work continues |
| A bank does not answer | We ask what happened before we send again |
| One AI provider is slow or down | Another one answers, then plain code |
| One case keeps failing | It waits alone. Other cases go on |

Every action is saved before it is sent. That is how we know what to check after a crash.

![Failure and recovery](web/src/diagrams/failure-and-recovery.svg)

![AI fallback](web/src/diagrams/ai-fallback.svg)

## AI models and cost

| Model | Role | Read fully right | Typical time | Cost of 1,000 messages |
|---|---|:---:|:---:|:---:|
| **Meta Muse Ember** | First | 120 of 120 | 2.3 s | about Tk 34 |
| **Claude Haiku** | Backup, after 3.5 s or a failure | 120 of 120 | 1.2 s | about Tk 14 |
| **OpenAI Luna** | Optional third, after a failure | 107 of 120 | 1.6 s | about Tk 24 |
| **Meta Spark** | Not used | 18 of 18 * | 9 to 10 s | about Tk 590 |

<sub>* Spark was tested only on a smaller set of 18 hard messages. There, Ember read 17 and Haiku 15 or 16. Spark was slightly more accurate, but far slower and dearer.</sub>

**How we keep the cost low:** a small model for a small job, short prompts, prompt caching by the provider, and saved results, so the same message or bank rule is not read twice.

![LLM cost comparison](web/src/diagrams/llm-cost-comparison.svg)

## The portal

| Overview | Cases with live graphs |
|:---:|:---:|
| ![Overview page](docs/images/overview.png) | ![Cases page with graphs](docs/images/cases.png) |

**One case: where the money went, what is frozen, and which rule allowed it**

![Money map of a case](docs/images/case.png)

<sub>Screenshots use invented test data.</sub>

| Bank officer | Administrator |
|---|---|
| Only the cases that involve their bank | All five banks and every run |
| Money map, timeline, reasons and doubts | Approves or suspends banks and officers |
| Corrects a decision | AI cost, runs and failures |
| Publishes notices for their bank | Everything in one place |

- **Live graphs** that follow new data and every filter.
- **Search, filters, sorting and printing** on the lists.
- **Privacy on the server:** the API itself leaves out what a bank may not see. Hiding a button is not enough.
- **Approval first:** a new officer sees no case until an admin approves them.

## Optional tasks, and how to check them

| Task | How to check |
|---|---|
| **Linked cases** | Open a case whose money reached an account from another case. The other case is linked, with the reason |
| **Money map** | Open any theft case and look at "Where the money went". Frozen parts are marked |
| **Officer corrections** | Sign in as a bank officer and correct a decision. A similar case that comes later uses the correction and shows it |
| **Private logs** | Search the service's log for a customer's phone number. The logger hides phone numbers, codes and message texts |

## Security and privacy

- Every event must carry the right key. Without it, nothing is saved.
- Passwords are stored only as salted hashes, and sign-in attempts are limited.
- Each bank gets only its own view of a case, and this is enforced in the API.
- A suspended officer is refused from the very next request.
- Instructions hidden in a message or a file are not obeyed, because the AI has no power to act.
- Keys live in the environment, never in the code.

## Business model

Banks and wallets pay a monthly fee. **Victims never pay, and we earn nothing from a freeze itself**, so we have no reason to freeze too much.

| Plan | Price a month | For |
|---|---|---|
| Receiver | Free | Any bank that only receives and answers requests |
| Essential | Tk 1 lakh | Up to 50 cases |
| Standard | Tk 2.5 lakh | Up to 200 cases |
| Network | Tk 5 lakh | Up to 2,000 cases, for the largest wallets |

These prices are our proposal; we have no customers yet. For the largest plan, we estimate AI at about Tk 240 a month for 1,930 cases. Our plan reaches a small profit in year 3 with eight customers.

![Business model](web/src/diagrams/business-model.svg)

## Run it

You need Go 1.27, Node 24 and Docker.

```bash
cp .env.example .env                 # fill in the keys and the admin's sign-in
docker compose up -d                 # PostgreSQL
(cd web && npm ci && npm run build)  # the portal's pages
go run ./cmd/server                  # http://localhost:9000
```

Tests need PostgreSQL, but no keys:

```bash
gofmt -l . && go vet ./... && go test ./...
sh deploy/race.sh                    # with the race detector
```

Never commit `.env`. The service runs on Render, from the [Dockerfile](Dockerfile) and [render.yaml](render.yaml); the portal is also on Vercel.

<details>
<summary><b>Settings</b></summary>

| Name | Use |
|---|---|
| `CITY_ENV`, `CITY_URL`, `CITY_KEY` | Which city to connect to. Change all three together |
| `MODEL_API_KEY`, `CLAUDE_API_KEY` | The two main AI models |
| `OPENAI_API_KEY` | Optional third model |
| `DATABASE_URL`, `PORT` | Database and port |
| `ADMIN_EMAIL`, `ADMIN_PASSWORD` | Creates the admin account |

</details>

<details>
<summary><b>Main addresses of the API</b></summary>

| Address | Use |
|---|---|
| `POST /events` | The city sends messages and results here |
| `POST /api/signin`, `/api/signup`, `/api/signout` | Accounts |
| `GET /api/cases`, `/api/cases/{id}` | Cases, limited to what the bank may see |
| `POST /api/decisions/{id}/correction` | An officer corrects a decision |
| `GET`, `POST /api/notices` | A bank's own notices |
| `GET /api/admin/overview` | Banks, officers, runs, AI cost and failures, for the admin |

</details>

## Project structure

| Folder | Content |
|---|---|
| `internal/core` | Decisions without network or database: `money` (the trail), `fraud` (signs), `policy` (bank rules) |
| `internal/engine` | The life of a case: understand, trace, freeze, confirm, release, close |
| `internal/adapters` | The City API, the AI providers, PostgreSQL |
| `internal/httpapi` | Event address, portal API, and what each bank may see (`privacy.go`) |
| `web` | The portal, in React |
| `docs` | Architecture, decisions, [tests](docs/TEST_MATRIX.md) and [slides](docs/slides) |

## Honest limits

- Byte City is a simulation. No real bank is connected, and no real customer's data is used.
- Cash that is already taken out cannot be frozen.
- Our accuracy and cost numbers come from our own tests, not from independent ones.
- A real launch needs agreements with banks and the approval of the regulator.

**Next:** a pilot with one wallet and one bank, reuse of AI answers for repeated messages, and more real-world Bangla and Banglish tests.

## Sources

- Bangladesh, 8.7%: [Bangladesh Bank, Payment Systems Report 2025, pages 55 to 57](https://www.bb.org.bd/pub/annual/psdreport/paymentreport_dec2025.pdf)
- Malaysia: [National Fraud Portal results, Malay Mail, October 2024](https://www.malaymail.com/news/malaysia/2024/10/22/national-fraud-portal-boosts-efficiency-in-fraud-cases-by-slashing-fund-tracing-time-to-30-minutes-enhances-fraud-prevention-efforts-says-deputy-minister/154479)
- India: [Press Information Bureau, release 2290377](https://www.pib.gov.in/PressReleasePage.aspx?PRID=2290377). "Saved" means held back from thieves, not all refunded.
- Our model tests: [decisions and trade-offs](docs/DECISIONS.md)

<div align="center"><br><b>Golden Hour</b>: the first hour decides. We start in seconds.</div>
