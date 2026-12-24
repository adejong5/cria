# Moving from Todoist

<Status />

Cria can import everything from Todoist: projects, tasks, labels, due dates, priorities, notes and done tasks.

## Before you start

Whoever runs Cria needs to turn on the Todoist importer. Create an app in the [Todoist App Management Console](https://developer.todoist.com/appconsole.html), then set:

| Setting | Value |
| --- | --- |
| `migration.todoist.enable` | `true` |
| `migration.todoist.clientid` | the app's client id |
| `migration.todoist.clientsecret` | the app's client secret |
| `migration.todoist.redirecturl` | `https://<your Cria address>/migrate/todoist` |

## Importing

1. Open the classic app (**More → Classic app** in Cria), and there **Settings → Import from other services**. Pick Todoist.
2. Sign in to Todoist and allow access.
3. Wait for the import to finish. Large accounts can take a few minutes.

## Doing the big switch

<Status milestone="cutover" />

A clean switch works best:

1. Start from a fresh Cria database, so nothing old gets mixed in.
2. Import from Todoist, right before you switch.
3. Set up your stores' department orders. See [Grocery lists](/guide/grocery-lists).
4. Move any integrations, like [Home Assistant](/self-hosting/home-assistant), over to Cria.
5. Turn off Todoist's reminders, and its integrations elsewhere, so nobody gets things twice.

Repeating tasks come over with Todoist's simpler patterns. Check any tricky ones after the import and give them a [repeat rule](/guide/repeating-tasks).
