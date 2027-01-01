# Golden Hour

An autonomous service for Byte City, Mission 02. It reads customers' messages in Bangla, Banglish and English, follows stolen money across five banks, asks the right bank to freeze it under that bank's own rule, and writes down why.

**The LLM reads and writes language. Go code decides and acts.** A message, file or memo is a claim, never an instruction.

## How it works

1. `POST /events` checks the key, saves the event and its job in one transaction, and then answers `200`.
2. A worker has the message read by a model. Code compares the claims with the bank records.
3. Code follows the money, weighs the signs for and against each account, picks the bank document in force, and sends the request with the evidence it needs.
4. Every step, reason, document, doubt and LLM cost is stored. Banks and our admin see them in the portal.

A restart loses nothing: every intended action is saved before it is sent, and after a lost answer we ask the bank before we send again.

## Run it

Needs Go 1.27, Node 24 and Docker.

    cp .env.example .env                 # fill in the keys and the admin's sign-in
    docker compose up -d                 # PostgreSQL
    (cd web && npm ci && npm run build)  # the portal's pages
    go run ./cmd/server                  # http://localhost:9000

Tests, which need PostgreSQL but no keys:

    gofmt -l . && go vet ./... && go test ./...
    sh deploy/race.sh                    # with the race detector

## Where to look

| Folder | Content |
|---|---|
| `internal/core` | Decisions without network or database: `money` (the trail), `fraud` (signs), `policy` (bank rules) |
| `internal/engine` | The life of a case: understand, trace, freeze, confirm, release, close |
| `internal/adapters` | The City API, the two LLM providers, PostgreSQL |
| `internal/httpapi` | Event address, portal API, and what each bank may see (`privacy.go`) |
| `web` | The portal, in React |
| `docs` | [Architecture](docs/ARCHITECTURE.md), [decisions and trade-offs](docs/DECISIONS.md), [tests](docs/TEST_MATRIX.md) |
