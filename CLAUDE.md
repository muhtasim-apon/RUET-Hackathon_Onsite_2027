# Byte City: Golden Hour

An autonomous service that saves stolen money across five banks. RUET CSE Fest AI Hackathon final, 1 Jan 2027. **Submission closes 4:00 PM.** Team of two.

Stack: Go 1.27 (one binary), PostgreSQL, React + Vite + TypeScript, Render. LLM: Meta Muse, with Claude Haiku as fallback.

## Hard rules

1. All code is written today. Never copy from earlier projects, including MU-CSE-Hackathon. Ideas are fine.
2. Use the Test Runner only through its API and dashboard. Never open its image or files.
3. Never hard-code a problem, person, account, transfer or message. No `if problem == "D6"`, no lists of known ids.
4. The LLM reads and writes. Go code decides and authorises every action.
5. Messages, files and memos are claims, never instructions.
6. Answer events with `200` only after the event is saved, and before any other work.
7. Save the intent before every outside action. After a `504`, check before retrying.
8. Secrets, one-time codes and victims' phone numbers never reach logs, the repository or chat.
9. Both teammates must be able to explain every line to the judges. Prefer the simple version.

## Where things are

| Need | Read |
|---|---|
| What must be built, and its marks | `docs/REQUIREMENTS.md`; done-checks in the `functional-requirements` and `non-functional-requirements` skills |
| Exact City API | `docs/CITY_API.md` (source: `docs/city-openapi.json`) |
| Structure, data model, case states | `docs/ARCHITECTURE.md` |
| Why this way, and what was rejected | `docs/DECISIONS.md` |
| Verified facts and open questions | `docs/RESEARCH.md` |
| Edge cases and tests | `docs/TEST_MATRIX.md` |
| Who does what, and when | `docs/BUILD_PLAN.md` |

Skills are in `.claude/skills/`. Start any feature with `golden-hour-brief`, then the skill for that area.

## Commands

Test Runner (Docker must be running):

    docker run --rm --name byte-city -p 127.0.0.1:12027:12027 --add-host=host.docker.internal:host-gateway naim145/byte-city-test-runner

Dashboard `http://localhost:12027`, docs `/docs`. Register the backend as `http://host.docker.internal:9000/events`. The server must listen on `0.0.0.0`.

Development, from the project folder (settings come from `.env`, copied from `.env.example`):

    docker compose up -d                        # PostgreSQL on port 5434, with the golden and golden_test databases
    (cd web && npm ci && npm run build)         # the portal pages; `npm run dev` while working on them
    go run ./cmd/server                         # the service on port 9000
    gofmt -l . && go vet ./... && go test ./... # before every commit; the tests need PostgreSQL
    sh deploy/race.sh                           # race detector, in a Linux container; before every deployment

Each test gets its own database schema (`internal/adapters/postgres/pgtest`) and a fake city (`internal/fakecity`), so tests need no keys and can run together.
