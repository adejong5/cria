# Cria: Built on Vikunja

Cria is a calm, AI-assisted shared to-do app built on [Vikunja](https://vikunja.io).
This repository is current upstream Vikunja with Cria's work on top.

Read this file together with [AGENTS.md](AGENTS.md), which holds upstream
Vikunja's rules. Where they differ, this file wins for Cria code.

## Keep this repo generic

No personal, household or machine-specific details in this repo: no names,
hostnames, IP addresses, hardware, store lists or deployment setup. Anything
site-specific is configuration, supplied at deploy time.

## Clean from the start

- **API: `/api/v2` only.** Every Cria endpoint is a Huma route on `/api/v2`
  (see the `api-v2-routes` skill). Cria code never adds to or calls `/api/v1`.
  Upstream still ships v1 for older clients; it's frozen, and Cria leaves it alone.
- **Frontend: the generated client only.** Cria's UI talks to the API through the
  client generated from the v2 OpenAPI spec (`@hey-api/openapi-ts`). No
  hand-written `services/` or `modelTypes/` layers.

## Repository layout

| Path | What |
| --- | --- |
| `pkg/`, `frontend/` | Upstream Vikunja (Go API, existing Vue UI). Keep changes here small and well-placed so upstream merges stay easy. |
| `.github/workflows/cria-image.yml` | Builds the container image to GHCR on push to main. Upstream's workflows are kept but disabled in GitHub. |

Planned: `web-next/` (Cria's frontend), `pkg/cria/` (Cria backend features:
AI endpoints, push notifications, Google Calendar, RRULE recurrence, store
departments).

## Upstream

`upstream` is github.com/go-vikunja/vikunja. Bring it in with a merge
(`git fetch upstream && git merge upstream/main`), not a rebase, so pushed
history is never rewritten.

## Rules for Cria code

- Put new Cria backend code in its own packages (`pkg/cria/...`) and register
  it with as few lines as possible in upstream files.
- New tables need migrations under `pkg/migration/` like any upstream table.
- External services (the Ollama LLM, the Whisper speech-to-text server) are
  reached through URLs in Cria's config, never hard-coded.
