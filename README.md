<p align="center"><img src="docs/cria/public/logo.svg" alt="Cria logo" width="96"></p>

# Cria

Cria is a to-do app with sharable lists, voice entry and AI help. It's built on [Vikunja](https://vikunja.io) and runs on your own server.

> [!NOTE]
> Cria is in development. The [roadmap](docs/cria/getting-started/roadmap.md) shows what's done and what's next.

## What it does

- **Sharable lists.** Each person has their own lists. Share a list, or a group of lists, with someone else, choose whether they can view, edit or manage it, and assign tasks to them.
- **Voice entry.** Tap the mic and say a task. Cria fills in the due date, repeat rule, reminder and assignee.
- **Questions about your tasks.** Ask what's due, what got done, or when there's time for something.
- **Lists in groups.** Put lists inside other lists to group them.
- **Task sorting.** Sort the tasks in a list by hand, A to Z, by due date, by priority, or by store department. Each list remembers its choice.
- **Grocery lists in aisle order.** Save the order of a store's departments or aisles, and sort that store's list by it. Cria tags each item with its department and remembers corrections.
- **Calendar.** See shared Google calendars for the week next to what's due. Timed tasks can create calendar events and invite the people assigned.
- **Reminders.** Push notifications on the web and in the Android app, with Done and Snooze on the notification.
- **Local AI.** The language model runs on your own network through [Ollama](https://ollama.com), and speech-to-text through a Whisper server there too.
- **Themes.** Four colour themes, each with light and dark, chosen per person.

## Docs

The docs live in [`docs/cria/`](docs/cria/) and are published to this repo's GitHub Pages site (linked under About).

- [Getting started](docs/cria/getting-started/index.md)
- [Running Cria](docs/cria/self-hosting/index.md)
- [Development](docs/cria/development/index.md)

## Development

Read [CRIA.md](CRIA.md) first. It covers how this repo is laid out, the rules for Cria code, and how upstream Vikunja is kept in sync. [CONTRIBUTING.md](CONTRIBUTING.md) covers issues, commits and pull requests, and the [maintainer guide](docs/cria/contributing.md) covers merges, upstream syncs and CI.

```sh
mise install        # Go, Node and pnpm at the pinned versions
mage build          # build the API
./vikunja           # run it on :3456
```

See [Local development](docs/cria/development/local-dev.md) for tests, linting and the frontend.

## License and credit

Cria is built on [Vikunja](https://github.com/go-vikunja/vikunja). If Vikunja is useful to you, consider [supporting it](https://vikunja.io/support/).

Most of this repository is licensed under [AGPL‑3.0‑or‑later](LICENSE). The contents of [`desktop/`](desktop/) are licensed under [GPL‑3.0‑or‑later](desktop/LICENSE).

Background images from Unsplash are distributed under the [Unsplash License](https://unsplash.com/license), which requires credit to the photographer and Unsplash. See [Unsplash's terms](https://unsplash.com/terms).
