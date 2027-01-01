---
name: golden-hour-deploy
description: Use when deploying Golden Hour to Render, setting environment variables, switching from the Test Runner to the Evaluator, checking the public event URL, restarting the live backend, or preparing for the submission deadline.
---

# Deployment

Use the installed `render-deploy` skill for Render's own steps. These are the project's needs.

## Setup

- One always-on **paid** web service from a multi-stage Dockerfile: build React, build Go, copy both into a small image with CA certificates and time-zone data.
- Free web services sleep after 15 minutes without traffic, which would miss events. Creating paid services needs the team's approval first.
- Render Postgres in the **same region**, using its internal address. Free databases expire after 30 days, which is enough for the event.
- Listen on `0.0.0.0:$PORT`. Health check: `/healthz`, which confirms the database but does not call the city or a model.
- Secrets are entered in Render by the team. Never in the repository, image or chat.

Deploy the skeleton in the first hour. Deployment problems are cheap in the morning and dangerous at 3:45.

## Testing the deployed version

The Test Runner runs on a laptop. It can send events to the public URL, but the deployed service cannot reach the laptop's `localhost` to call back. Full runs therefore need either the Evaluator or a temporary tunnel to the Test Runner. A tunnel exposes the Test Runner publicly, so agree first, use it briefly, and close it afterwards.

## Switch to the Evaluator

1. Set `CITY_ENV=evaluator`, `CITY_URL` and `CITY_KEY` together, then restart.
2. Confirm `GET /v1/documents` works **from the deployed service**, and that the count and hashes match our prepared library.
3. Old Test Runner records remain, kept apart by `run_uid`.

## Event URL

Submit the exact full address, such as `https://<service>.onrender.com/events`. No redirect, including `http` to `https` or a trailing slash. Test with `curl -i -X POST`: a wrong key gives `401`, never `301`, `307` or `308`.

## Restart

Judges may stop and restart the backend, so write exact steps for the form and try them. The service must handle `SIGTERM`, migrate safely when two copies overlap, and continue the run (`reliability` skill).

## Before 4:00 PM

- [ ] Deployed commit equals the latest commit on GitHub, and the repository can be opened
- [ ] Event URL, health check and all three logins tested from a phone network
- [ ] BCB and NEON accounts approved, with passwords made only for this event
- [ ] Evaluator key set; documents load from the deployed service
- [ ] Meta and Claude keys have credit; a fallback call has worked from Render
- [ ] Automatic deployment turned **off**, so that nothing changes after the deadline
- [ ] Database backup taken
- [ ] A restart during a run has been tested

After 4:00 PM, restarting is allowed. Changing the deployed version is not.
