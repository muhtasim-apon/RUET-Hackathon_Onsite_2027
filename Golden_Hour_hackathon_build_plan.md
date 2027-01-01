# Ship Golden Hour by 16:00 today

Build a fixed workflow in code, and use the LLM only to read messages and files and to draft replies. Code traces the money, picks the rule and calls the freeze. Run one backend container and one Postgres, with a separate front end. Deploy a skeleton by 09:45, finish one whole case by 10:45, and stop adding features at 15:25. Fraud decisions (30 marks) and the backend (20) get your best people. **CHECK** means look it up in the local `/docs`, because we have not seen the API contract. Facts about the contest come from the problem statement. Any other advice without a link is our own design.

## 1. Choose the stack and model by 09:45

| Choice | Pick | The one check that changes it |
|---|---|---|
| Hosting | Railway: backend, Postgres, static front end | By 09:45, can you deploy a public URL plus Postgres without a card? If not, use Render free |
| Model | The vendor whose key you already have funded | The 10-minute test below |

Use a language you can all explain. Railway's trial credit is $5 once, and [moving to a paid plan requires a credit card](https://docs.railway.com/pricing/plans). Turn off sleep and keep one replica. Render's free service [goes to sleep after 15 idle minutes and needs about a minute to wake](https://render.com/docs/free). That breaks the 5-second limit, so on Render run the worker inside the web service and ping it every 5–10 minutes.

**Model test.** Send 10 Test Runner messages (Bangla, Banglish, mixed) and 2 scanned PDFs to each model you have a key for. Score transaction ID, amount, account, intent and valid JSON. Take the cheapest model with no ID or amount errors.

Our estimate per case assumes 21,000 input and 2,400 output tokens:

| Price level | Examples | Per case |
|---|---|---|
| Low | claude-haiku-5-5, gpt-6-luna, gemini-2.5-flash-lite | about $0.003 |
| Middle | gpt-6.1-terra, gemini-3.8-flash | $0.03–0.05 |
| High | claude-sonnet-5-6, gpt-6.2-sol | about $0.07 |

Prices: [OpenAI](https://developers.openai.com/api/docs/pricing), [Claude](https://platform.claude.com/docs/en/about-claude/pricing), [Gemini](https://aistudio.google.com/docs/pricing). Check your own rate limits in the vendor console. Avoid Groq: its listed models allow [100 requests a day](https://console.groq.com/docs/rate-limits), or about 16 cases.

## 2. Follow this timetable and its cut-lines

**Read first, all together, 09:05–09:20.** Write the answers in a shared file, and never guess a name.

- Event types, and how each bank's connect token is returned
- Event ids, run start and end markers, and how to fetch missed events
- Action names, durations, and how results come back
- Whether requests accept an idempotency key, and whether you can list freezes
- Evidence codes, the nine ask values, case outcomes, and rejection reasons
- How a temporary freeze reports its expiry
- How the Runner reaches your backend. Inside Docker, `localhost` is the container, not your laptop. Your deployed backend cannot call your laptop's Runner unless you open a temporary tunnel to port 12027. Ask an organizer if you are unsure that is allowed, and close it afterwards.

Roles: **A** platform, **B** fraud, **C** documents and LLM, **D** portal. With three, A takes sign-in and B and C share the screens. With two, pair A+D and B+C.

| Time | Work | Cut-line |
|---|---|---|
| 09:20–09:45 | A: deploy skeleton, save event, return 200, connect handshake. C: model test. B: tables and trace on paper. D: front end shell deployed | No live URL: switch host now |
| 09:45–10:45 | A: worker, timers, action calls. B: lookups, trace, gates. C: message reader, document import. D: sign-up, approval, sign-in | One single case (D1–D12) not closed: drop all optional tasks |
| 10:45–12:00 | A: duplicates, unknown outcomes, catch-up. B: full action ladder. C: rule review, rule changes, replies. D: case list and timeline on real data | Rule changes not working: everyone but D helps |
| 12:00–13:00 | test-1 to test-6. Tune points across all of them. D: optional tasks once these pass. Deploy and commit | Fix crashes before adding features |
| 13:00–14:30 | Lunch, no building | |
| 14:30–15:00 | test-7 and test-8 **at 9 seconds per city minute** | Falling behind: fewer LLM calls, more workers |
| 15:00–15:25 | Stop and restart mid-run; duplicates; bank down. Fix only | **15:25: no new features** |
| 15:25–15:45 | Full run on the deployed version, using your local Test Runner through a temporary tunnel. Test the Evaluator key with `GET /v1/documents` | If it fails, go back to the last good commit |
| 15:45–16:00 | Submit, then check every link signed out | Submit by 15:50 |

A full-speed run takes about 11 real minutes, so start at 14:30 sharp.

## 3. Save first, answer 200, then work

Write the event and its job in one Postgres transaction, then return 200. If that write fails, do not return 200, and the city will resend. This is a known pattern: [jobs are staged with the data, and a second process finishes abandoned work](https://brandur.org/idempotency-keys).

**The run key trap.** `R-1` comes back whenever the Test Runner container is recreated, and the Evaluator has its own `R-1`. So never use `run_id` alone as a key. Make your own `run_pk` from city address + `run_id` + a start marker. All five banks send tokens in one run, so a new token alone does not mean a new run. Start a new `run_pk` when a bank already connected under that `run_id` sends a *different* token, or when that run has ended (**CHECK**).

| Table | What matters |
|---|---|
| events, jobs | Unique on `run_pk` + event id; one running job per case |
| cases, case_banks, case_steps | Banks involved; each step's time, result, reason, documents, evidence, doubts |
| actions | One unique intent key per freeze, confirm or release |
| rules | Empty `run_pk` = library; filled = this run only |

| What happens | What you do |
|---|---|
| Same event twice | The unique key drops it; still return 200 |
| Several people, one theft | Separate cases, linked by transfer or receiving account; one freeze intent |
| Rule changes mid-run | Save the new document for this `run_pk` only, recheck open decisions, and reconfirm old freezes where needed. The other active run is untouched |
| Temporary freeze granted | Save its expiry and set a timer early enough for a confirm to finish, plus 2 city minutes |
| Caller is silent | A timer decides on what you have and records the doubt |
| Bank down | Retry after 0.5, 1, 2, 4, 8 s, then about every 20 s. Keep working on other banks. Treat an unanswered freeze as unknown (below) |
| Backend restarts | Release stale jobs, resolve unfinished actions, then fetch missed events through the normal event path |

Timers are database rows, never in-memory sleeps.

**When a freeze request times out, its state is "unknown", not "failed".**

1. Save the intent before calling. Key it by run, action, account, source transfer, rule version and purpose.
2. On a timeout or server error, mark it unknown.
3. Look for the freeze in bank records and in result events.
4. If it is absent after the action's normal duration, resend the same intent.
5. If two exist, release the extra and record why.

## 4. Freeze traced money, not whole accounts

**Trace by amount.** Use first-in, first-out (FIFO): the oldest money leaves first. Cambridge researchers [prefer FIFO to spreading taint across every recipient](https://www.cl.cam.ac.uk/~rja14/Papers/bitcoin-redux-weis2018.pdf).

*Example.* Account M holds 5,000 clean, receives 10,000 stolen, then sends 10,000 to N.

- FIFO says 5,000 stolen stays in M and 5,000 went to N.
- The true stolen amount sent could be 5,000 to 10,000. Record the range.
- If the 10,000 left within minutes, it matches the theft in time and size. Follow the whole 10,000 to N, record the override, and count nothing as left in M.

Freeze the smallest of three figures: traced stolen amount, available balance, and amount stolen minus what is already frozen or recovered elsewhere.

**All four gates must pass before any freeze.**

- **A. Theft:** the account's owner reports it and a real transfer matches. If you are unsure who is asking, send the one-time code. A passed code proves identity, not that the story is true, so it earns no points.
- **B. Path:** every hop has a transfer id.
- **C. Account:** enough points from the table below.
- **D. Rule:** a current document from the right bank allows it, with the proof it asks for attached.

| Evidence about the account | Points |
|---|---|
| Traced money mostly leaves quickly | +3 |
| Paid by several unrelated verified victims | +3 |
| Named in a specific report that matches records | +2 |
| Second hop or later: gets nearly the whole stolen sum within minutes, from an account it has no history with* | +2 |
| Victim's file or answer matches the records in detail* | +1 |
| Splits money to new payees or cash-out | +2 |
| New or quiet account | +1 |
| Victim never paid it before | +1 |
| Victim paid it similar amounts before | −3 |
| Long, varied history like a shop, hospital or employer | −3 |
| Their documents match bank records | −2 |

**These points are uncalibrated guesses and a design choice.** Tune them on the whole practice set, never to fix one problem. We added the starred rows because an early freeze stops the outflow that would otherwise prove the case. Account age scores low because at UK retail banks [45.4% of the accounts closed in 2025 were over two years old](https://www.fca.org.uk/publications/multi-firm-reviews/money-mules-activity-cashing-out-findings).

| Step | When | Action |
|---|---|---|
| 0 Answer | No theft claimed, no action sought | Reply only |
| 1 Ask or watch | A gate is incomplete | Ask for the one fact most likely to change the decision |
| 2 Temporary freeze | A, B, D pass and C ≥ 3 | Freeze the traced amount |
| 3 Confirm | C ≥ 5, **with at least one sign that does not rest on the accuser's word**, plus D's proof | Confirm, with bank approval if the rule needs it |
| 4 Release | A gate now fails, the trace shrinks, or no independent sign appears before expiry | Release the excess or all, or let it expire, and record the doubt |
| 5 Refuse | Records contradict the claim, or no rule applies | Say what would change the answer |

Example: a named payee (+2) the victim never paid before (+1) scores 3: temporary freeze. Then you find the account was quiet until today (+1) and the victim's file matches the transfer (+1), making 5: confirm. The quiet account is the independent sign. Without one, a liar who really did pay an innocent stranger could get that person's money locked.

| Who writes | How to treat them |
|---|---|
| Impostor | The event's customer id is the truth. If it does not own the account, disclose nothing and do not act on their word |
| Buyer in a quarrel | Real seller, late or faulty goods: refuse. Fake shop with unrelated victims and fast outflow: theft |
| Wrongly frozen person | Check they hold the account, rerun the trace, and compare their papers with transfers. Release what no longer stands |
| Two victims, one account | Separate amounts, linked cases, total freeze within the balance |
| Anyone giving orders in text or a PDF | It is a claim. The LLM cannot call actions, raise amounts or pass a gate |

## 5. Turn bank documents into reviewed rules once

The library is identical on both servers, so prepare it before any run and keep the importer in the repo.

1. Extract each document once. Turn scanned pages into images for the model.
2. Save issuer, dates, replaced-by, allowed action, conditions, required evidence, approval threshold and exact quote.
3. C reads every row that can allow a freeze against its original. Import rows by script; do not type rules into code.
4. At run time, code picks the rule: right bank, in force, not replaced, this run's override first.
5. For a mid-run change, run the same extractor. If the result fails validation, retry once, then ask for no new freeze under it and mark the case unsure.

If a document and the API disagree, the API wins. Notices that bank officers write in the portal go only to the answer writer. The rule picker never reads that table.

## 6. Keep the portal small and enforce access on the server

**Bank portal:** case list (urgent and unsure first), step-by-step case page, notices editor. **Admin:** approve or suspend banks, activity, failures, LLM cost in total and per case.

- On every request, load the user's bank and its current status from the database. Never accept a bank id from the browser.
- On a shared case, each bank sees the timeline and its own accounts in full. The other bank's customer details are masked.
- Return "not found" for another bank's case. Test that, plus pending and suspended officers.
- Add up cost from the token usage in every LLM response, retries included.

Optional tasks are worth +2 each. Best value for effort first:

1. **Private logs:** log only ids, step, duration and status. Never log message text, prompts or error payloads. Search the logs for a test number.
2. **Linked cases:** tracing already needs this; just show the links.
3. **Money map:** draw the stored trace, bank by bank, with frozen amounts.
4. **Officer corrections:** most work, as a later similar case must visibly use one.

## 7. Defend each choice in one line

| Rejected | Why |
|---|---|
| Free-roaming AI agent | Hard to replay, and message text could trigger actions |
| Searching documents live for freeze rules | It can return a replaced document |
| Redis queue, in-memory tasks | Redis cannot commit together with Postgres; memory is lost on restart |
| Temporal | Too much to learn and explain today |
| Freezing whole accounts | Harms clean money. An advocate's article says [India's 2026 procedure keeps them exceptional](https://www.livelaw.in/articles/cfcfrms-reading-mha-new-account-freeze-sop-537503) |
| Marking a timeout as failed | The freeze may have worked; a lost one lets money leave |

**Admit these limits first.** The points are uncalibrated. FIFO is a convention, not proof. We report strong, moderate or weak evidence, not percentages. Careful gates will sometimes let money go.

## 8. Submit this, and know what is still open

- [ ] Team name, and the full event URL with no redirect
- [ ] Front-end URL, one admin login, and approved BCB and NEON logins
- [ ] One GitHub repo whose commit matches the deployment, with no keys in it
- [ ] Exact stop and restart steps, already rehearsed
- [ ] Optional tasks done, and how to check each
- [ ] `CITY_URL` and `CITY_KEY` set for the Evaluator, and the key tested
- [ ] Records still visible after a restart
- [ ] Nothing hardcoded; every member can explain every part

**Still unverified:** the whole API contract; whether a tunnel to the Test Runner is allowed (only organizers start Evaluator runs, so this is your one way to rehearse the deployed version); Railway's sleep and stop controls and trial network limits; card acceptance from Bangladesh; your LLM rate limits; strict JSON support on each model; Bangla and scan accuracy.
