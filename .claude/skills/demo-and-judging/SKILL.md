---
name: demo-and-judging
description: Use when preparing the submission form, README, diagrams, judges' visit, four-minute presentation or answers to judges' questions for Golden Hour.
---

# Demo and judging

Judges reward reasons, evidence and honesty. Show the live system and never claim something that has not been tested.

## Submission form

Team name and reference; full event URL; front-end URL with one admin and two approved bank logins (BCB, NEON); GitHub link; stop and restart steps; optional tasks finished and how to check each. Claim an optional task only after doing the judge's check ourselves.

## Four minutes

An organizer starts a problem about 5 minutes before, so work is already in progress.

| Time | Show |
|---|---|
| 0:00-0:30 | The problem: money crosses banks in minutes, and a wrong freeze hurts someone innocent |
| 0:30-1:45 | A live case: message, money map, rule, freeze, reason, **doubt** |
| 1:45-2:30 | A case where we refused or released, and why |
| 2:30-3:15 | Design: the model reads, code decides, intent saved before action. What we rejected |
| 3:15-3:45 | A failure handled, from the real timeline |
| 3:45-4:00 | Cost per case, known limits, what comes next |

Choose cases by kind, because the new problem will have different ones. Keep an earlier finished run open as a backup. Both people speak.

## Likely questions

Prepare a short answer **and the page or file that proves it**:

- Why not let the AI decide? What if a message tells it to freeze?
- How do you know an account is involved? Show one you chose not to freeze.
- What if you froze the wrong person?
- The bank times out. Do you freeze twice?
- We stop your server now. What happens?
- A rule changes during a run. Which cases are affected?
- Can NEON see BCB's customers? Prove it.
- What does a case cost? What happens when Meta is down?
- Why Go? Why one service? What would you change with more time?
- Explain this function.

If you do not know, say so and say how you would find out.

## Diagrams and README

Keep the Mermaid diagrams in `docs/ARCHITECTURE.md` equal to the code. The README says what it does, how to run it, how to test it, the main decisions, the limits, and which AI tools helped.

## Practice

Two timed rehearsals. In one, restart the backend on purpose while talking.
