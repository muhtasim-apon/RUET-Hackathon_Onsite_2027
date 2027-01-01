# Research log

Method: the `golden-hour-research` skill. All entries are from 1 Jan 2027.

## Open questions, most important first

| Id | Question | Decision it affects | How to find out | Needs |
|---|---|---|---|---|
| Q-01 | What do the banks' freeze rules say? | Policy data, evidence planning | Read the whole library | City key |
| Q-02 | How well do Ember, Spark and Haiku read scanned Bangla PDFs? (Messages: answered, see `DECISIONS.md` entry 8) | Model routing | The same 2 PDFs on each | A scan |
| Q-03 | Does `GET /transfers/{ref}` name the account at an unconnected bank? | Tracing through gaps | One lookup in a run | A run |
| Q-04 | Which banks recognise `Idempotency-Key`? | How carefully to reconcile | Send harmless `LIST_REQUESTS` twice with one key, then watch freezes | A run |
| Q-05 | Does a new Test Runner container give a new key? | Run identity | Restart and register again | Dashboard |
| Q-06 | How long does a temporary freeze last at each bank? | When to confirm | Documents, then observe `FREEZE_LAPSED` | Q-01 |
| Q-07 | How often do `503` and `504` occur, and for how long? | Retry timing | Run logs | A run |
| Q-08 | Does Meta accept a PDF sent by the Go SDK? (JSON requests: yes, tested) | One client for both providers | One PDF | A scan |
| Q-09 | What does each model count as cached input? | Cost estimate | Send the same prompt twice; compare `usage` | Model keys |
| Q-10 | What does an always-on Render service cost now? | Hosting | Official pricing page | None |

## Answered

### R-01 What is the exact City API?
Answer: 19 operations, 10 event kinds and 8 actions, recorded in `CITY_API.md`.
Confidence: Verified that the spec says this. Behaviour during runs is not yet tested.
Source: the Test Runner's `/openapi.json`.
Effect: field names come only from this file.

### R-02 Can one Go SDK serve Meta and Claude?
Answer: Meta offers an Anthropic-compatible Messages API at `https://api.meta.ai` with bearer authentication. The Go SDK can set the base URL and token and ignore environment credentials.
Confidence: Likely. Both halves are documented, but no call has been made (Q-08).
Source: [Meta Messages API](https://dev.meta.ai/docs/protocols/messages); source code of `anthropic-sdk-go/v2`.
Effect: one LLM adapter with two configurations.

### R-03 Can Meta read PDFs?
Answer: yes. It uses text from the first 100 pages and images from the first 50. Inline files may be up to 50 MB.
Confidence: Verified in the documentation. Bangla scan quality is unknown (Q-02).
Source: [Meta file handling](https://dev.meta.ai/docs/file-handling).
Effect: no separate OCR.

### R-04 What are Meta's prices and limits?
Answer: per million tokens, Ember 1.1 costs $0.07 in and $0.35 out; Spark 1.3 costs $1.25 and $4.25. Each model allows 3,000 requests and 4 million tokens a minute per team. The maximum output is reserved when a request starts, and a sudden rise in traffic can also be refused.
Confidence: Verified in the documentation.
Source: [Meta pricing and rate limits](https://dev.meta.ai/docs/pricing-rate-limits).
Effect: Ember for messages, Spark for hard documents, sensible `max_tokens`, a gradual start.

### R-05 Does Render's free web service suit a live run?
Answer: no. It sleeps after 15 minutes without traffic, and waking takes about a minute. Free Postgres expires after 30 days, which is long enough.
Confidence: Likely. This came from a search summary of Render's own pages.
Source: [Render on sleeping apps](https://render.com/articles/do-render-apps-sleep-or-have-cold-starts).
Effect: a paid web service (Q-10).

### R-06 What can we learn from our earlier hackathon project?
Answer: ports and adapters, leased database jobs, a second model provider, append-only history and failure drills are good ideas. Two API copies and tracing are too much for one day.
Confidence: Likely. We read its documents and some of its code, and did not run it.
Source: the MU-CSE-Hackathon repository.
Effect: ideas only. No code is copied, because the event rules forbid earlier code.

### R-07 What did live runs teach us about the city?
Answer: each point was seen on the Test Runner on 1 Jan 2027.
- `GET /transfers/{ref}` names both accounts even at SKY, which is not connected, so money can be followed through it.
- Most freezes take 6 city minutes. SKY takes about 14.
- A temporary freeze at NEON ended 20 minutes after it was accepted, although the circular says 30.
- After a `504` the freeze can still have happened. `LIST_REQUESTS` shows it as `PENDING` first.
- A request that is on its way when its document is replaced is refused with `BASIS_INVALID`.
Confidence: Verified, a few times each.
Effect: decisions 7, 13 and 14.
