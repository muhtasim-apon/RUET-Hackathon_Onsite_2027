---
name: non-functional-requirements
description: Use when checking or designing for Golden Hour quality targets (NFR-01 to NFR-13) - speed, reliability, restart, security, tenant and run isolation, privacy, LLM cost, availability and clean code - or when measuring whether the system is good enough to submit.
---

# Non-functional requirements

How well the system must work. The master list is `docs/REQUIREMENTS.md`; this skill gives the design that meets each target and **how to prove it**. Keep ids and numbers the same in both.

Some limits are the city's: `200` within 5 seconds, and 10 requests a second per run. The other numbers are our own targets. Say so if a judge asks.

## Speed

**NFR-01 Event answer: p95 under 300 ms, never over 5 s**
- Design: the handler only checks, saves and answers.
- Prove: send 50 events at once while the fake model is slow (EV-09). Report p95 and the maximum, on the deployed version too.

**NFR-02 First action within 20 real seconds of a theft message**
- Design: urgent jobs first; lookups in parallel within the rate limit; a model deadline of about 12 seconds.
- Prove: compare the real times of the message and the first action in the timeline over a full run. Report the slowest as well as the median.

**NFR-06 At most 10 requests a second per run**
- Design: one shared limiter per run, aimed at 8; freezes before background lookups.
- Prove: the fake city counts requests in every one-second window during a burst (FA-07). A full run shows no `SLOW_DOWN`.

## Reliability

**NFR-03 One effect per intended action**
- Design: save the intent first, keep the same key, and check after an unknown outcome.
- Prove: count effects **at the fake city** after `504`, retries and restarts (FA-01 to FA-03). Check that no Test Runner case has a repeated freeze.

**NFR-04 Restart during a run loses nothing**
- Design: all state is in Postgres; catch up from the inbox; leases on jobs; timers stored as jobs.
- Prove: kill the process at three points (FA-05), let a worker die holding a job (FA-06), make one case fail repeatedly while others continue (FA-08), then restart during `test-7` (SC-05). Every event number is present, and every case finishes.

**NFR-05 Model outage does not stop cases**
- Design: Meta, then Haiku, then pattern reading with no freeze on a guess.
- Prove: give a wrong Meta key, then make both fail (FA-04). The timeline says what happened.

**NFR-11 Records survive run end and restart**
- Design: steps are only added, never edited, and nothing is kept only in memory.
- Prove: compare a closed case before and after a restart (RE-02).

**NFR-13 Online from submission through judging**
- Design: an always-on paid instance, a health check, automatic deployment off, enough model credit.
- Prove: the checklist in `golden-hour-deploy`, and a check of `/healthz` from outside every minute.

## Isolation and security

**NFR-07 Tenant isolation on the server**
- Design: the bank comes from the session; every query is limited by `case_banks`; separate response types.
- Prove: a table test that calls **every** portal route as the wrong bank, as pending, as suspended and signed out (PT-01 to PT-06). A new route without a row fails the test.

**NFR-08 Run isolation**
- Design: `run_uid` in every run-owned key and query.
- Prove: two runs with the same ids (EV-05), a reused `R-1` (EV-06), and a rule change in only one run (PO-04).

**NFR-10 Privacy**
- Design: log ids, not content; mask as a second layer; limit what other banks see.
- Prove: run a case with an invented phone number, code and key, then search all output (RE-04). Search the repository history for secrets before making it public.

**Also expected:** hashed passwords, safe cookies, limited sign-in attempts, limited body sizes, query parameters in SQL, text shown as text (PT-08), and instructions in callers' text having no effect (LA-06).

## Cost and code

**NFR-09 Spend only where it is needed**
- Design: one fast-model call per message is normal; the strong model only for hard documents; no call repeated for the same input.
- Prove: report calls and cost per case, per run, and by purpose. Explain the most expensive case. Costs include failed calls (RE-03).

**NFR-12 Clean code**
- Design: the structure in `system-architecture` and the rules in `go-backend`.
- Prove: `gofmt` and `go vet` are clean; `internal/core` imports no HTTP, SQL or LLM package; no Test Runner ids in the code; each teammate can explain a file picked by the other.

## When targets conflict

Protect them in this order:

1. No harm to innocent people, and no private data shown
2. One effect per action, and no lost work
3. Speed of saving money
4. Cost
5. Convenience and polish

Example: skip the strong model to save time, but never skip the ownership check.

## Reporting

For each id give: target, measured value, how it was measured, and where (laptop or deployed). Write "not measured" when it was not. Judges trust a modest measured number more than a claim.

Measure at 12:30 PM and again at 3:00 PM. Anything failing in the first two groups of the list above blocks submission work on new features.
