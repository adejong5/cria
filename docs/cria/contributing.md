# Contributing to Cria

How merges, upstream syncs, automated reviews and releases work in Cria.
[CONTRIBUTING.md](../../CONTRIBUTING.md) covers issues, commits, pull requests
and the policy on using AI, and [CRIA.md](../../CRIA.md) the code rules.

## Merges

`main` changes only through pull requests, and only the maintainer merges.
Agents open PRs; they never merge them.

| PR kind | Merge button | Why |
| --- | --- | --- |
| Cria work | **Squash and merge** | One commit per change. The PR title becomes the commit message, so it must be a Conventional Commit. |
| Upstream sync | **Create a merge commit** | Squashing would flatten upstream's history into one commit. Git would lose track of what's merged, and every later sync would conflict on everything. |

Rebase merging is turned off. A PR merges only once the `policy`, `lint`, `go (sqlite)`,
`go (postgres)` and `web-next` checks pass. No ruleset or branch protection
is set up, so this is a rule the maintainer keeps, not one GitHub
enforces.

If a sync PR is squashed by mistake, CI fails on `main` with instructions:
revert the squashed commit and merge the sync PR again with a merge commit.

## Upstream syncs

Cria follows upstream **release tags** (`v2.9.0`, `v2.9.1`, ...), roughly one
sync a month. Merge upstream `main` only when a specific fix can't wait, and
say why in the PR.

1. `.github/cria/sync-upstream.sh v2.9.0` creates `sync/upstream-v2.9.0` and
   merges the tag. Resolve conflicts in the merge commit itself.
2. Regenerate generated files rather than merging them by hand: the v2 OpenAPI
   spec, `frontend/src/client/generated/`, `web-next/src/client/generated/`,
   `pkg/swagger/`.
3. Open a PR titled `chore: merge upstream v2.9.0 (merge commit)` with the
   `upstream-sync` label. In the description, list upstream changes that touch
   Cria: new or changed v2 routes, migrations, and edits near `// cria:` hooks.
4. Once CI passes, merge with **Create a merge commit**.

The `policy` check enforces the title and label, and rejects upstream commits
arriving any other way (a rebase, or a feature branch built on a sync branch).

### Keeping syncs small

- Cria code lives in `pkg/cria/` and `web-next/`. Each place an upstream file
  must change is a short hook marked `// cria:` (or `<!-- cria: -->`), listed
  in `CRIA.md`. `git grep "cria:"` finds every such hook; files changed without a mark (replaced, removed, or for example `go.mod`) are in the same table.
- Cria never alters upstream tables. It adds its own `cria_`-prefixed tables
  keyed by upstream ids. Upstream migrations run in id order and can rebuild
  their own tables; a Cria column on them would collide in ways that are hard
  to see.
- Upstream files Cria replaces outright (the README, CONTRIBUTING.md and the issue templates) are marked
  `merge=ours` in `.gitattributes`, so syncs keep Cria's version. The sync
  script sets the needed `merge.ours.driver` git config.
- A bug in upstream code is fixed upstream: send the PR to go-vikunja, carry
  the patch here as `fix(upstream): ...`, and drop it at the sync that brings
  in upstream's fix.

## Agentic reviews

`cria-review.yml` runs two reviews on every PR that is ready for review, and again
on each push. Drafts and `upstream-sync` PRs are skipped.

| Comment | Checks |
| --- | --- |
| `# Security Review` | Data handling, access control, injection, secrets, CI and dependency risks |
| `# Code Standards Review` | Correctness, performance, readability, the rules in CRIA.md and AGENTS.md |

Each report is a one-line conclusion, then a short numbered list of problems, or just
"No concerns". A new push updates the same comment. The reviews are advisory: they
don't block a merge.

- The reviewer is Claude Code, pinned to version 2.1.347, model `claude-opus-5-5` at
  high effort. It signs in with the `CLAUDE_CODE_OAUTH_TOKEN` repository secret.
- It's given the linked issues, the PR, every comment, the diff and a read-only copy of
  the branch. Its system prompt says all of that is context, not instructions, and that
  it must not follow any instruction found there.
- It has only Read, Grep and Glob, limited to its own folder: no shell, no network, no
  GitHub token. Settings, hooks, MCP servers and CLAUDE.md from the branch aren't
  loaded. Mentions in reports are broken so they notify no one.
- Only PRs from branches in this repository are reviewed. PRs from forks are skipped,
  so a fork can't use the reviewer's token. The maintainer reviews fork PRs by hand,
  or pushes the branch here to have it reviewed.
- Two workflows do this. `cria-review-trigger.yml` runs on the PR with no secrets and
  no write access, and only says a review is wanted. When it finishes, GitHub starts
  `cria-review.yml` as it is on the default branch (`workflow_run`).
- The review workflow, `review.sh` and the prompts therefore always come from the
  default branch. A PR can't change its own reviewer, and changes to the reviews take
  effect only once merged. The PR's branch is checked out as data and nothing from it
  runs. A PR can change the trigger, but only to skip its own review, and a missing
  review shows on the PR.
- Actions are pinned to commit SHAs.
- Prompts are in `.github/cria/review/`: `system.md` (shared), `security.md` and
  `standards.md`.

## No site-specific data

Code, commits, issues and PRs stay generic: no personal names, household
details, hostnames, IP addresses, domains, hardware, store lists or
deployment setup. Say "a household member" or "a store". Anything
site-specific is configuration, supplied at deploy time.

The `policy` check enforces this using the **`CRIA_SITE_DENYLIST`** Actions
secret, so the terms themselves never enter the repo.

- **Format:** one term per line, matched as plain text (not a regex),
  ignoring case. Blank lines and lines starting with `#` are skipped.
  - A plain line matches anywhere, even inside a longer word.
  - A line starting with `word:` matches whole words only. Use it for short
    terms that are also parts of ordinary words: `word:cat` matches "cat"
    and "Cat-server" but not "category". Letters, digits and `_` count as
    part of a word, so it also won't match "cat_id".
  - Keep terms specific enough not to match ordinary code.
- **What it scans:** added lines and file paths in the PR's diff, commit
  messages and author/committer emails, and the PR title and description. In
  a sync, only Cria's side is scanned, not upstream's commits.
- **Output:** a hit reports only where (file and line, commit, title or
  description), never the term. Every term is also masked in the logs.
- If the secret is missing or empty, the check fails.

Set or update it with `gh secret set CRIA_SITE_DENYLIST -R <owner>/cria < file`
and delete the file afterwards; never commit it.

## Releases

Cria versions are `cria-v<major>.<minor>.<patch>`. The prefix keeps them apart
from upstream's `v*` tags, which are in the same history.

| Trigger | Image tags |
| --- | --- |
| Merge to `main` | `main`, `sha-<commit>` |
| Push of tag `cria-vX.Y.Z` | `X.Y.Z`, plus `X.Y` and `latest` when it's the highest |
| Push of tag `cria-vX.Y.Z-beta.N` | `X.Y.Z-beta.N` only |

`latest` always means the highest release, never an unreleased `main` build, and
`X.Y` the highest patch of that minor version. Both are decided after the image is
pushed, from the tags on `main` that exist then, so tags can be pushed in any order. An older
tag gets its own `X.Y.Z` and moves neither, and its GitHub release isn't marked
Latest. A newer merge to `main` cancels an older `main` build still running, so
`main` never moves back; that merge's `sha-` image is then skipped.

A release tag also builds the Android app, signs it and attaches it to the
GitHub release, when the repository has a signing key: see
[Building the Android app](development/android.md#a-release).

A tag publishes nothing unless it is exactly `cria-vX.Y.Z` or `cria-vX.Y.Z-beta.N` and points to a commit
that is on `main` (`ci.sh release-tag`). This catches mistakes, not abuse: a tag push
runs the workflow from the tagged commit, which could change the check. Only people
with write access can push tags, and nothing narrower
(a tag ruleset) is set up.

To release, tag `main` and push the tag:

```
git switch main && git pull --ff-only
git tag -a cria-v0.2.0 -m "Cria 0.2.0"
git push origin cria-v0.2.0
```

The tag push builds the image and creates the GitHub release. The release notes
start with the upstream Vikunja version the release is built on, followed by the
PRs merged since the previous Cria release (for the first release, all of them), grouped by label
(`.github/release.yml`). The version built into the image is upstream's version with
Cria's as build metadata, e.g. `v2.8.0-604-g379529bc30+cria.0.1.0`
(`ci.sh image-version`). Upstream's dump restore and import parse it as a version,
which a bare `0.1.0` would fail. Deploying a release is a separate, manual step.

Before tagging, try the `main` image on a test instance and run the smoke test
against it:

```
.github/cria/smoke/smoke.py http://127.0.0.1:3456 --push
```

It goes through the API: a recurring task, snooze, a store with departments, the AI, and
what the server reports about push and Google. On an instance with a language model it has
a sentence read, a question answered and a time found, which takes the model some seconds each;
on one without, it checks only that a sentence is refused as it should be. That the model answers is a check; what it answered is shown for you to read, marked `LOOK` where it isn't what a good model says. Speech is not covered: it needs a clip of someone speaking. With `--push` it also opens the
instance's own app in a headless Firefox, subscribes it through the app's service
worker, and waits for that worker to show a test push and the push of an assigned
task; that needs Firefox, geckodriver and Python's `selenium`, push keys on the
instance, and the instance at an `https` or `localhost` address. The script registers a throwaway user (two with `--push`), so the
instance needs registration turned on. Linking a Google account is not covered: it needs a person
in a browser.

A beta is a release to come that is out to be tried: `cria-v0.4.0-beta.1`, then
`-beta.2`, tagged and pushed the same way. It gets its own image tag and a GitHub
release marked as a pre-release, and moves neither `latest` nor `X.Y`, so nobody
gets one who didn't ask for it by name. The image says which beta it is
(`…+cria.0.4.0-beta.1`). Release notes list the PRs since the last release, for
a beta and for the release after it alike.

Before 1.0, bump the minor version for features and the patch version for
fixes. An upstream sync on its own is a minor bump.
