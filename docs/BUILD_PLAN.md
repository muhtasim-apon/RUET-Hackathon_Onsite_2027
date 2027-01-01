# Build plan

Two people, submission at 4:00 PM. **A** owns backend and AI. **B** owns portal and deployment. Keep `main` working and merge small changes often.

## Before splitting up (10 minutes, together)

- [ ] Register on the Test Runner dashboard; put `CITY_KEY` in `.env`
- [ ] Put `MODEL_API_KEY` and `CLAUDE_API_KEY` in `.env`
- [ ] Create the GitHub repository and make the first commit
- [ ] Agree on the tables in `ARCHITECTURE.md`. They are the contract between A and B

## Timeline

| Time | A: backend and AI | B: portal and deployment | Proof it works |
|---|---|---|---|
| to 10:00 | Event intake, runs, jobs, City client. Start extracting bank documents | Skeleton deployed to Render with Postgres; sign-in and roles | A run connects all banks; public URL is healthy |
| 10:00-11:30 | Understanding, trace, policy, decisions, freeze and close | Case list, case timeline, admin approvals, notices | `D1` to `D12` finish with defensible records |
| 11:30-1:00 | Duplicates, `503`, `504`, restart, rule change | Tenant isolation with tests, costs, money map | `test-1` to `test-6`; a restart mid-run |
| 1:00-2:30 | Lunch and prayer | | Leave a slow run going on the deployed version |
| 2:30-3:20 | `test-7` and `test-8` at 9 s; fix decisions | Linked cases, private-log check, Evaluator connection | Full run on the deployed version |
| 3:20-3:45 | **Feature freeze.** Fixes only | Submission form, logins, README, diagrams | Repository matches the deployment |
| 3:45-4:00 | Submit, then watch the service | Submit, then practise the demo | Form sent before 3:55 |

## First working slice

Build this thin path before anything deeper: event saved, banks connected, message understood, transfer looked up, one freeze requested, result received, case closed, steps visible in the portal.

## If late, cut in this order

1. Officer corrections
2. Money map animation and styling
3. Linked-case page (keep the records)
4. Admin charts (keep the numbers)

**Never cut:** saving events before answering, unknown-outcome checks, restart, tenant isolation, decision records.

## Stop and rethink if

- At 10:30 there is no complete thin slice: both people work on it.
- At 1:00 the deployed version has never finished a run: deployment comes before new features.
- A fix after 3:20 touches decisions or the database: do it only if a run fails without it.
