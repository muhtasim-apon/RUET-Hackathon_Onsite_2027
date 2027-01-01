---
name: functional-requirements
description: Use when implementing, reviewing or accepting any Golden Hour behaviour (FR-01 to FR-19, OP-1 to OP-4), to see exactly what the system must do, when a feature counts as done, which skill and tests cover it, or which requirements are still missing.
---

# Functional requirements

What the system must do. The master list with sources is `docs/REQUIREMENTS.md`; this skill says when each item is **done**. Keep the ids the same in both.

## How to use

1. Find the requirement. Build the smallest version that meets every "done when" line.
2. Follow the named skill for how.
3. Run the named tests, then see it work on the Test Runner.
4. Report status by id: done, partly done (say what is missing), or not started. Never mark done from reading code alone.

**Priority:** *Must* is needed for a run to finish with defensible decisions. *Should* earns marks but follows the Musts. *Optional* comes last.

## Receive and connect

**FR-01 Accept events** (Must; `city-api`; EV-01 to EV-04, EV-07, EV-09, EV-10)
- A wrong or missing key gets `401`, and nothing is saved.
- The event and its job are saved together before `200`. If saving fails, the answer is not `200`.
- The same event, sent many times, is processed once.

**FR-02 Connect banks** (Must; `city-api`; EV-08)
- Every bank that sends a token is connected without help, with retries.
- Banks that send none are treated as unconnected, not as an error.

## Understand

**FR-03 Understand messages** (Must; `llm-integration`; LA-01 to LA-03, LA-06, LA-08)
- Bangla, Banglish and English versions of one story give the same facts.
- Amounts are whole Taka, including Bangla digits, `k`, `hajar` and `lakh`.
- Unknown facts stay unknown. An id not in the text is rejected.

**FR-04 Read PDFs** (Must; `llm-integration`; LA-04, LA-05, LA-07)
- Text and scanned files are read, or reported as unreadable, and the case goes on.
- Each claim is compared with bank records. The record wins, and the conflict is saved.

**FR-05 Route each message** (Must; `fraud-decisions`; CA-02 to CA-04, CA-09, CA-10)
- Every message ends in a reply, a new case, an existing case, or a recorded reason to ignore it.
- Two reports of one theft share a case. Two thefts do not.

**FR-06 Check the person** (Must; `fraud-decisions`; CA-05, CA-06, CA-13, CA-15)
- No action on, or private fact about, an account whose link to the caller is unproven.
- A one-time code is compared in code, and a recent SIM change lowers its value.

## Investigate

**FR-07 Trace money** (Must; `fraud-decisions`; MO-01 to MO-05, MO-07 to MO-10)
- Splits, several hops, merges, circles and cash are handled.
- The total traced never exceeds the loss. Gaps are recorded as doubts.
- Money that moves after the first lookup is still found.

**FR-08 Ask the caller** (Must; `fraud-decisions`; CA-01, CA-07, CA-08)
- Ask only when the answer could change the decision and records cannot give it.
- The right caller is asked, never twice for the same thing without a reason.
- `NONE`, `LATER` and silence do not stop the case.

**FR-09 Judge involvement** (Must; `fraud-decisions`; MO-06, CA-10)
- Each account considered has a level, with signals for and against.
- Receiving traced money alone never gives the highest level.

## Apply the rule and act

**FR-10 Find the rule** (Must; `bank-policy`; PO-01 to PO-03, PO-07, PO-10)
- The `basis` is a city document for that bank, in force on the city date, that allows this action.
- All evidence it needs is listed and held before the request.
- A bank's own notice is never a basis.

**FR-11 Freeze, confirm, release, escalate** (Must; `bank-policy`, `fraud-decisions`; PO-06, PO-08, PO-09)
- The amount is no more than the traced money in that account and the bank's limit.
- Each rejection reason leads to its own next step.
- No freeze we want is still temporary or under review at the end.
- A freeze whose reason has gone is released without being asked.

**FR-12 Refuse and answer** (Must; `fraud-decisions`; CA-02, CA-03, CA-11, CA-12, CA-14)
- Refusals are polite, clear, and do not show how we trace.
- Ordinary answers come from the bank's documents and notices, or say that we do not know.

**FR-13 Close cases** (Must; `fraud-decisions`; MO-04, LA-09, FA-09)
- Every case has a true outcome, a message in the caller's language and a separate report to the bank.
- Nobody is promised that money will be returned.

**FR-14 Follow rule changes** (Must; `bank-policy`; PO-04, PO-05)
- Later requests use the new document, in that run only.
- Every freeze under review is confirmed under the new rule, or let go with a reason.

## Show

**FR-15 Record the work** (Must; `case-records`; RE-01 to RE-04)
- Each case shows ordered steps with time and result; reasons with documents and evidence; doubts; and one cost figure.

**FR-16 Admin panel** (Must; `portal-frontend`; PT-03, PT-04)
- Sign in, approve, suspend, bank status, activity across banks, failures, and LLM cost in total and per case all work on real data.

**FR-17 Bank portal** (Must; `portal-frontend`; PT-01 to PT-03, PT-07)
- Sign up, wait, sign in, list cases and freezes, and follow a case step by step.
- Urgent and unsure cases are easy to spot.

**FR-18 Bank notices** (Must; `bank-policy`, `portal-frontend`; PT-05, PT-06, PT-08)
- Add, replace and remove each change the very next answer, without a deployment.

**FR-19 Independence from the portal** (Must; `portal-frontend`; PT-03)
- Cases of banks with no account, pending or suspended are handled the same way.

## Optional, 2 marks each

Build in this order; the first two reuse data that already exists.

| Id | Done when | Skill |
|---|---|---|
| OP-4 Private logs | A search of all output finds no victim's phone number (RE-04) | `case-records` |
| OP-1 Linked cases | Two victims whose money reached one criminal account are linked, with the reason (CA-10) | `case-records` |
| OP-2 Money map | The portal draws the route bank by bank, with the frozen parts marked | `portal-frontend` |
| OP-3 Officer corrections | An officer's correction changes a later similar case, and that case shows it | `case-records` |
