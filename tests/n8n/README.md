# Autonomous tests with n8n

n8n starts the tests, waits, and reports faults without a person. It is a test tool only. It is not part of our service and must not be deployed.

| Workflow | What it does | Needs |
|---|---|---|
| 1 Event intake | Sends 34 requests at once: missing and wrong keys, broken JSON, and 30 copies of one event | Our backend |
| 2 City runs | Starts each chosen problem, waits for the end, then looks for cases left open, freezes still temporary or under review, double freezes, and outcomes that do not fit the freezes | Backend and Test Runner |
| 3 Proof database | Compares one attempt with the answer key in `tests/proof` | Nothing else |

## Set up, once

1. Start Docker Desktop, and put `CITY_KEY` in `.env` in the repository root.
2. In PowerShell, from the repository root:

       docker compose --env-file .env -f tests/n8n/docker-compose.yml up -d

3. Open http://localhost:5678 and create the local owner account. Wait for this page before step 4, because importing too early fails.
4. Load the workflows:

       docker exec golden-hour-tests-n8n-1 n8n import:credentials --input=/bench/credentials/proof-db.json
       docker exec golden-hour-tests-n8n-1 n8n import:workflow --separate --input=/bench/workflows

## Run

    .\tests\n8n\run.ps1                                # all three
    .\tests\n8n\run.ps1 -Only intake
    .\tests\n8n\run.ps1 -Only runs -Problems "D1,D2,D3" -SecondsPerMinute 3
    .\tests\n8n\run.ps1 -Only proof -Label "<commit>"

If PowerShell blocks the script, start it with `powershell -ExecutionPolicy Bypass -File tests\n8n\run.ps1`.

Each test prints one line, `PASSED` or `FAILED` with the reasons. The exit code is the number of failed tests. To watch a test step by step, open the workflow in the browser and press **Execute workflow**.

**Repeat by itself:** in the browser, add a **Schedule Trigger**, connect it to the second node, and publish the workflow. Do this only for workflow 1 or 3. Two city runs can be active at once, so a schedule on workflow 2 can block your own.

**Problems run one after another.** At 9 seconds a minute a full run takes about 11 minutes, so use a faster clock for the single cases.

## Good to know

- Inside Docker, `localhost` is the container. The addresses therefore use `host.docker.internal`.
- Workflow 2 shares the city's limit of 10 requests a second with our backend, so it asks only every 10 seconds.
- The city does not list direct replies. Workflow 2 lists the messages that are in no case; check those in our own records.
- A pass means "no forbidden result", not "every decision was right". Read the records as well.
- After you edit a workflow in the browser, download it and replace the file in `workflows/`. After you edit a file, import it again.
- Workflow 1 passes against our real backend (commit `0ef127b`). Workflow 2 has been tried only against a small stand-in for the city, because it needs a registered team.
- The proof database uses port 5435. Our own development database uses 5434.
- After changing `tests/proof/*.sql`, run `down -v` as below and start again. This also removes the n8n account and its history.

Stop: `docker compose --env-file .env -f tests/n8n/docker-compose.yml down` (add `-v` to delete its data as well).

## When not to use n8n

Keep the trace, decisions, restarts and `504` cases in Go tests. They run in milliseconds, can use a fake clock, and can count effects at a fake city. n8n is for whole runs from outside.
