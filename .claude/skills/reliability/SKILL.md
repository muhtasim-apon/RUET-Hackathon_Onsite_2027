---
name: reliability
description: Use when working on duplicate events, retries, idempotency keys, bank outages (503), unknown outcomes (504), job leases, restarts in the middle of a run, catching up from the inbox, timers, or a case that is stuck.
---

# Reliability

Goal: whatever fails, each intended action has one effect and no case is forgotten.

## Every outside action

1. **Save the intent:** an `actions` row with its type, exact body and a new idempotency key. Commit.
2. **Call** with that key.
3. **Save the answer:** `action_id` and `ready_at`, or the error.

Keep the same key and body for every retry of one intent. A changed body is a new intent with a new key.

## What each failure means

| Result | Did it happen? | Next |
|---|---|---|
| `503` | No | Retry the same intent with growing, slightly random delays |
| `504`, network error, our timeout, crash after step 1 | Unknown | Mark `UNKNOWN` and reconcile |
| `SLOW_DOWN` | No | Wait and resend |
| Other `4xx` | No | Do not repeat. Fix the cause or choose another step |

## Reconcile an unknown action

1. Check whether its `ACTION_RESULT` already arrived, and compare the case's `action_ids` from `GET /v1/runs/{run}` with the ones we know. Read each unfamiliar one and match its type and time.
2. For a freeze, also use `LIST_REQUESTS`, and read `freezes` on the account if its bank is connected. Match account, amount and basis.
3. Found: attach it to our intent. Clearly absent: resend with the same key.
4. Still unclear: for a freeze, do not send a second one blindly. Record the doubt and check again shortly. Asking or watching again is harmless.

Opening a case has no key. If the answer is lost, send it again: `409 MESSAGE_IN_CASE` returns the `case_id`.

## Restart

On start-up: run migrations, then for every run not ended read `inbox?after=<last n with no gap before it>`, save missing events, mark `INTENDED` and `SENT` actions without a result for reconciling, and check freezes that should have results. Jobs whose lease ended are taken again.

Also compare with the inbox every 30 seconds or so during a run. It repairs any missed event at little cost.

## Timers that must survive a restart

Store these as jobs with a due time: expected action result, temporary freeze about to lapse, watch ending, caller's late answer, and "run ends soon, finish cases".

## Limits

Retry with a cap. After that, park the job, show it in the admin panel as failed, and let the case take its next best step. One bad case never stops the others.

## Check

Kill the process before the call, after the call, and after the result. Each time, restart and confirm one effect (`FA-01` to `FA-05`).
