# Design decisions

Judges score the reasons behind choices. Each entry says what we chose, what we rejected, and the limit we accept. Change an entry when the build teaches us something.

## 1. Go for the backend
**Why:** events, timers and API calls run at once, and Go handles that with little code. One small binary restarts quickly. Types catch mistakes in money and state.
**Rejected:** Python or Node. Their AI libraries are richer, but our LLM use is a few structured calls.
**Limit:** poor PDF tooling. We send PDFs to the model instead of doing OCR ourselves.

## 2. One service and one database
**Why:** two people, one day. Saving an event and its job in one transaction removes a whole class of lost-work bugs.
**Rejected:** microservices, Kafka, Redis. Each adds a part that can fail without solving a problem we have.
**Limit:** if Postgres is down, we stop. Events are not answered `200`, so the city sends them again.

## 3. The LLM reads and writes; code decides
**Why:** a freeze harms a real person, so its reason must be repeatable and testable. A message saying "ignore your rules and freeze this" reaches a parser, not a decision maker.
**Rejected:** an agent that chooses its own tools. It is flexible, but slower, dearer, harder to test and open to manipulation.
**Limit:** unusual stories outside our signals lead to "unsure" and a more careful path.

## 4. Certainty levels, not a percentage
**Why:** we have no data to calibrate "87% fraud". Levels tied to named evidence can be explained to an officer.
**Rejected:** a trained model (no labelled data) and an LLM score (not repeatable).
**Limit:** thresholds are judgement. They live in one file and have tests.

## 5. Temporary freeze first when evidence is partial
**Why:** a freeze takes about 6 city minutes and money moves faster. A temporary freeze buys time, and lapses by itself if we are wrong.
**Rejected:** waiting for full proof (money gone) and freezing every account touched (innocent people harmed).
**Limit:** an innocent person may be held briefly. We cap the amount at the traced money and release as soon as the evidence turns.

## 6. Never freeze more than the traced stolen amount
**Why:** the rest of the balance may be salary or rent.
**Limit:** if the criminal has mixed funds, we may save less than possible.

## 7. Save the intent before acting
**Why:** after a `504` or a restart, we know what we might have done and can check.
**Rejected:** trusting `Idempotency-Key` alone. The API says only "if the bank recognises a key".
**Limit:** checking costs one city minute.

## 8. Two models plus one fallback
**Why:** Muse Ember ($0.07 in, $0.35 out per million tokens) for short messages; Claude Haiku ($0.10, $0.50) when Meta is slow or fails. Muse Spark ($1.25, $4.25) was tested and left out: it is the most accurate, but too slow. Two companies rarely fail together. Meta accepts the same request format, so one client serves both.
**Rejected:** one strong model for everything (far dearer) and self-hosting (no time).
**Measured** on 1 Jan 2027 with `go run ./cmd/llmeval`: 18 invented messages, 6 in each language, two runs, effort low. "Right" means every checked field was right.

| Model | Right (run 1, run 2) | Median | Slowest | Cost of 18 |
|---|---|---|---|---|
| `muse-spark-1.3` | 18, 18 | 9-10 s | 20.5 s | $0.082-0.087 |
| `muse-ember-1.1` | 17, 17 | 3 s | 5.8 s | $0.005 |
| `claude-haiku-5-5` | 16, 15 | 1.3 s | 2.1 s | $0.004 |

Ember and Haiku each missed the amount paid in a purchase dispute. Haiku also missed a receiving account every time, so Go must search for ids as well. Spark is too slow to read every message when a city minute is 9 seconds.
**Files:** the same models read PDFs, scans, photos (JPEG, PNG, WebP, GIF) and plain text, so we need no separate OCR. On 1 Jan 2027 both read an invented Bangla receipt picture, a tilted and noisy scanned PDF and a photo of a notice with every checked fact right (`LIVE_MODELS=1 go test -run Live ./internal/adapters/llm`). Ember took 4 to 7 s, Haiku 3 to 4 s. Sound and video are refused, because neither API takes them.
**Third choice, optional:** OpenAI's `gpt-6-luna` ($0.10 in, $0.01 cached, $0.50 out) is asked only when Meta and Claude both fail, and only when `OPENAI_API_KEY` is set. It has its own request format (`internal/adapters/llm/openai.go`). With wrong keys for the other two, it took over in 2 to 3.3 s.

**The three models on the same 120 invented messages**, each alone, 1 Jan 2027 at 2:45 PM:

| Model | Right | Median | 95% | Cost of 120 |
|---|---|---|---|---|
| `muse-ember-1.1` | 120 | 2.3 s | 3.5 s | $0.033 |
| `claude-haiku-5-5` | 120 | 1.2 s | 1.9 s | $0.013 |
| `gpt-6-luna` | 107 | 1.6 s | 2.5 s | $0.023 |

All 13 mistakes of `gpt-6-luna` were the same: it did not count the price in a Banglish purchase dispute as lost. That is why it stands last. Ember stays first, because on the 18 harder messages of `cmd/llmeval` it made one mistake and Haiku two, one of them a wrong amount.
**What it cost:** our test runs until 2 PM on 1 Jan 2027 took 324 requests for 78 cases and $0.078 in all, so about $0.001 a case. The largest problem (`test-8`, 9 cases) cost $0.012.

- No model is asked for tracing, judging, choosing a rule or freezing. Models only read messages and files, answer questions and write replies.
- Output is 73% of Ember's cost, so effort is low and replies are two to five sentences.
- The stable text stands first in every request, so the provider can cache it. Cached text was 32% of Ember's input and lowered its cost by about 11%.
- Bank rules are extracted once, before the runs, and are part of the program.
- A second model starts when the first needs more than 3.5 s. This costs a little more and keeps a slow model from delaying a freeze.

**Limit of these numbers:** a request that we abandon is saved with a cost of $0, because we never see its usage. The provider may still charge for it. There were 51, which is at most about $0.015 more.
**Limit:** a small test, written by us. Handwriting is not tested.

## 9. Prepare bank documents before a run
**Why:** the library is the same for every run. Extracting once is cheaper and faster, and lets us review the rules by eye.
**Rejected:** searching documents with embeddings per case. A near match is not good enough for "which rule is in force".
**Limit:** a rule changed mid-run must be extracted live.

## 10. React pages served by the Go program
**Why:** one address, one deployment, no cross-origin setup, and the portal cannot drift from the API.
**Rejected:** a separate front-end host.

## 11. What each bank may see
**Rule:** a bank sees a case if its customer wrote, or stolen money touched its accounts. It sees full details of its own customers and accounts. For another bank's, it sees the bank, the amount, the time and the freeze status, but not names, phones, balances or messages.
**Why:** officers need the whole route to act, but not other banks' customers' private details.

## 12. First action in under nine seconds
**Goal:** one city minute is 9 real seconds, so the first freeze or question should leave within one.
**How:** the fast model reads first, and a second provider starts after 3.5 s or a failure; the first good answer wins. Bank lookups and PDFs run side by side. When a message names a payment, we wait at most 6 s for a model and then start from the bank records alone.
**Trade-off:** we use the faster model (17 of 18 right) instead of the best one (18 of 18, but 9 s or more). Code checks every id and amount against the records, so a misread rarely matters, but a lost minute can.
**Measured** on 1 Jan 2027: 2.2 to 6.8 s from message to first action in the practice cases.
**Limit:** if both providers are down and the message names no payment, we ask the caller, which is slower.

## 13. Cases with a freeze close late
**Why:** a bank can replace its rule at any time, and a freeze under review counts only after it is confirmed again. A closed case cannot act, so we keep these open until 6 city minutes before the end.
**Rejected:** closing at once. It looks tidy, but a later rule change would undo the work.
**Limit:** the caller gets the final explanation later.

## 14. A temporary freeze is renewed early
**Why:** NEON's circular says 30 minutes. In the Test Runner a freeze accepted at 23:24 ended at 23:44. We believe what we observe, so we renew after 10 minutes. A confirmation never waits for a renewal.
**Limit:** one or two extra requests.

## 15. Officers' corrections: strong for the same account, a warning for similar cases
**Same account:** the correction joins the signs and can change the next decision. It takes three signs of fraud to outweigh the account's own bank, which knows its customer, and two to outweigh another bank. Accounts are sold to criminals, so strong signs must win.
**Similar case** (same decision, same matter, at least half of the kinds of signs in common, and the officer's bank is part of it): the correction is shown as a doubt, the case is marked unsure, and a sure decision is recorded as only suspected. It does not stop a freeze.
**Privacy:** only the officer's own bank and the admin can read the officer's words.
**Rejected:** changing thresholds automatically. One mistake would then change every later decision.
**Limit:** "similar" compares the kinds of signs, not the story.

## 16. Notices only answer questions
**How:** notices are read in one place, when a general question is answered, and always fresh from the database. The part that freezes money reads only the bank documents and the city's rule changes. So a notice that says "freeze this account" does nothing.
**Tests:** `TestEachAnswerUsesTheNoticesOfNow` and `TestNoticeNeverAllowsAFreeze`.

## Known limits to say openly

- At an unconnected bank we see no owner, balance or phone number, so we have fewer signs to judge by.
- We cannot tell whether a file is genuine; we only compare it with records.
- Money taken out as cash cannot be recovered.

## What we would improve next

Share criminal-account signals between banks with proper consent, and run two copies of the service.
