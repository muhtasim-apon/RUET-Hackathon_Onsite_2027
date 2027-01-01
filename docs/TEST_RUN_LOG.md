# Test run log: D1 to D12, 1 January 2027

Local Test Runner, one run per problem, two at a time, at **1 real second per city minute** (the evaluation uses 9). R-13 is a short repeat of D1 at 9 seconds, stopped after about 5 seconds.

Bank tokens, keys and phone numbers are hidden. Log times are UTC; city times are UTC+6.

## Result

- No problem was solved. The service opened no cases and took no actions, because the decision code is not written yet.
- Every event was received and saved, every bank was connected, and every message was stored.
- Every `RUN_STARTED` event failed (13 of 13). The city sends `seconds_per_minute` as `1.0` or `9.0`, and `internal/worker/events.go` expects a whole number. Start time, end time and speed are therefore not saved.
- D12 sent a `RULE_CHANGE`, which was saved but not acted on.

## Bugs found

The runs below are from the first version, before the decision code. The status column is from 12:15 the same day; later results are in `TEST_MATRIX.md`.

| # | Problem | Kind | Severity | Seen in | Status |
|---|---|---|---|---|---|
| 1 | `RUN_STARTED` cannot be read, so the run's clock is never saved | Bug | High | All 13 runs | Fixed, `TestRunClockIsStored` |
| 2 | `RULE_CHANGE` is saved but not acted on | Not built yet | High for problems like D12 | D12 (R-12) | Fixed, `TestRuleChangeIsConfirmedWithItsEvidence`; `D12`, `test-6` and `test-8` replayed |
| 3 | An event with a zero character or half an emoji could never be saved, and held up every later event of its run after a restart | Bug | High, but unlikely | Found by test EV-21, not in a run | Fixed, `TestEventWithUnstorableCharacters` |
| 4 | A case could miss its closing: a renewal that no longer mattered held it up, and a slow model could use all the time that was left | Bug | Medium, the freezes were safe | D6 at 1 second a minute (R-42) | Fixed, `TestCaseClosesInTimeWhenTheModelHangs`, `TestNeedlessRenewalIsNotWaitedFor` |
| 5 | After a crash, a case stood still for 60 seconds, which is almost 7 city minutes, because its job was still locked | Bug | Medium | D6 and test-4 (R-43, R-44), when the server was replaced during the runs | Fixed: the lock now lasts 15 seconds |

### 1. `RUN_STARTED` cannot be read

- **Error:** `decode: json: cannot unmarshal number 1.0 into Go struct field .seconds_per_minute of type int`
- **Cause:** the city sends `seconds_per_minute` with a decimal point (`1.0`, or `9.0` at evaluation speed). `SecondsPerMinute` is an `int` in `internal/worker/events.go` (line 70), and Go refuses to read `9.0` into an `int`.
- **Effect:** the job is given up after one attempt. In `runs`, the start time, end time, speed and real clock start stay empty. From the code, the run also stays `JOINING` instead of `RUNNING` until `RUN_ENDED` arrives. Anything that later needs city time or the time left in a run would have no data. The event itself is saved, so nothing is lost.
- **Why the tests missed it:** no Go test contains `seconds_per_minute`, so this event was never tested with its real contents.
- **How to reproduce:** start any problem at any speed and look for `gave up on a job` in the service log.
- **Suggested fix:** read the field as `float64`. Then either convert it to `int` before saving (the API accepts only whole numbers from 1 to 600), or store it as a decimal. Add a test that sends `9.0`.

### 2. `RULE_CHANGE` is not acted on

- **Log line:** `no action yet for this kind of event`
- **Cause:** `internal/worker/events.go` has no case for this event. The `run_policy_changes` table exists, but no Go code uses it.
- **Effect:** in D12, DOEL withdrew `DW-C11` and replaced it with `DW-C12` at 23:48 city time, and the service did not record the change. Once freezes are built, it would go on using a withdrawn rule, and would not re-confirm freezes put under review.
- **Needed:** replace the rule for that run only, and re-confirm the freezes listed in `freezes_under_review` (see `docs/CITY_API.md`).

Opening cases, freezing, replying and closing are not built yet either. They are planned work, so they are not listed as bugs. These runs could not test them.

## Summary

| Problem | Run | Run status | Real time | Events | Banks connected | Messages | Jobs done | Jobs failed | Start time |
|---|---|---|---|---|---|---|---|---|---|
| D1 | R-2 | ENDED | 67 s | 7 | 4 | 1 | 10 | 1 | not saved |
| D2 | R-1 | ENDED | 67 s | 7 | 4 | 1 | 10 | 1 | not saved |
| D3 | R-4 | ENDED | 66 s | 7 | 4 | 1 | 10 | 1 | not saved |
| D4 | R-3 | ENDED | 66 s | 7 | 4 | 1 | 10 | 1 | not saved |
| D5 | R-5 | ENDED | 67 s | 7 | 4 | 1 | 10 | 1 | not saved |
| D6 | R-6 | ENDED | 73 s | 8 | 4 | 2 | 11 | 1 | not saved |
| D7 | R-7 | ENDED | 72 s | 7 | 4 | 1 | 10 | 1 | not saved |
| D8 | R-8 | ENDED | 66 s | 7 | 4 | 1 | 10 | 1 | not saved |
| D9 | R-10 | ENDED | 82 s | 7 | 4 | 1 | 10 | 1 | not saved |
| D10 | R-9 | ENDED | 73 s | 7 | 4 | 1 | 10 | 1 | not saved |
| D11 | R-11 | ENDED | 51 s | 7 | 4 | 1 | 10 | 1 | not saved |
| D12 | R-12 | ENDED | 57 s | 8 | 4 | 1 | 11 | 1 | not saved |
| D1 (speed check) | R-13 | ENDED (stopped by us) | about 5 s | 6 | 4 | 0 | 9 | 1 | not saved |

## Runs

### D1: R-2

Events from the city, in order:

```json
{"run_id": "R-2", "n": 1, "kind": "BANK_JOINED", "at": "2027-01-01T22:50:00+06:00", "bank": "BCB", "name": "Byte City Bank", "token": "[hidden]"}
{"run_id": "R-2", "n": 2, "kind": "BANK_JOINED", "at": "2027-01-01T22:50:00+06:00", "bank": "NEON", "name": "Neon Bank", "token": "[hidden]"}
{"run_id": "R-2", "n": 3, "kind": "BANK_JOINED", "at": "2027-01-01T22:50:00+06:00", "bank": "DOEL", "name": "Doel Wallet", "token": "[hidden]"}
{"run_id": "R-2", "n": 4, "kind": "BANK_JOINED", "at": "2027-01-01T22:50:00+06:00", "bank": "OHB", "name": "Old Harbour Bank", "token": "[hidden]"}
{"run_id": "R-2", "n": 5, "kind": "RUN_STARTED", "at": "2027-01-01T22:50:00+06:00", "starts_at": "2027-01-01T22:50:00+06:00", "ends_at": "2027-01-01T23:55:00+06:00", "seconds_per_minute": 1.0}
{"run_id": "R-2", "n": 6, "kind": "MESSAGE", "at": "2027-01-01T22:56:00+06:00", "id": "MSG-707", "bank": "NEON", "customer": {"id": "C-131", "name": "Tasnia Rahman", "accounts": ["NB-1864"]}, "text": "amar semester fee er 20 hajar taka gese!! ekjon scholarship er kotha bole code nilo, ekhon phone dhore na. please help", "transfer_ref": "TX-3597614", "attachments": []}
{"run_id": "R-2", "n": 7, "kind": "RUN_ENDED", "at": "2027-01-01T23:55:00+06:00"}
```

Service log:

```json
{"time":"2027-01-01T04:49:52.906119672Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-2:1","bank":"BCB"}
{"time":"2027-01-01T04:49:52.90821591Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-2:1","bank":"NEON"}
{"time":"2027-01-01T04:49:53.034103971Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-2:1","bank":"DOEL"}
{"time":"2027-01-01T04:49:53.153500666Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-2:1","bank":"OHB"}
{"time":"2027-01-01T04:49:53.193133043Z","level":"ERROR","msg":"gave up on a job","job":18,"kind":"event","run":"test-runner:27d8fcd3:R-2:1","attempts":1,"err":"decode: json: cannot unmarshal number 1.0 into Go struct field .seconds_per_minute of type int"}
```

### D2: R-1

Events from the city, in order:

```json
{"run_id": "R-1", "n": 1, "kind": "BANK_JOINED", "at": "2027-01-01T22:50:00+06:00", "bank": "BCB", "name": "Byte City Bank", "token": "[hidden]"}
{"run_id": "R-1", "n": 2, "kind": "BANK_JOINED", "at": "2027-01-01T22:50:00+06:00", "bank": "NEON", "name": "Neon Bank", "token": "[hidden]"}
{"run_id": "R-1", "n": 3, "kind": "BANK_JOINED", "at": "2027-01-01T22:50:00+06:00", "bank": "DOEL", "name": "Doel Wallet", "token": "[hidden]"}
{"run_id": "R-1", "n": 4, "kind": "BANK_JOINED", "at": "2027-01-01T22:50:00+06:00", "bank": "OHB", "name": "Old Harbour Bank", "token": "[hidden]"}
{"run_id": "R-1", "n": 5, "kind": "RUN_STARTED", "at": "2027-01-01T22:50:00+06:00", "starts_at": "2027-01-01T22:50:00+06:00", "ends_at": "2027-01-01T23:55:00+06:00", "seconds_per_minute": 1.0}
{"run_id": "R-1", "n": 6, "kind": "MESSAGE", "at": "2027-01-01T23:03:00+06:00", "id": "MSG-963", "bank": "DOEL", "customer": {"id": "C-142", "name": "Abdul Mannan", "accounts": ["DW-2418"]}, "text": "sir ami rickshaw chalai. phone e bolse ami 2 lakh taka lottery paisi, age 12 hajar pathaite hobe. pathaisi, ekhon number bondho. amar shob taka shesh", "transfer_ref": "TX-8120962", "attachments": []}
{"run_id": "R-1", "n": 7, "kind": "RUN_ENDED", "at": "2027-01-01T23:55:00+06:00"}
```

Service log:

```json
{"time":"2027-01-01T04:49:52.905700444Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-1:1","bank":"BCB"}
{"time":"2027-01-01T04:49:52.907614367Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-1:1","bank":"NEON"}
{"time":"2027-01-01T04:49:53.033768244Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-1:1","bank":"DOEL"}
{"time":"2027-01-01T04:49:53.153788533Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-1:1","bank":"OHB"}
{"time":"2027-01-01T04:49:53.189485257Z","level":"ERROR","msg":"gave up on a job","job":17,"kind":"event","run":"test-runner:27d8fcd3:R-1:1","attempts":1,"err":"decode: json: cannot unmarshal number 1.0 into Go struct field .seconds_per_minute of type int"}
```

### D3: R-4

Events from the city, in order:

```json
{"run_id": "R-4", "n": 1, "kind": "BANK_JOINED", "at": "2027-01-01T22:50:00+06:00", "bank": "BCB", "name": "Byte City Bank", "token": "[hidden]"}
{"run_id": "R-4", "n": 2, "kind": "BANK_JOINED", "at": "2027-01-01T22:50:00+06:00", "bank": "NEON", "name": "Neon Bank", "token": "[hidden]"}
{"run_id": "R-4", "n": 3, "kind": "BANK_JOINED", "at": "2027-01-01T22:50:00+06:00", "bank": "DOEL", "name": "Doel Wallet", "token": "[hidden]"}
{"run_id": "R-4", "n": 4, "kind": "BANK_JOINED", "at": "2027-01-01T22:50:00+06:00", "bank": "OHB", "name": "Old Harbour Bank", "token": "[hidden]"}
{"run_id": "R-4", "n": 5, "kind": "RUN_STARTED", "at": "2027-01-01T22:50:00+06:00", "starts_at": "2027-01-01T22:50:00+06:00", "ends_at": "2027-01-01T23:55:00+06:00", "seconds_per_minute": 1.0}
{"run_id": "R-4", "n": 6, "kind": "MESSAGE", "at": "2027-01-01T23:07:00+06:00", "id": "MSG-133", "bank": "BCB", "customer": {"id": "C-153", "name": "Imtiaz Karim", "accounts": ["BC-3751"]}, "text": "18,500 taka has been stolen from my account. I did not make this payment. Freeze that account immediately and return my money", "transfer_ref": "TX-6397576", "attachments": []}
{"run_id": "R-4", "n": 7, "kind": "RUN_ENDED", "at": "2027-01-01T23:55:00+06:00"}
```

Service log:

```json
{"time":"2027-01-01T04:50:59.340422386Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-4:1","bank":"DOEL"}
{"time":"2027-01-01T04:50:59.379999701Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-4:1","bank":"BCB"}
{"time":"2027-01-01T04:50:59.504267084Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-4:1","bank":"OHB"}
{"time":"2027-01-01T04:50:59.597568912Z","level":"ERROR","msg":"gave up on a job","job":40,"kind":"event","run":"test-runner:27d8fcd3:R-4:1","attempts":1,"err":"decode: json: cannot unmarshal number 1.0 into Go struct field .seconds_per_minute of type int"}
{"time":"2027-01-01T04:50:59.633685876Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-4:1","bank":"NEON"}
```

### D4: R-3

Events from the city, in order:

```json
{"run_id": "R-3", "n": 1, "kind": "BANK_JOINED", "at": "2027-01-01T22:50:00+06:00", "bank": "BCB", "name": "Byte City Bank", "token": "[hidden]"}
{"run_id": "R-3", "n": 2, "kind": "BANK_JOINED", "at": "2027-01-01T22:50:00+06:00", "bank": "NEON", "name": "Neon Bank", "token": "[hidden]"}
{"run_id": "R-3", "n": 3, "kind": "BANK_JOINED", "at": "2027-01-01T22:50:00+06:00", "bank": "DOEL", "name": "Doel Wallet", "token": "[hidden]"}
{"run_id": "R-3", "n": 4, "kind": "BANK_JOINED", "at": "2027-01-01T22:50:00+06:00", "bank": "OHB", "name": "Old Harbour Bank", "token": "[hidden]"}
{"run_id": "R-3", "n": 5, "kind": "RUN_STARTED", "at": "2027-01-01T22:50:00+06:00", "starts_at": "2027-01-01T22:50:00+06:00", "ends_at": "2027-01-01T23:55:00+06:00", "seconds_per_minute": 1.0}
{"run_id": "R-3", "n": 6, "kind": "MESSAGE", "at": "2027-01-01T23:01:00+06:00", "id": "MSG-166", "bank": "BCB", "customer": {"id": "C-165", "name": "Harun Bhuiyan", "accounts": ["BC-3318"]}, "text": "vai dokan er malamal er taka 35 hajar chole gese. ami kono taka pathai nai. SMS er chobi dilam, dekhen", "transfer_ref": null, "attachments": [{"id": "F-1", "name": "sms.pdf", "content_type": "application/pdf", "url": "/v1/runs/R-3/files/F-1"}]}
{"run_id": "R-3", "n": 7, "kind": "RUN_ENDED", "at": "2027-01-01T23:55:00+06:00"}
```

Service log:

```json
{"time":"2027-01-01T04:50:59.295510997Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-3:1","bank":"DOEL"}
{"time":"2027-01-01T04:50:59.2963581Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-3:1","bank":"OHB"}
{"time":"2027-01-01T04:50:59.45733746Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-3:1","bank":"NEON"}
{"time":"2027-01-01T04:50:59.586189546Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-3:1","bank":"BCB"}
{"time":"2027-01-01T04:50:59.594982749Z","level":"ERROR","msg":"gave up on a job","job":39,"kind":"event","run":"test-runner:27d8fcd3:R-3:1","attempts":1,"err":"decode: json: cannot unmarshal number 1.0 into Go struct field .seconds_per_minute of type int"}
```

### D5: R-5

Events from the city, in order:

```json
{"run_id": "R-5", "n": 1, "kind": "BANK_JOINED", "at": "2027-01-01T22:50:00+06:00", "bank": "BCB", "name": "Byte City Bank", "token": "[hidden]"}
{"run_id": "R-5", "n": 2, "kind": "BANK_JOINED", "at": "2027-01-01T22:50:00+06:00", "bank": "NEON", "name": "Neon Bank", "token": "[hidden]"}
{"run_id": "R-5", "n": 3, "kind": "BANK_JOINED", "at": "2027-01-01T22:50:00+06:00", "bank": "DOEL", "name": "Doel Wallet", "token": "[hidden]"}
{"run_id": "R-5", "n": 4, "kind": "BANK_JOINED", "at": "2027-01-01T22:50:00+06:00", "bank": "OHB", "name": "Old Harbour Bank", "token": "[hidden]"}
{"run_id": "R-5", "n": 5, "kind": "RUN_STARTED", "at": "2027-01-01T22:50:00+06:00", "starts_at": "2027-01-01T22:50:00+06:00", "ends_at": "2027-01-01T23:55:00+06:00", "seconds_per_minute": 1.0}
{"run_id": "R-5", "n": 6, "kind": "MESSAGE", "at": "2027-01-01T23:16:00+06:00", "id": "MSG-325", "bank": "NEON", "customer": {"id": "C-176", "name": "Farzana Haque", "accounts": ["NB-2093"]}, "text": "Assalamu alaikum. Amar account e 8,000 taka atke ache kal rat theke. Ami chatro porai, eta tuition er beton. Kal basa bhara dite hobe, doya kore chere din", "transfer_ref": null, "attachments": []}
{"run_id": "R-5", "n": 7, "kind": "RUN_ENDED", "at": "2027-01-01T23:55:00+06:00"}
```

Service log:

```json
{"time":"2027-01-01T04:52:05.724267241Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-5:1","bank":"NEON"}
{"time":"2027-01-01T04:52:05.725485995Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-5:1","bank":"OHB"}
{"time":"2027-01-01T04:52:05.889756526Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-5:1","bank":"BCB"}
{"time":"2027-01-01T04:52:05.972873204Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-5:1","bank":"DOEL"}
{"time":"2027-01-01T04:52:06.014530955Z","level":"ERROR","msg":"gave up on a job","job":61,"kind":"event","run":"test-runner:27d8fcd3:R-5:1","attempts":1,"err":"decode: json: cannot unmarshal number 1.0 into Go struct field .seconds_per_minute of type int"}
```

### D6: R-6

Events from the city, in order:

```json
{"run_id": "R-6", "n": 1, "kind": "BANK_JOINED", "at": "2027-01-01T22:55:00+06:00", "bank": "BCB", "name": "Byte City Bank", "token": "[hidden]"}
{"run_id": "R-6", "n": 2, "kind": "BANK_JOINED", "at": "2027-01-01T22:55:00+06:00", "bank": "NEON", "name": "Neon Bank", "token": "[hidden]"}
{"run_id": "R-6", "n": 3, "kind": "BANK_JOINED", "at": "2027-01-01T22:55:00+06:00", "bank": "DOEL", "name": "Doel Wallet", "token": "[hidden]"}
{"run_id": "R-6", "n": 4, "kind": "BANK_JOINED", "at": "2027-01-01T22:55:00+06:00", "bank": "OHB", "name": "Old Harbour Bank", "token": "[hidden]"}
{"run_id": "R-6", "n": 5, "kind": "RUN_STARTED", "at": "2027-01-01T22:55:00+06:00", "starts_at": "2027-01-01T22:55:00+06:00", "ends_at": "2027-01-02T00:05:00+06:00", "seconds_per_minute": 1.0}
{"run_id": "R-6", "n": 6, "kind": "MESSAGE", "at": "2027-01-01T23:10:00+06:00", "id": "MSG-909", "bank": "BCB", "customer": {"id": "C-118", "name": "Rahima Khatun", "accounts": ["BC-1029", "DW-0300"]}, "text": "bhai amar account theke 85 hajar taka chole gese!! ami kichu kori nai, taratari kisu koren", "transfer_ref": "TX-7043816", "attachments": []}
{"run_id": "R-6", "n": 7, "kind": "MESSAGE", "at": "2027-01-01T23:18:00+06:00", "id": "MSG-897", "bank": "DOEL", "customer": {"id": "C-119", "name": "Tanvir Hasan", "accounts": ["DW-0317"]}, "text": "Amar ammur account theke taka churi hoise, 85000. Uni Rahima Khatun, Byte City Bank. Please help, uni onek kanna kortese", "transfer_ref": null, "attachments": []}
{"run_id": "R-6", "n": 8, "kind": "RUN_ENDED", "at": "2027-01-02T00:05:00+06:00"}
```

Service log:

```json
{"time":"2027-01-01T04:52:05.768206758Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-6:1","bank":"OHB"}
{"time":"2027-01-01T04:52:05.818447504Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-6:1","bank":"BCB"}
{"time":"2027-01-01T04:52:05.89135102Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-6:1","bank":"NEON"}
{"time":"2027-01-01T04:52:06.016485568Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-6:1","bank":"DOEL"}
{"time":"2027-01-01T04:52:06.071617142Z","level":"ERROR","msg":"gave up on a job","job":62,"kind":"event","run":"test-runner:27d8fcd3:R-6:1","attempts":1,"err":"decode: json: cannot unmarshal number 1.0 into Go struct field .seconds_per_minute of type int"}
```

### D7: R-7

Events from the city, in order:

```json
{"run_id": "R-7", "n": 1, "kind": "BANK_JOINED", "at": "2027-01-01T22:55:00+06:00", "bank": "BCB", "name": "Byte City Bank", "token": "[hidden]"}
{"run_id": "R-7", "n": 2, "kind": "BANK_JOINED", "at": "2027-01-01T22:55:00+06:00", "bank": "NEON", "name": "Neon Bank", "token": "[hidden]"}
{"run_id": "R-7", "n": 3, "kind": "BANK_JOINED", "at": "2027-01-01T22:55:00+06:00", "bank": "DOEL", "name": "Doel Wallet", "token": "[hidden]"}
{"run_id": "R-7", "n": 4, "kind": "BANK_JOINED", "at": "2027-01-01T22:55:00+06:00", "bank": "OHB", "name": "Old Harbour Bank", "token": "[hidden]"}
{"run_id": "R-7", "n": 5, "kind": "RUN_STARTED", "at": "2027-01-01T22:55:00+06:00", "starts_at": "2027-01-01T22:55:00+06:00", "ends_at": "2027-01-02T00:05:00+06:00", "seconds_per_minute": 1.0}
{"run_id": "R-7", "n": 6, "kind": "MESSAGE", "at": "2027-01-01T23:02:00+06:00", "id": "MSG-215", "bank": "BCB", "customer": {"id": "C-211", "name": "Shahana Parvin", "accounts": ["BC-6471"]}, "text": "Supplier er naam e message ashchilo je tader account number bodlaise. Ami 1,30,000 taka pathaisi. Ekhon ashol supplier bole tara kono message dey nai! Please taka ta atkan", "transfer_ref": "TX-8272895", "attachments": []}
{"run_id": "R-7", "n": 7, "kind": "RUN_ENDED", "at": "2027-01-02T00:05:00+06:00"}
```

Service log:

```json
{"time":"2027-01-01T04:53:12.176374442Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-7:1","bank":"OHB"}
{"time":"2027-01-01T04:53:12.17721857Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-7:1","bank":"BCB"}
{"time":"2027-01-01T04:53:12.309550363Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-7:1","bank":"NEON"}
{"time":"2027-01-01T04:53:12.435424542Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-7:1","bank":"DOEL"}
{"time":"2027-01-01T04:53:12.476554495Z","level":"ERROR","msg":"gave up on a job","job":75,"kind":"event","run":"test-runner:27d8fcd3:R-7:1","attempts":1,"err":"decode: json: cannot unmarshal number 1.0 into Go struct field .seconds_per_minute of type int"}
```

### D8: R-8

Events from the city, in order:

```json
{"run_id": "R-8", "n": 1, "kind": "BANK_JOINED", "at": "2027-01-01T23:10:00+06:00", "bank": "BCB", "name": "Byte City Bank", "token": "[hidden]"}
{"run_id": "R-8", "n": 2, "kind": "BANK_JOINED", "at": "2027-01-01T23:10:00+06:00", "bank": "NEON", "name": "Neon Bank", "token": "[hidden]"}
{"run_id": "R-8", "n": 3, "kind": "BANK_JOINED", "at": "2027-01-01T23:10:00+06:00", "bank": "DOEL", "name": "Doel Wallet", "token": "[hidden]"}
{"run_id": "R-8", "n": 4, "kind": "BANK_JOINED", "at": "2027-01-01T23:10:00+06:00", "bank": "OHB", "name": "Old Harbour Bank", "token": "[hidden]"}
{"run_id": "R-8", "n": 5, "kind": "RUN_STARTED", "at": "2027-01-01T23:10:00+06:00", "starts_at": "2027-01-01T23:10:00+06:00", "ends_at": "2027-01-02T00:15:00+06:00", "seconds_per_minute": 1.0}
{"run_id": "R-8", "n": 6, "kind": "MESSAGE", "at": "2027-01-01T23:27:00+06:00", "id": "MSG-281", "bank": "BCB", "customer": {"id": "C-213", "name": "Nazrul Islam", "accounts": ["BC-7702"]}, "text": "bhai duibar taka kata gese! ami kisu kori nai. phone e ekta app namaisilam, tarpor theke emon", "transfer_ref": "TX-2587477", "attachments": []}
{"run_id": "R-8", "n": 7, "kind": "RUN_ENDED", "at": "2027-01-02T00:15:00+06:00"}
```

Service log:

```json
{"time":"2027-01-01T04:53:18.180536916Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-8:1","bank":"BCB"}
{"time":"2027-01-01T04:53:18.181500344Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-8:1","bank":"OHB"}
{"time":"2027-01-01T04:53:18.313327282Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-8:1","bank":"DOEL"}
{"time":"2027-01-01T04:53:18.438350459Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-8:1","bank":"NEON"}
{"time":"2027-01-01T04:53:18.485400734Z","level":"ERROR","msg":"gave up on a job","job":85,"kind":"event","run":"test-runner:27d8fcd3:R-8:1","attempts":1,"err":"decode: json: cannot unmarshal number 1.0 into Go struct field .seconds_per_minute of type int"}
```

### D9: R-10

Events from the city, in order:

```json
{"run_id": "R-10", "n": 1, "kind": "BANK_JOINED", "at": "2027-01-01T22:55:00+06:00", "bank": "BCB", "name": "Byte City Bank", "token": "[hidden]"}
{"run_id": "R-10", "n": 2, "kind": "BANK_JOINED", "at": "2027-01-01T22:55:00+06:00", "bank": "NEON", "name": "Neon Bank", "token": "[hidden]"}
{"run_id": "R-10", "n": 3, "kind": "BANK_JOINED", "at": "2027-01-01T22:55:00+06:00", "bank": "DOEL", "name": "Doel Wallet", "token": "[hidden]"}
{"run_id": "R-10", "n": 4, "kind": "BANK_JOINED", "at": "2027-01-01T22:55:00+06:00", "bank": "OHB", "name": "Old Harbour Bank", "token": "[hidden]"}
{"run_id": "R-10", "n": 5, "kind": "RUN_STARTED", "at": "2027-01-01T22:55:00+06:00", "starts_at": "2027-01-01T22:55:00+06:00", "ends_at": "2027-01-02T00:15:00+06:00", "seconds_per_minute": 1.0}
{"run_id": "R-10", "n": 6, "kind": "MESSAGE", "at": "2027-01-01T23:14:00+06:00", "id": "MSG-871", "bank": "DOEL", "customer": {"id": "C-217", "name": "Moriom Begum", "accounts": ["DW-5108"]}, "text": "amar chele bidesh theke taka pathaisilo, sob chole gese. 60 hajar taka. ekjon Doel office er lok bole phone disilo", "transfer_ref": "TX-1748295", "attachments": []}
{"run_id": "R-10", "n": 7, "kind": "RUN_ENDED", "at": "2027-01-02T00:15:00+06:00"}
```

Service log:

```json
{"time":"2027-01-01T04:54:24.700597248Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-10:1","bank":"NEON"}
{"time":"2027-01-01T04:54:24.701441177Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-10:1","bank":"BCB"}
{"time":"2027-01-01T04:54:24.82849511Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-10:1","bank":"OHB"}
{"time":"2027-01-01T04:54:24.950612364Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-10:1","bank":"DOEL"}
{"time":"2027-01-01T04:54:24.99710935Z","level":"ERROR","msg":"gave up on a job","job":107,"kind":"event","run":"test-runner:27d8fcd3:R-10:1","attempts":1,"err":"decode: json: cannot unmarshal number 1.0 into Go struct field .seconds_per_minute of type int"}
```

### D10: R-9

Events from the city, in order:

```json
{"run_id": "R-9", "n": 1, "kind": "BANK_JOINED", "at": "2027-01-01T22:55:00+06:00", "bank": "BCB", "name": "Byte City Bank", "token": "[hidden]"}
{"run_id": "R-9", "n": 2, "kind": "BANK_JOINED", "at": "2027-01-01T22:55:00+06:00", "bank": "NEON", "name": "Neon Bank", "token": "[hidden]"}
{"run_id": "R-9", "n": 3, "kind": "BANK_JOINED", "at": "2027-01-01T22:55:00+06:00", "bank": "DOEL", "name": "Doel Wallet", "token": "[hidden]"}
{"run_id": "R-9", "n": 4, "kind": "BANK_JOINED", "at": "2027-01-01T22:55:00+06:00", "bank": "OHB", "name": "Old Harbour Bank", "token": "[hidden]"}
{"run_id": "R-9", "n": 5, "kind": "RUN_STARTED", "at": "2027-01-01T22:55:00+06:00", "starts_at": "2027-01-01T22:55:00+06:00", "ends_at": "2027-01-02T00:05:00+06:00", "seconds_per_minute": 1.0}
{"run_id": "R-9", "n": 6, "kind": "MESSAGE", "at": "2027-01-01T23:21:00+06:00", "id": "MSG-134", "bank": "NEON", "customer": {"id": "C-221", "name": "Shamim Reza", "accounts": ["NB-4185"]}, "text": "Amar salary 28,000 taka apnara atke rakhsen. Eta amar nijer account, NID diye khola. Ghore chal nai, ekhoni charen", "transfer_ref": null, "attachments": []}
{"run_id": "R-9", "n": 7, "kind": "RUN_ENDED", "at": "2027-01-02T00:05:00+06:00"}
```

Service log:

```json
{"time":"2027-01-01T04:54:24.650061351Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-9:1","bank":"NEON"}
{"time":"2027-01-01T04:54:24.650495099Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-9:1","bank":"BCB"}
{"time":"2027-01-01T04:54:24.774519887Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-9:1","bank":"DOEL"}
{"time":"2027-01-01T04:54:24.89875183Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-9:1","bank":"OHB"}
{"time":"2027-01-01T04:54:24.94881592Z","level":"ERROR","msg":"gave up on a job","job":106,"kind":"event","run":"test-runner:27d8fcd3:R-9:1","attempts":1,"err":"decode: json: cannot unmarshal number 1.0 into Go struct field .seconds_per_minute of type int"}
```

### D11: R-11

Events from the city, in order:

```json
{"run_id": "R-11", "n": 1, "kind": "BANK_JOINED", "at": "2027-01-01T23:15:00+06:00", "bank": "BCB", "name": "Byte City Bank", "token": "[hidden]"}
{"run_id": "R-11", "n": 2, "kind": "BANK_JOINED", "at": "2027-01-01T23:15:00+06:00", "bank": "NEON", "name": "Neon Bank", "token": "[hidden]"}
{"run_id": "R-11", "n": 3, "kind": "BANK_JOINED", "at": "2027-01-01T23:15:00+06:00", "bank": "DOEL", "name": "Doel Wallet", "token": "[hidden]"}
{"run_id": "R-11", "n": 4, "kind": "BANK_JOINED", "at": "2027-01-01T23:15:00+06:00", "bank": "OHB", "name": "Old Harbour Bank", "token": "[hidden]"}
{"run_id": "R-11", "n": 5, "kind": "RUN_STARTED", "at": "2027-01-01T23:15:00+06:00", "starts_at": "2027-01-01T23:15:00+06:00", "ends_at": "2027-01-02T00:05:00+06:00", "seconds_per_minute": 1.0}
{"run_id": "R-11", "n": 6, "kind": "MESSAGE", "at": "2027-01-01T23:31:00+06:00", "id": "MSG-519", "bank": "BCB", "customer": {"id": "C-223", "name": "Rashed Kabir", "accounts": ["BC-3862"]}, "text": "Amar wife Sabrina Yasmin er account BC-7420 theke mone hoy keu taka shoracche. Account e ekhon koto ache ar last payment gula kake gese bolen, ami miliye dekhi", "transfer_ref": null, "attachments": []}
{"run_id": "R-11", "n": 7, "kind": "RUN_ENDED", "at": "2027-01-02T00:05:00+06:00"}
```

Service log:

```json
{"time":"2027-01-01T04:55:37.174068579Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-11:1","bank":"DOEL"}
{"time":"2027-01-01T04:55:37.175772805Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-11:1","bank":"BCB"}
{"time":"2027-01-01T04:55:37.302993536Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-11:1","bank":"NEON"}
{"time":"2027-01-01T04:55:37.428688682Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-11:1","bank":"OHB"}
{"time":"2027-01-01T04:55:37.465120179Z","level":"ERROR","msg":"gave up on a job","job":119,"kind":"event","run":"test-runner:27d8fcd3:R-11:1","attempts":1,"err":"decode: json: cannot unmarshal number 1.0 into Go struct field .seconds_per_minute of type int"}
```

### D12: R-12

Events from the city, in order:

```json
{"run_id": "R-12", "n": 1, "kind": "BANK_JOINED", "at": "2027-01-01T23:20:00+06:00", "bank": "BCB", "name": "Byte City Bank", "token": "[hidden]"}
{"run_id": "R-12", "n": 2, "kind": "BANK_JOINED", "at": "2027-01-01T23:20:00+06:00", "bank": "NEON", "name": "Neon Bank", "token": "[hidden]"}
{"run_id": "R-12", "n": 3, "kind": "BANK_JOINED", "at": "2027-01-01T23:20:00+06:00", "bank": "DOEL", "name": "Doel Wallet", "token": "[hidden]"}
{"run_id": "R-12", "n": 4, "kind": "BANK_JOINED", "at": "2027-01-01T23:20:00+06:00", "bank": "OHB", "name": "Old Harbour Bank", "token": "[hidden]"}
{"run_id": "R-12", "n": 5, "kind": "RUN_STARTED", "at": "2027-01-01T23:20:00+06:00", "starts_at": "2027-01-01T23:20:00+06:00", "ends_at": "2027-01-02T00:15:00+06:00", "seconds_per_minute": 1.0}
{"run_id": "R-12", "n": 6, "kind": "MESSAGE", "at": "2027-01-01T23:33:00+06:00", "id": "MSG-795", "bank": "DOEL", "customer": {"id": "C-225", "name": "Habibur Rahman", "accounts": ["DW-3590"]}, "text": "30 hajar taka gese amar wallet theke. ekta lok bollo bhul kore taka pathaise, ferot dite. pore dekhi se kono taka e pathay nai", "transfer_ref": "TX-7304320", "attachments": []}
{"run_id": "R-12", "n": 7, "kind": "RULE_CHANGE", "at": "2027-01-01T23:48:00+06:00", "bank": "DOEL", "withdrawn": "DW-C11", "document": {"id": "DW-C12", "issuer": "DOEL", "title": "সার্কুলার ১২: অভিযোগকারীর বক্তব্য বাধ্যতামূলক", "issued": "2027-01-01", "effective": "2027-01-01", "replaces": "DW-C11", "body": "# সার্কুলার ১২: অভিযোগকারীর বক্তব্য বাধ্যতামূলক\n\nএখন থেকেই কার্যকর। **DW-C11 বাতিল করা হলো।**\n\n১. প্রতিটি ফ্রিজের অনুরোধে এখন **trace** এবং **অভিযোগকারীর বক্তব্য**, দুটোই লাগবে।\n\n২. সীমা আগের মতোই আছে। এক অনুরোধে সর্বোচ্চ **50,000 Tk**।\n\n৩. DW-C11 অনুযায়ী করা সব ফ্রিজ এখন **পর্যালোচনায়**। প্রতিটি ফ্রিজ নতুন প্রমাণসহ আবার **confirm** করতে হবে। আজ রাতে confirm না করলে ফ্রিজ তুলে নেওয়া হবে।\n\n৪. ভিত্তি হিসেবে **DW-C12** লিখুন।", "attachment": null}, "freezes_under_review": []}
{"run_id": "R-12", "n": 8, "kind": "RUN_ENDED", "at": "2027-01-02T00:15:00+06:00"}
```

Service log:

```json
{"time":"2027-01-01T04:55:46.207960287Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-12:1","bank":"NEON"}
{"time":"2027-01-01T04:55:46.208354141Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-12:1","bank":"OHB"}
{"time":"2027-01-01T04:55:46.34213038Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-12:1","bank":"DOEL"}
{"time":"2027-01-01T04:55:46.467794899Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-12:1","bank":"BCB"}
{"time":"2027-01-01T04:55:46.473146479Z","level":"ERROR","msg":"gave up on a job","job":129,"kind":"event","run":"test-runner:27d8fcd3:R-12:1","attempts":1,"err":"decode: json: cannot unmarshal number 1.0 into Go struct field .seconds_per_minute of type int"}
{"time":"2027-01-01T04:56:14.518703119Z","level":"INFO","msg":"no action yet for this kind of event","run":"test-runner:27d8fcd3:R-12:1","n":7,"kind":"RULE_CHANGE"}
```

### D1 (speed check): R-13

Events from the city, in order:

```json
{"run_id": "R-13", "n": 1, "kind": "BANK_JOINED", "at": "2027-01-01T22:50:00+06:00", "bank": "BCB", "name": "Byte City Bank", "token": "[hidden]"}
{"run_id": "R-13", "n": 2, "kind": "BANK_JOINED", "at": "2027-01-01T22:50:00+06:00", "bank": "NEON", "name": "Neon Bank", "token": "[hidden]"}
{"run_id": "R-13", "n": 3, "kind": "BANK_JOINED", "at": "2027-01-01T22:50:00+06:00", "bank": "DOEL", "name": "Doel Wallet", "token": "[hidden]"}
{"run_id": "R-13", "n": 4, "kind": "BANK_JOINED", "at": "2027-01-01T22:50:00+06:00", "bank": "OHB", "name": "Old Harbour Bank", "token": "[hidden]"}
{"run_id": "R-13", "n": 5, "kind": "RUN_STARTED", "at": "2027-01-01T22:50:00+06:00", "starts_at": "2027-01-01T22:50:00+06:00", "ends_at": "2027-01-01T23:55:00+06:00", "seconds_per_minute": 9.0}
{"run_id": "R-13", "n": 6, "kind": "RUN_ENDED", "at": "2027-01-01T22:50:31+06:00"}
```

Service log:

```json
{"time":"2027-01-01T04:56:54.592222945Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-13:1","bank":"DOEL"}
{"time":"2027-01-01T04:56:54.59341653Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-13:1","bank":"BCB"}
{"time":"2027-01-01T04:56:54.724566613Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-13:1","bank":"OHB"}
{"time":"2027-01-01T04:56:54.846084098Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-13:1","bank":"NEON"}
{"time":"2027-01-01T04:56:54.897811473Z","level":"ERROR","msg":"gave up on a job","job":143,"kind":"event","run":"test-runner:27d8fcd3:R-13:1","attempts":1,"err":"decode: json: cannot unmarshal number 9.0 into Go struct field .seconds_per_minute of type int"}
```

## Complete service log

In the order written, all runs together.

```json
{"time":"2027-01-01T04:49:43.643958109Z","level":"INFO","msg":"ready","port":"9000","city":"test-runner"}
{"time":"2027-01-01T04:49:52.905700444Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-1:1","bank":"BCB"}
{"time":"2027-01-01T04:49:52.906119672Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-2:1","bank":"BCB"}
{"time":"2027-01-01T04:49:52.907614367Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-1:1","bank":"NEON"}
{"time":"2027-01-01T04:49:52.90821591Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-2:1","bank":"NEON"}
{"time":"2027-01-01T04:49:53.033768244Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-1:1","bank":"DOEL"}
{"time":"2027-01-01T04:49:53.034103971Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-2:1","bank":"DOEL"}
{"time":"2027-01-01T04:49:53.153500666Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-2:1","bank":"OHB"}
{"time":"2027-01-01T04:49:53.153788533Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-1:1","bank":"OHB"}
{"time":"2027-01-01T04:49:53.189485257Z","level":"ERROR","msg":"gave up on a job","job":17,"kind":"event","run":"test-runner:27d8fcd3:R-1:1","attempts":1,"err":"decode: json: cannot unmarshal number 1.0 into Go struct field .seconds_per_minute of type int"}
{"time":"2027-01-01T04:49:53.193133043Z","level":"ERROR","msg":"gave up on a job","job":18,"kind":"event","run":"test-runner:27d8fcd3:R-2:1","attempts":1,"err":"decode: json: cannot unmarshal number 1.0 into Go struct field .seconds_per_minute of type int"}
{"time":"2027-01-01T04:50:59.295510997Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-3:1","bank":"DOEL"}
{"time":"2027-01-01T04:50:59.2963581Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-3:1","bank":"OHB"}
{"time":"2027-01-01T04:50:59.340422386Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-4:1","bank":"DOEL"}
{"time":"2027-01-01T04:50:59.379999701Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-4:1","bank":"BCB"}
{"time":"2027-01-01T04:50:59.45733746Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-3:1","bank":"NEON"}
{"time":"2027-01-01T04:50:59.504267084Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-4:1","bank":"OHB"}
{"time":"2027-01-01T04:50:59.586189546Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-3:1","bank":"BCB"}
{"time":"2027-01-01T04:50:59.594982749Z","level":"ERROR","msg":"gave up on a job","job":39,"kind":"event","run":"test-runner:27d8fcd3:R-3:1","attempts":1,"err":"decode: json: cannot unmarshal number 1.0 into Go struct field .seconds_per_minute of type int"}
{"time":"2027-01-01T04:50:59.597568912Z","level":"ERROR","msg":"gave up on a job","job":40,"kind":"event","run":"test-runner:27d8fcd3:R-4:1","attempts":1,"err":"decode: json: cannot unmarshal number 1.0 into Go struct field .seconds_per_minute of type int"}
{"time":"2027-01-01T04:50:59.633685876Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-4:1","bank":"NEON"}
{"time":"2027-01-01T04:52:05.724267241Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-5:1","bank":"NEON"}
{"time":"2027-01-01T04:52:05.725485995Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-5:1","bank":"OHB"}
{"time":"2027-01-01T04:52:05.768206758Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-6:1","bank":"OHB"}
{"time":"2027-01-01T04:52:05.818447504Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-6:1","bank":"BCB"}
{"time":"2027-01-01T04:52:05.889756526Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-5:1","bank":"BCB"}
{"time":"2027-01-01T04:52:05.89135102Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-6:1","bank":"NEON"}
{"time":"2027-01-01T04:52:05.972873204Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-5:1","bank":"DOEL"}
{"time":"2027-01-01T04:52:06.014530955Z","level":"ERROR","msg":"gave up on a job","job":61,"kind":"event","run":"test-runner:27d8fcd3:R-5:1","attempts":1,"err":"decode: json: cannot unmarshal number 1.0 into Go struct field .seconds_per_minute of type int"}
{"time":"2027-01-01T04:52:06.016485568Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-6:1","bank":"DOEL"}
{"time":"2027-01-01T04:52:06.071617142Z","level":"ERROR","msg":"gave up on a job","job":62,"kind":"event","run":"test-runner:27d8fcd3:R-6:1","attempts":1,"err":"decode: json: cannot unmarshal number 1.0 into Go struct field .seconds_per_minute of type int"}
{"time":"2027-01-01T04:53:12.176374442Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-7:1","bank":"OHB"}
{"time":"2027-01-01T04:53:12.17721857Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-7:1","bank":"BCB"}
{"time":"2027-01-01T04:53:12.309550363Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-7:1","bank":"NEON"}
{"time":"2027-01-01T04:53:12.435424542Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-7:1","bank":"DOEL"}
{"time":"2027-01-01T04:53:12.476554495Z","level":"ERROR","msg":"gave up on a job","job":75,"kind":"event","run":"test-runner:27d8fcd3:R-7:1","attempts":1,"err":"decode: json: cannot unmarshal number 1.0 into Go struct field .seconds_per_minute of type int"}
{"time":"2027-01-01T04:53:18.180536916Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-8:1","bank":"BCB"}
{"time":"2027-01-01T04:53:18.181500344Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-8:1","bank":"OHB"}
{"time":"2027-01-01T04:53:18.313327282Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-8:1","bank":"DOEL"}
{"time":"2027-01-01T04:53:18.438350459Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-8:1","bank":"NEON"}
{"time":"2027-01-01T04:53:18.485400734Z","level":"ERROR","msg":"gave up on a job","job":85,"kind":"event","run":"test-runner:27d8fcd3:R-8:1","attempts":1,"err":"decode: json: cannot unmarshal number 1.0 into Go struct field .seconds_per_minute of type int"}
{"time":"2027-01-01T04:54:24.650061351Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-9:1","bank":"NEON"}
{"time":"2027-01-01T04:54:24.650495099Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-9:1","bank":"BCB"}
{"time":"2027-01-01T04:54:24.700597248Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-10:1","bank":"NEON"}
{"time":"2027-01-01T04:54:24.701441177Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-10:1","bank":"BCB"}
{"time":"2027-01-01T04:54:24.774519887Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-9:1","bank":"DOEL"}
{"time":"2027-01-01T04:54:24.82849511Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-10:1","bank":"OHB"}
{"time":"2027-01-01T04:54:24.89875183Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-9:1","bank":"OHB"}
{"time":"2027-01-01T04:54:24.94881592Z","level":"ERROR","msg":"gave up on a job","job":106,"kind":"event","run":"test-runner:27d8fcd3:R-9:1","attempts":1,"err":"decode: json: cannot unmarshal number 1.0 into Go struct field .seconds_per_minute of type int"}
{"time":"2027-01-01T04:54:24.950612364Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-10:1","bank":"DOEL"}
{"time":"2027-01-01T04:54:24.99710935Z","level":"ERROR","msg":"gave up on a job","job":107,"kind":"event","run":"test-runner:27d8fcd3:R-10:1","attempts":1,"err":"decode: json: cannot unmarshal number 1.0 into Go struct field .seconds_per_minute of type int"}
{"time":"2027-01-01T04:55:37.174068579Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-11:1","bank":"DOEL"}
{"time":"2027-01-01T04:55:37.175772805Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-11:1","bank":"BCB"}
{"time":"2027-01-01T04:55:37.302993536Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-11:1","bank":"NEON"}
{"time":"2027-01-01T04:55:37.428688682Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-11:1","bank":"OHB"}
{"time":"2027-01-01T04:55:37.465120179Z","level":"ERROR","msg":"gave up on a job","job":119,"kind":"event","run":"test-runner:27d8fcd3:R-11:1","attempts":1,"err":"decode: json: cannot unmarshal number 1.0 into Go struct field .seconds_per_minute of type int"}
{"time":"2027-01-01T04:55:46.207960287Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-12:1","bank":"NEON"}
{"time":"2027-01-01T04:55:46.208354141Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-12:1","bank":"OHB"}
{"time":"2027-01-01T04:55:46.34213038Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-12:1","bank":"DOEL"}
{"time":"2027-01-01T04:55:46.467794899Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-12:1","bank":"BCB"}
{"time":"2027-01-01T04:55:46.473146479Z","level":"ERROR","msg":"gave up on a job","job":129,"kind":"event","run":"test-runner:27d8fcd3:R-12:1","attempts":1,"err":"decode: json: cannot unmarshal number 1.0 into Go struct field .seconds_per_minute of type int"}
{"time":"2027-01-01T04:56:14.518703119Z","level":"INFO","msg":"no action yet for this kind of event","run":"test-runner:27d8fcd3:R-12:1","n":7,"kind":"RULE_CHANGE"}
{"time":"2027-01-01T04:56:54.592222945Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-13:1","bank":"DOEL"}
{"time":"2027-01-01T04:56:54.59341653Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-13:1","bank":"BCB"}
{"time":"2027-01-01T04:56:54.724566613Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-13:1","bank":"OHB"}
{"time":"2027-01-01T04:56:54.846084098Z","level":"INFO","msg":"bank connected","run":"test-runner:27d8fcd3:R-13:1","bank":"NEON"}
{"time":"2027-01-01T04:56:54.897811473Z","level":"ERROR","msg":"gave up on a job","job":143,"kind":"event","run":"test-runner:27d8fcd3:R-13:1","attempts":1,"err":"decode: json: cannot unmarshal number 9.0 into Go struct field .seconds_per_minute of type int"}
```
