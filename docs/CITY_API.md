# City API contract

Verified against the Test Runner's published spec on 1 Jan 2027 (`docs/city-openapi.json`). The Evaluator is the same API with a different URL and key. Items marked **Check** are not settled by the spec; test them through the API.

## Basics

- Header on every request, both ways: `Authorization: Bearer <CITY_KEY>`.
- **At most 10 requests a second per run**, plus 10 for documents outside a run. Over that: `SLOW_DOWN`.
- Money is whole Taka (integer). Times are city time with `+06:00`.
- Errors: `{error, message, field?, expected?, allowed?, case_id?}`. Branch on `error`, never on `message`. Unknown request fields are rejected (`UNKNOWN_FIELD`).

## Events (city to us)

`POST` to our event URL. Answer `200` within 5 seconds, or the same event comes again every 5 seconds. Common fields: `run_id`, `n` (number in the run), `kind`, `at`.

| `kind` | Extra fields | Our response |
|---|---|---|
| `CONNECTION_CHECK` | none; `run_id` is `R-0`, `n` is 0 | Just `200` |
| `BANK_JOINED` | `bank`, `name`, `token` | Connect the bank at once; the clock waits for all of them |
| `RUN_STARTED` | `starts_at`, `ends_at`, `seconds_per_minute` | Store the clock |
| `MESSAGE` | `id`, `bank`, `customer{id,name,accounts}`, `text`, `transfer_ref?`, `attachments` | Understand, then reply or open a case |
| `ACTION_RESULT` | `action_id`, `result` | Continue the case |
| `CALLER_UPDATE` | `message_id`, `info`, `evidence_id`, `text`, `attachments` | New evidence; reconsider |
| `TRANSFER_SEEN` | `action_id`, `account_id`, `transfer` | Extend the trace |
| `FREEZE_LAPSED` | `freeze_id`, `account_id`, `amount` | Money is loose again; reconsider |
| `RULE_CHANGE` | `bank`, `withdrawn`, `document`, `freezes_under_review` | Replace the rule for this run; re-confirm those freezes |
| `RUN_ENDED` | none | Stop acting, keep records |

`customer` comes from the login and is always true. `customer.accounts` lists only their accounts at **connected** banks.

## Reads (instant, no city time)

| Request | Notes |
|---|---|
| `GET /v1/documents` | `issuer`, `format=TEXT\|PDF`, `limit` up to 50, `offset`. Follow `next` until `null`. Works without a run |
| `GET /v1/documents/{id}/file` | PDF |
| `GET /v1/runs/{run}` | Status `JOINING`, `RUNNING`, `ENDED`; city time; message, case, action and freeze ids |
| `GET /v1/runs/{run}/inbox?after=n` | Every event after `n`, in order. Used to catch up |
| `GET /v1/runs/{run}/documents` | As above, with `withdrawn_at` |
| `GET /v1/runs/{run}/actions/{id}` | `result` is `null` until finished |
| `GET /v1/runs/{run}/freezes/{id}` | `STARTING`, `ACTIVE`, `UNDER_REVIEW`, `LAPSED`, `RELEASED` |
| `GET /v1/runs/{run}/files/{id}` | A caller's PDF |
| `GET /v1/runs/{run}/transfers/{ref}` | Both sides, amount, time, memo. `CASH` can replace an account |
| `GET /v1/runs/{run}/accounts/{id}` | See below |
| `GET /v1/runs/{run}/accounts/{id}/transfers` | Newest first, at most 200; use `from` and `to` for older ones |

**Connected bank (`view: FULL`):** `type`, `opened`, `monthly[{month,in,out,count}]` for up to 7 months, `customer_id`, `owner`, `phone`, `sim_changed`, `balance`, `freezes`.

**Unconnected bank (`view: LIMITED`):** only `type`, `opened`, `monthly`, `own_freezes`. Its transfer list covers tonight only, with `dealt_before` in place of `other` and `memo`. Freeze requests still work.

**Check:** whether `GET /transfers/{ref}` names the other account when one side is at an unconnected bank. If it does, tracing can continue through that bank.

## Writes

| Request | Body | Notes |
|---|---|---|
| `POST /v1/runs/{run}/banks/{bank}/connect` | `{token}` | Once per bank per run |
| `POST /v1/runs/{run}/messages/{id}/reply` | `{message}` | Needs no case, takes no city time |
| `POST /v1/runs/{run}/cases` | `{message_ids}` | `201 {case_id}`. `409 MESSAGE_IN_CASE` returns the existing `case_id` |
| `POST /v1/runs/{run}/cases/{id}/messages` | `{message_id}` | A message can be in one case only |
| `POST /v1/runs/{run}/cases/{id}/actions` | Below | `202 {action_id, ready_at}`; the result comes later as `ACTION_RESULT` |
| `POST /v1/runs/{run}/cases/{id}/close` | `{outcome, message_to_caller, report_to_bank, evidence}` | Final. Does not confirm temporary freezes |

`POST /v1/runs` and `/stop` work only on the Test Runner. Body: `{problem, team_url, seconds_per_minute}`. Two runs can be active at once.

## Actions

| `type` | Fields | City minutes | Real time at 9 s |
|---|---|---|---|
| `WATCH_ACCOUNT` | `account_id`, `minutes` (5-30) | 1 | 9 s |
| `ASK_CALLER` | `info`, `message_id?` | 5 | 45 s |
| `REQUEST_FREEZE` | `account_id`, `amount`, `basis`, `evidence[]`, `channel?` | usually 6 | 54 s |
| `CONFIRM_FREEZE` | `freeze_id`, `basis`, `evidence[]` | 3 | 27 s |
| `RELEASE_FREEZE` | `freeze_id`, `reason`, `evidence[]` | 2 | 18 s |
| `ESCALATE` | `account_id`, `amount`, `evidence[]` | 8 | 72 s |
| `SEND_CODE` | `account_id` | 1 | 9 s |
| `LIST_REQUESTS` | none | 1 | 9 s |

- `basis` is the id of the document that allows the action. `channel` is only `NIGHT`, and only if the document asks for it.
- `info` is one of: `TRANSACTION_ID`, `AMOUNT_AND_TIME`, `RECIPIENT`, `PAYMENT_PROOF`, `ONE_TIME_CODE`, `RECENT_ACTIVITY`, `POLICE_REPORT`, `HOW_IT_HAPPENED`, `SOURCE_OF_MONEY`.
- Without `message_id`, `ASK_CALLER` asks the **first** caller. Always send it when a case has several.

**Results**

- Ask: `AVAILABLE` (with `evidence_id`, `text`, `attachments`), `LATER` (a `CALLER_UPDATE` may follow), or `NONE`.
- Freeze, confirm, release: `ACCEPTED` or `REJECTED` with `reason`; freezes also give `freeze_id`, `kind`, `renewed?`.
- Escalate: `APPROVED` with `evidence_id` (`AP-`), or `REFUSED` with `reason`.
- Code: `phone`, `code`.

## Evidence ids

| Form | Meaning |
|---|---|
| `TX-...` | A transfer that **reached the account** being frozen |
| An account id | An account check; valid only after we looked it up in this run |
| `ST-...` | A caller's statement |
| `AP-...` | An approval |
| `F-...` | A caller's file |

## Rejection reasons and next step

| `reason` | Next step |
|---|---|
| `BASIS_INVALID` | Re-read the run's documents, pick the one in force, retry once |
| `EVIDENCE_MISSING` | Compare with the rule, gather what is missing |
| `POLICE_REPORT_REQUIRED` | Ask for `POLICE_REPORT`; send the file id |
| `OVER_LIMIT` | `ESCALATE` if the rule allows, or a lower amount the rule allows |
| `WRONG_CHANNEL` | Add or remove `channel` as the document says |
| `DUPLICATE_REQUEST` | Do not repeat; use `LIST_REQUESTS` to find the first one |
| `INSUFFICIENT_BALANCE` | Look up again, follow money that left, freeze what remains |
| `FREEZE_ENDED` | Look up the freeze; consider a new request |

## Failures

| Answer | Meaning | Do |
|---|---|---|
| `503 BANK_UNAVAILABLE` | It did **not** happen | Retry with backoff, same key |
| `504 BANK_TIMEOUT` | It **may** have happened | Reconcile first (`reliability` skill) |
| `SLOW_DOWN` | Over the rate limit | Wait and resend |
| `409 KEY_REUSED` | Our bug: same key, different body | Stop and log |
| `403 BANK_NOT_CONNECTED` | Needs a connected bank | Use another route; do not retry |
| `409 RUN_FINISHED`, `CASE_CLOSED` | Too late | Record it; do not retry |

`Idempotency-Key` is accepted on actions, but the spec says only "**if** the bank recognises a key". Treat it as helpful, not as a guarantee.

## Outcomes

`RECOVERED` all stolen money frozen. `PARTIAL` part of it. `LOST` none. `REJECTED` not a theft, or not a request to act on. `DUPLICATE` another case covers it. `RELEASED` a wrong freeze was lifted. `RELEASE_REFUSED` the freeze stays.

**A freeze that is still temporary or under review when the run ends does not count.**

## Also stated in the Test Runner's `/API.md`

Read on 1 Jan 2027. These points are not in the OpenAPI file, and we have not tested them.

- The same team reference always gives the same key, so a new container does not change it. `R-1` can therefore return under the same key.
- **The first message (`MSG-`) is not a statement.** Only an `ST-` id is.
- Evidence lasts the whole run, but statements and police reports count only in the case of the caller who gave them.
- **A closed case accepts actions again while one of its freezes is under review.**
- `FREEZE_LAPSED` is not sent for freezes that end with the run.
- A watch ends early if its case closes.
- After `BANK_TIMEOUT` there is no `action_id`.
- `test-1` to `test-6` have two cases each and take 10 to 12 real minutes at 9 seconds a minute.
- "Send again" in the dashboard repeats an event, which is an easy check for duplicates.
