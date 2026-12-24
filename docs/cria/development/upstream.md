# Keeping up with Vikunja

<Status />

Cria follows upstream Vikunja's **release tags**, roughly once a month. Upstream arrives only through sync PRs, merged with a merge commit so Git keeps track of what's already in.

Why it's set up this way, and how to keep syncs small:

- Cria's code lives in `pkg/cria/` and `web-next/`, away from upstream's.
- Each change to an upstream file is a short hook marked `// cria:` (or `<!-- cria: -->`). `git grep "cria:"` finds them; files changed without a mark (replaced, removed, or for example `go.mod`, a test and the generated client) are listed with them in `CRIA.md`.
- Cria adds its own `cria_` tables and never alters upstream ones.
- The code still says "vikunja" in most places. Renaming it would make every sync conflict, so Cria is a display name only.

The step-by-step sync process, merge rules and checks are in [Contributing](/development/contributing#upstream-syncs).
