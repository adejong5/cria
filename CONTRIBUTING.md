# Contributing to Cria

Cria is a to-do app built on [Vikunja](https://github.com/go-vikunja/vikunja).
You don't need to write code to help, and if you do send code, an AI assistant
is welcome to help you.

This page covers issues, commits and pull requests. [CRIA.md](CRIA.md) has the
rules for Cria's code, and the [maintainer guide](docs/cria/contributing.md)
covers merges, upstream syncs, automated reviews and releases.

## Ways to help

- **Report a bug:** open an issue with the **Bug** template.
- **Suggest a feature:** open an issue with the **Feature** template and
  describe what you want to do. You don't need to know how it would be built.
- **Fix something yourself:** send a pull request, as described below.
- **A bug in Vikunja itself** (it happens in upstream Vikunja too) belongs
  [upstream](https://github.com/go-vikunja/vikunja/issues).

## Using AI

AI assistants are welcome, for code, docs, issues and reviews, and you don't
have to say whether you used one. What we ask:

- **You can explain it.** Say, in your own words, what the problem is as you
  saw it and how your change fixes it.
- **You answer review questions yourself,** even briefly.
- **You've run it.** Don't make a reviewer the first one to run the code or
  read the diff.
- **Bug reports are real.** Only report a bug you have seen happen.
- **Keep it short.** Generated issues, PR descriptions and commit messages
  tend to run long. Say what changed and why, and stop.

If you use an AI coding assistant, point it at [CRIA.md](CRIA.md) and
[AGENTS.md](AGENTS.md). Agents open pull requests; they never merge them.

## Issues

Every change starts with an issue. The issue is where we agree on the problem
before anyone looks at code.

- **One problem per issue.** Two bugs are two issues.
- **Title** it the way the fix's pull request will be titled, as a
  [Conventional Commit](#commits): `fix(backend): reminders fire twice after a snooze`.
- **Template:** Bug, Feature or Chore.
- **Bugs** say what you did, what you expected and what happened, with the
  Cria version and how you run it.
- **Labels:** one type (`bug`, `feature`, `chore`) and one or more areas
  (`backend`, `web`, `android`, `ai`, `upstream`).
- **Milestone:** the build step the work belongs to.
- **Closing:** `duplicate` or `wontfix`, with a comment saying why.

## Commits

Commits follow [Conventional Commits](https://www.conventionalcommits.org/):

```
type(scope): what changed, in the imperative

Why, if the title doesn't say it. Wrap at 72 characters.
```

- **Types:** `feat`, `fix`, `docs`, `refactor`, `test`, `perf`, `ci`,
  `build`, `chore`.
- **Scopes:** `backend`, `web`, `web-next`, `android`, `ai`, `docs`, `ci`,
  `upstream`. Leave it off when the change spans several.
- **Title:** lower case after the colon, no full stop, 72 characters at most.
- **One change per commit,** so each one builds and its tests pass.
- **A breaking change** gets `!` after the type (`feat(backend)!: ...`) and a
  `BREAKING CHANGE:` line in the body.
- **Fixes to upstream code** are `fix(upstream): ...` (see
  [CRIA.md](CRIA.md)).
- **Commit under a GitHub no-reply address** if you don't want your email in
  the history.

Pull requests are squash-merged, so the commits on your branch are for you
and the reviewer. The pull request's title becomes the commit on `main`.

## Pull requests

Branch from `main` and open the pull request against `main`. Open it as a
draft while you're still working; automated reviews start once it's ready.

A pull request needs:

1. **A linked issue:** `Closes #123` in the description.
2. **One change.** A fix and an unrelated tidy-up are two pull requests.
3. **A Conventional Commit title.** It becomes the commit on `main`.
4. **Tests** that fail without the change and pass with it.
5. **Screenshots** for anything you can see in the app.
6. **No site-specific data:** no personal names, household details, host
   names, IP addresses, domains, hardware, store lists or deployment setup,
   in code, commits, the title or the description. Use made-up examples.
   The `policy` check enforces this.
7. **Credit for anything you didn't write.** Code, text, images or fonts from
   another project need a license that allows it.
8. **The template's checklist** worked through, and **the checks passing.**

Keep the description short: what changed and why, and anything a reviewer
should look at closely. If `main` moves on, merge it into your branch; don't
rebase a branch that's under review. Only the maintainer merges.

## Setting up

You need the versions pinned in `mise.toml` (Go, Node and pnpm). With
[mise](https://mise.jdx.dev) installed, `mise install` sets them all up.

```sh
mage build          # build the API
./vikunja           # run it on :3456
```

[Local development](docs/cria/development/local-dev.md) covers the rest.

## Checks

Run these before you open a pull request:

```sh
gofmt -l pkg/                   # must print nothing for files you changed
mage lint:fix                   # Go changes
go test ./pkg/cria/...          # Cria's packages
mage test:filter <TestName>     # upstream packages you touched
```

Plain `go test` doesn't work for most upstream packages; use `mage test:*`.

For `web-next/` or `docs/cria/` changes, run these in that folder:

```sh
pnpm install
pnpm run lint                   # web-next only
pnpm run typecheck
pnpm run build                  # for the docs, this also checks the links
```

## License

By contributing, you agree that your work is licensed under
[AGPL-3.0-or-later](LICENSE), like the rest of the repository.
