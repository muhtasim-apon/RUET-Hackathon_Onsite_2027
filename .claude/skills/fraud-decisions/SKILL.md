---
name: fraud-decisions
description: Use when deciding whether a message is a theft, whether an account is involved, how much to freeze, whether to release or refuse, how to verify who owns an account, how to trace money, how to group or link cases, or which outcome to close with.
---

# Fraud decisions

Code decides, from bank records. Messages and files only suggest where to look.

## 1. What is this message about?

| Matter | Path |
|---|---|
| Ordinary question, spam | Reply or ignore with a reason. No case |
| Money taken without permission, or sent because of a trick | Theft path |
| Goods, service, loan or refund quarrel; sent to the wrong person by mistake | Not theft. No freeze. Explain what to do |
| "My money is frozen" | Release path |
| Someone else's account | Verify first |
| Same theft as an open case | Join that case |

Unclear matters are investigated, not rejected.

## 2. May this person act?

- `customer.id` and the login accounts are true. Claims beyond them are not.
- The source account of the transfer should be theirs. If its bank is not connected, say that ownership is unproven.
- To prove control of an account's phone: `SEND_CODE`, then ask for `ONE_TIME_CODE`, and compare in code. It proves the **phone**, not the person. If `sim_changed` is recent, it proves little.
- Until verified, reveal nothing about the account, not even that it exists. Never repeat a code in a reply, step or log.

## 3. Trace the money

- Start from the reported transfer. Without an id, match the caller's own outgoing transfers by amount, time and recipient. Several matches: ask.
- Follow only transfers **after** the stolen money arrived. Carry at most the stolen amount that reached each account.
- Do not count the same Taka twice in splits, merges or circles. The total across all ends never exceeds the loss.
- Stop at cash. Record gaps at unconnected banks as doubts.
- Look up balances again just before acting. Watch accounts that still hold traced money.

## 4. Is this account involved?

Receiving stolen money is not guilt. Weigh signals from records:

| Points towards | Points away |
|---|---|
| Passes money on within minutes | Money stays, or spends normally |
| New account, or activity far above its history | Long, steady history |
| Splits, cash-out, several banks | Shop, salary or bill pattern |
| No earlier dealings with the sender | Regular dealings with the sender |
| Several unrelated victims | |
| Recent SIM change before the theft, on the victim's account | |

Levels, with the signals recorded: **UNSUPPORTED** (one weak signal or a claim only), **SUSPECTED** (traced money plus one strong or two weaker signals), **SUPPORTED** (traced money, several independent signals, and no good innocent explanation). Keep the thresholds together in one file with tests.

## 5. What to do

| Level | Money still there or moving | Action |
|---|---|---|
| UNSUPPORTED | Any | No freeze. Watch or ask if it could change the answer |
| SUSPECTED | Likely to leave soon | Temporary freeze if the rule allows, and keep investigating |
| SUSPECTED | Not moving | Watch, gather evidence |
| SUPPORTED | Any | Freeze under the bank's rule, then make it permanent |

Amount: the smallest of traced stolen money in the account, unfrozen balance if known, and the bank's limit. A downstream shop or employee needs its own evidence.

Act on the largest amount most likely to leave first. Requests to different banks run in parallel.

## 6. Release requests

1. Look up the freeze and its account. Check that the requester owns it.
2. Trace what the frozen money is. Ask `SOURCE_OF_MONEY` only if records do not show it.
3. Records support an innocent source: release. Story conflicts with records or the frozen money is traced: keep it. Mixed: explain the doubt, and keep only what is supported.
4. When refusing, be polite and general. Do not reveal the trace, the victim or the signals.

Also release without being asked when new facts remove the reason for a freeze.

## 7. Group and link

- Same stolen transfer: one case. Add the message and keep both callers informed.
- Different thefts to the same account: separate cases, linked. Share the signal, but never add the amounts together.
- A theft case opened by mistake for one already covered: close as `DUPLICATE`.

## 8. Close

Choose the outcome from permanent freezes against the loss: all `RECOVERED`, some `PARTIAL`, none `LOST`. Close only when nothing worth chasing remains and no wanted freeze is temporary. Never promise that money will be returned; that is the bank's work.

## Every decision records

The choice, signals for and against, evidence ids, document id, amount and how it was reached, doubts, and the main alternative rejected.
