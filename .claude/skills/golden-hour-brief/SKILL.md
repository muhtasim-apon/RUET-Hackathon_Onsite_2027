---
name: golden-hour-brief
description: Use before starting or finishing any feature in the Byte City Golden Hour project, or when asking what to build next, whether something is in scope, what earns marks, or whether an approach breaks the event rules.
---

# Golden Hour brief

Build an autonomous service that reads customers' messages, follows stolen money across five banks, freezes it under each bank's own rules, and explains every decision. No person helps during a run.

## Before a feature

1. Find its id in `docs/REQUIREMENTS.md`. If it has none, do not build it. Read its done-checks in `functional-requirements` or `non-functional-requirements`.
2. Check the time against `docs/BUILD_PLAN.md`. Prefer a thin version that works over a complete one that does not.
3. Find its rows in `docs/TEST_MATRIX.md`. Write the P1 tests with the code.
4. If the problem is unclear, use `problem-analysis`. If a fact is unverified, use `golden-hour-research`.
5. Open the skill for that area.

## Event rules that can cost marks or a place

- Only today's code. Do not copy from earlier projects.
- Only the city's API and dashboard. Do not open or decode the image's files.
- Nothing that fits one particular problem, person or account.
- Do not share the key, team reference, judges' problems or demo.
- No real people's data.
- You may be asked to explain any line.

## The balance to protect

Freezing everything and freezing nothing are both wrong. When unsure, take the smallest step that keeps options open: look up more, watch, ask one useful question, or freeze temporarily for no more than the traced amount. Record the doubt.

## Done means

- It works against the Test Runner, not only in unit tests.
- Its P1 tests pass.
- Its steps and reasons appear in the case record.
- It still works after a restart.
