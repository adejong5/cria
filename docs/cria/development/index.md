# Repo layout

Cria is current upstream [Vikunja](https://github.com/go-vikunja/vikunja) with Cria's work on top. Most of the repo is upstream's. Cria's own code lives in a few clearly marked places.

| Path | What |
| --- | --- |
| `pkg/`, `frontend/` | Upstream Vikunja: the Go API and the existing Vue app. Changes here stay small so upstream merges stay easy. |
| `pkg/cria/` | Cria's backend, one package per feature, plus the test harness. See [Backend structure](/development/backend). |
| `pkg/routes/api/v2/cria_*.go` | Cria's `/api/v2` routes. |
| `web-next/` | Cria's web app, served at `/`. Vikunja's own app stays under `/classic`. |
| `docs/cria/` | These docs. |
| `.github/cria/` | Cria's CI checks, PR reviews and the upstream sync script. |
| `.github/workflows/cria-*.yml` | Cria's CI, reviews, image build and docs site. |

## Rules of the road

The full rules are in [CRIA.md](../../../CRIA.md). The short version:

- **New API routes go on `/api/v2` only.** `/api/v1` is frozen.
- **Cria's app uses the generated API client**, built from the v2 OpenAPI spec. No hand-written service layers.
- **Cria never changes upstream tables.** It adds its own `cria_` tables keyed by upstream ids.
- **Every change to an upstream file is a small hook** marked `// cria:` and listed in `CRIA.md`.
- **No site-specific data** anywhere in the repo: no names, hostnames, hardware or store lists. Those are configuration.
