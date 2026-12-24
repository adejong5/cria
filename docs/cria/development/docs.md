# Writing these docs

<Status />

These docs are the Markdown files in `docs/cria/`, built into a site with [VitePress](https://vitepress.dev). Every `.md` file is a page.

## Preview

```sh
cd docs/cria
pnpm install
pnpm dev
```

`pnpm build` writes the static site to `docs/cria/.vitepress/dist`.

## Publishing

Every push to `main` that changes a file in the `paths` list of `.github/workflows/cria-docs.yml` (`docs/cria/`, `config-raw.json`, `frontend/.nvmrc` or the workflow itself) rebuilds the site and publishes it to GitHub Pages, at the address linked under About on the repo's page. You can also run it by hand from the Actions tab.

It needs Pages turned on once, under **Settings → Pages**, with **GitHub Actions** as the source.

## Where things go

| Folder | For |
| --- | --- |
| `getting-started/` | What Cria is, a tour, the roadmap |
| `guide/` | Using Cria, written for everyone at home |
| `self-hosting/` | Running a Cria server |
| `development/` | Working on Cria's code |

A few pages sit at the top of `docs/cria/` because the repo links to them there: `backend.md`, `config.md`, `google.md` and `contributing.md`. The site gives them tidy URLs.

Add new pages to the sidebar in `.vitepress/config.mts`.

## Status tags

Start each page, or section, with a status tag so readers know what works today:

```md
<Status />                     <!-- works today -->
<Status milestone="android" /> <!-- planned for Step 5 -->
```

Milestone ids are in `.vitepress/milestones.ts`, named after the GitHub milestones. When a feature ships, remove the `milestone`, and update the step on the [roadmap](/getting-started/roadmap) when all of it has shipped. A section needs its own tag only when it differs from its page's.

## How to write

- **Casual and plain.** Write like you're explaining it to someone at the kitchen table. "Check it off", not "mark the task entity as completed".
- **Say what it does, not how it feels.** Don't call Cria calm, simple, easy, intuitive or any other mood. Describe what it does and let the product show the rest.
- **Lead with what the reader can do.** The why comes after, if it's needed.
- **Short sentences, plain words.** One idea per paragraph.
- **Keep it generic.** No names, hostnames, hardware or store lists. Use "a household member", "a store", `cria.example.com`.

## The look

The theme in `.vitepress/theme/cria.css` uses the default Cria theme, Sage & Vicuña Gold, in light and dark, with Plus Jakarta Sans. Sage is for links and buttons. Gold marks wins only, never status, so status tags use sage and grey.

## Generated pages

[Vikunja settings](/self-hosting/configuration) is built from `config-raw.json` at the repo root each time the site builds. Don't edit it by hand. Add to `config-raw.json` upstream instead.
