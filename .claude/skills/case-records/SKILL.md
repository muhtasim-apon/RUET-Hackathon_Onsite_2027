---
name: case-records
description: Use when saving or showing what the system did and why - the case timeline, decision reasons, doubts, documents and evidence used, LLM cost per case, audit history, log privacy, linked cases, or officer corrections.
---

# Case records

Judges mark fraud decisions from these records, after the run. An unrecorded good decision earns little.

## Timeline

Add a step for each message, lookup that mattered, question, answer, decision, action, result, failure, retry, fallback and close. Steps are never edited; a correction is a new step.

Each has: order, city time, real time, kind, one plain sentence, result, and ids of related evidence, documents and actions. Write for a bank officer:

- Good: "Asked Neon Bank to freeze 50,000 Tk in NB-4471. This is the part of the stolen money that arrived at 11:04 PM."
- Bad: "REQUEST_FREEZE 202 ok"

Show failures honestly: "Neon Bank did not answer. We checked its list and found that our request had arrived."

## Decision

Save: what was decided, certainty level, signals for and against, evidence ids, document id and title, how the amount was reached, **what we were unsure about**, and the alternative we rejected. Build this from the values the code used. Do not ask a model to invent reasons afterwards.

If there were no doubts, say what was checked. Do not leave it blank.

## Cost

One number per case: the sum of its LLM calls, including failures. Calls before a case exists belong to the message and move with it. Share preparation costs separately as "library", not in a case. Call it an estimate.

## Private logs

- Log ids, kinds, durations and error codes. Never message text, names, phone numbers, codes, tokens, keys, prompts, model replies or raw bodies.
- Add a log handler that masks phone-like numbers, in Bangla digits too, and known secret fields. It is a safety net, not permission.
- Case records may hold what officers need, but not one-time codes. Raw events contain bank tokens, so never show them in the portal.
- Test by running a case with an invented phone number and searching all output.

## Optional tasks

**Linked cases:** when traced money from two cases reaches the same account and that account is at least SUSPECTED, save a link with the account and reason. Shared shops are not links.

**Officer corrections:** save the decision, the officer's verdict and reason, and the kind of matter and signals. When a later case at that bank has a similar pattern, show the correction and apply a small, defined change, such as requiring one more signal. It never loosens the evidence a bank rule needs, and its text is never treated as instructions.

## Check

Open a closed case after a restart. A person who did not build it can explain what happened, why, and what was uncertain within a minute.
