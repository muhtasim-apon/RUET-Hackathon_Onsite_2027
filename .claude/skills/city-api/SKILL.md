---
name: city-api
description: Use when writing or debugging code that receives Byte City events or calls the City API - connecting banks, lookups, opening or closing cases, actions, evidence ids, error codes, rate limits, the city clock, or starting Test Runner problems.
---

# City API

The contract is `docs/CITY_API.md`; the full schema is `docs/city-openapi.json`. Never invent a field: unknown ones are rejected. If behaviour is unclear, try it on the Test Runner and write the result into `docs/CITY_API.md`.

## Client rules

- One client per city environment. URL and key come only from configuration.
- Limit requests to 10 a second **per run**, shared by all workers. Aim for 8. Let freezes go before background lookups.
- Set a timeout on every call, and treat our own timeout on an action like `504`.
- Return typed errors carrying the city's `error` code. Callers branch on the code.
- Accept unknown fields in responses and unknown event kinds. Save them and carry on.

## Event handler

1. Compare the bearer key in constant time. Wrong key: `401`.
2. Parse only the common fields. `CONNECTION_CHECK` gets `200` and nothing else.
3. Insert the raw event and its job in one transaction, ignoring a duplicate (`run_uid`, `n`).
4. Answer `200`. If the insert failed, answer `500` so that the city resends.

No LLM call, City API call or decision happens here.

## Easy to get wrong

- The clock does not start until **every** bank that sent a token is connected. Connect with top priority.
- `ready_at` is exact. Use it to schedule checks, and do not poll before it.
- Use city time for decisions and real time only for timeouts. Convert with `seconds_per_minute`.
- A `TX-` id counts as evidence only if that transfer **reached the account** being frozen.
- An account id counts as evidence only after we looked it up in this run.
- `ASK_CALLER` without `message_id` asks the first caller, who may be the wrong person.
- An ask takes 5 city minutes. Start useful lookups, a watch or a temporary freeze in parallel.
- `customer.accounts` leaves out accounts at unconnected banks. An absent account is not proof that they do not own it.
- Closing a case does not confirm its freezes.

## Check

Send the same event twice, start a run with a stopped backend, then start the backend. All banks connect and nothing is processed twice.
