---
name: golden-hour-testing
description: Use when writing or running Golden Hour tests, investigating a failing or strange run, covering edge cases, building a fake city or fake model, testing restarts and outages, evaluating the LLM, or deciding whether the system is ready to submit.
---

# Testing

Cases and priorities are in `docs/TEST_MATRIX.md`. Use the installed `golang-testing` skill for Go technique.

## Layers

| Layer | Tool | Speed |
|---|---|---|
| Decisions, traces, rules, number reading | Table tests on `internal/core` | Milliseconds |
| Events, jobs, restart, tenant isolation | Real Postgres, fake city, fake model | Seconds |
| Whole runs | Test Runner | Minutes |
| Language quality | Small evaluation with real models | On request; costs money |

Put most effort into the first two. They find bugs while the clock is not running.

## Fake city

A small `httptest` server that can: answer `503`; answer `504` **with** and **without** doing the action; ignore the idempotency key; delay, repeat and reorder events; and change a rule. Count the effects it performed, and assert on that count, not on what our code believes.

Fake models return fixed JSON, invalid JSON, an invented id, a timeout or a refusal. Normal tests never call a paid API.

## Properties worth checking with many random traces

- Total traced at the ends never exceeds the loss.
- No requested freeze exceeds the traced amount at that account.
- Processing the same events twice, or in another order, gives the same final result.
- Nothing from one run appears in another.

Use random graphs with splits, merges and circles, and print the seed when one fails.

## Running quickly

- Run independent packages at the same time. Give each integration package its own database or schema.
- Inject the clock, so tests never wait for real time.
- Keep `go test ./internal/core/...` under a few seconds and run it after each change.
- On the Test Runner, use a fast clock for functional checks. Two runs can go at once. Use **9 seconds per city minute** before submission, because speed hides timing faults in one direction and creates them in the other.

## After each Test Runner run

The city never says whether we were right. For each case ask: Was the money traced correctly? Could any frozen person be innocent? Was every needed freeze permanent before the end? Was the right document used? Is the reason convincing? Was anyone told something private?

Turn each fault into a general unit test with **invented** data. Never add a test or rule containing a Test Runner id.

## Report honestly

Say what ran, what passed, what failed and what was not run. Do not weaken or skip a test to make it pass.

## Ready to submit

All P1 rows pass, `test-7` and `test-8` are complete at 9 seconds, a restart during a run is proven, and one full run has finished on the deployed version.
