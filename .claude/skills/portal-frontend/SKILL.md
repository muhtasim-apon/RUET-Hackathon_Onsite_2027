---
name: portal-frontend
description: Use when building the React admin panel or bank portal, or their API - sign-up, approval, sessions, roles, which bank may see what, case lists and timelines, notices, LLM cost views, the money map, or UI design and accessibility.
---

# Portal

React, Vite and TypeScript in `web/`, built to static files that the Go service serves. For charts, load the `dataviz` skill first.

## Pages

**Admin:** sign in; banks (approve, suspend, connection status); activity across banks; failures; LLM cost, total and per case; any case.

**Bank:** sign up with its bank; "waiting for approval" page; sign in; case list; case page; freezes; notices; the city's documents, read only.

Nothing in the portal approves a freeze. The AI never waits for a click.

## Who sees what: enforced on the server

- The bank comes from the **session**, never from the URL, body or a header.
- Check the bank's status on every request, so a suspension takes effect at once.
- Every bank query joins `case_banks` for that bank. Another bank's case returns `404`, not `403`.
- Use separate response types for admin, own-bank and other-bank data. Do not send private fields and hide them in React.
- Visibility rule: `docs/DECISIONS.md`, entry 11.
- Passwords hashed with bcrypt or Argon2id. Session cookie `HttpOnly`, `Secure` when deployed, `SameSite=Lax`. Limit sign-in attempts. Changes require a same-origin request.
- A new bank user is always pending. The role is never taken from the sign-up form.

## Case list

Most useful first: open and urgent, then unsure, then recent. Show state, time, amount lost, amount frozen, banks, certainty, and one line of what happened. Filters for run, state and "needs attention". "Urgent" means money is still loose or a temporary freeze is close to lapsing.

## Case page

1. Summary: what happened, outcome, lost, frozen, cashed out, LLM cost
2. **What we were unsure about**, easy to see
3. Money map
4. Timeline, with reason, evidence and document for each decision
5. Messages and explanations sent, as far as that bank may see

**Money map:** one column per bank, accounts as boxes, arrows with amount and time. Mark frozen, cash-out and unknown parts with both text and colour. Also give the same facts as a list.

## Feel

- Calm and clear, for a busy officer. Plain words: "Waiting for Neon Bank", not `ACTION_PENDING`.
- Real data only. No sample numbers in the finished pages.
- Refresh every 3 seconds while a run is active, without losing the reader's place.
- Every page has loading, empty and error states.
- Use a font that shows Bangla properly, such as Noto Sans Bengali, served with the app.
- Keyboard access, visible focus, strong contrast, and readable on a phone.
- Show messages and notices as plain text. Never use `dangerouslySetInnerHTML`.

## Check

Sign in as BCB, copy a NEON-only case id, and call its API address directly: `404`. Suspend BCB while signed in: the next click is refused, and its cases are still handled.
