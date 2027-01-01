# Requirements

Source: the nine-page problem statement ("PS" plus section) and the City API spec. Test ids refer to `TEST_MATRIX.md`.

## The problem in short

Stolen money crosses banks in minutes. Each bank sees only its own part and has its own rules. Our service receives customers' messages, works out what happened, follows the money, gets the right bank to freeze it under that bank's own rule, and explains itself. No person helps during a run.

**What makes it hard**

1. **Two kinds of harm.** Freezing nothing loses the victim's money. Freezing wrongly locks an innocent person's. Neither extreme is safe.
2. **The clock.** One city minute is 9 real seconds. A freeze takes about 6 city minutes, and money keeps moving.
3. **Untrusted input.** Callers lie, files mislead, and text may try to instruct the system.
4. **Rules vary and change.** Many documents, some old or irrelevant, in two languages, some scanned. One may be replaced mid-run.
5. **Incomplete sight.** Unconnected banks show little.
6. **Failures are planned.** Duplicates, outages, unknown outcomes and a restart during a run.

## Functional requirements

| Id | Requirement | PS | Tests |
|---|---|---|---|
| FR-01 | Accept events at one URL, check the bearer key, save, answer `200` within 5 s | 4, 11 | EV |
| FR-02 | Connect every bank that sends a token | 4 | EV-08 |
| FR-03 | Understand Bangla, Banglish, English and broken text; extract amounts, times, ids and intent | 2, 6 | LA |
| FR-04 | Read PDFs, including scans, and compare them with bank records | 6 | LA |
| FR-05 | Decide per message: reply, open a case, or join an existing case | 4, 8 | CA |
| FR-06 | Verify that the customer may ask about or act on an account before acting or telling them anything | 6 | CA-05, CA-06 |
| FR-07 | Trace stolen money across accounts and banks, and watch accounts that still hold it | 2, 4 | MO |
| FR-08 | Ask the caller only for missing facts that matter, using the nine fixed values | 6 | CA-07, CA-08 |
| FR-09 | Judge whether an account is involved, with a stated level of certainty | 7 | MO, CA |
| FR-10 | Find the document in force for that bank and action, and the evidence it asks for | 5 | PO |
| FR-11 | Request, confirm and release freezes; get approval for large ones | 4, 5 | PO |
| FR-12 | Refuse requests that should be refused, and answer ordinary questions | 2, 6 | CA |
| FR-13 | Close every case with an outcome, a message to the caller and a report to the bank | 4 | CA-12 |
| FR-14 | Apply a rule change to that run only, and re-confirm affected freezes | 5 | PO-04, PO-05 |
| FR-15 | Record steps with time and result, reasons with documents and evidence, doubts, and LLM cost per case | 9 | RE |
| FR-16 | Admin panel: sign in, approve and suspend banks, see status, activity, failures, LLM cost in total and per case | 10 | PT |
| FR-17 | Bank portal: sign up, wait for approval, sign in, see its cases and freezes, follow a case step by step, spot urgent or unsure ones | 10 | PT |
| FR-18 | Bank notices: add, replace, remove. The next answer uses the change without a deployment | 10 | PT-05 |
| FR-19 | Handle every case even if the bank has no portal account or is suspended | 10 | PT-03 |

**Optional, 2 marks each**

| Id | Task | How a judge checks it |
|---|---|---|
| OP-1 | Linked cases | Records connect victims whose money went to the same criminal account |
| OP-2 | Money map | The portal draws where stolen money went, bank by bank, and what was frozen |
| OP-3 | Officer corrections | An officer marks a decision wrong and says why; a later similar case uses and shows it |
| OP-4 | Private logs | A search of the logs finds no victim's phone number |

## Non-functional requirements

| Id | Requirement | Target | Tests |
|---|---|---|---|
| NFR-01 | Event answer time | p95 under 300 ms; never over 5 s | EV-09 |
| NFR-02 | First action after a theft message | Under 20 real seconds | SC |
| NFR-03 | Exactly one effect per intended action | No duplicate freeze after retry or restart | FA |
| NFR-04 | Restart during a run | Resumes from the database and inbox with nothing lost | FA-05 |
| NFR-05 | LLM outage | Cases continue on rules; no freeze on a guess | FA-04 |
| NFR-06 | City rate limit | Never more than 10 requests a second per run | FA-07 |
| NFR-07 | Tenant isolation | Enforced in server queries, not only on the page | PT-01, PT-02 |
| NFR-08 | Run isolation | No record, rule or trace crosses runs | EV-05, EV-06 |
| NFR-09 | Cost | Shown per case; LLM called only where language must be read or written | RE-03 |
| NFR-10 | Privacy | No secrets, codes or phone numbers in logs | RE-04 |
| NFR-11 | Records | Survive run end and restart | RE-02 |
| NFR-12 | Clean code | Small packages, clear names, both teammates can explain them | Review |
| NFR-13 | Availability | Online from submission through judging | Deploy checklist |

Targets for NFR-01 and NFR-02 are ours. The 5-second and rate limits are the city's.

## Scoring map

| Area | Marks | Mainly earned by |
|---|---|---|
| Fraud decisions and case handling | 30 (first tie-break) | FR-06 to FR-14 |
| Backend architecture and reliability | 20 | FR-01, NFR-01 to NFR-08 |
| Problem understanding and solution design | 15 | `DECISIONS.md`, `ARCHITECTURE.md` |
| Working product and user experience | 15 | FR-15 to FR-18 |
| Deployment and the live run | 10 | NFR-04, NFR-13 |
| LLM cost and clean code | 10 | NFR-09, NFR-12 |
| Optional tasks | up to 8 | OP-1 to OP-4 |

Top 10 teams then present (4 minutes plus 4 of questions): engineering decisions 30, live system 25, fault tolerance 20, answers 15, story 10. Final score is 60% first round plus 40% presentation.

## Out of scope

Customer login or app, payments, returning money to victims, checking whether a file is genuine, email or SMS verification, free-text questions to callers, human approval of freezes.
