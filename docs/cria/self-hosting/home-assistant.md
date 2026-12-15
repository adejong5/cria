# Home Assistant

<Status />

Cria can show up as to-do lists in [Home Assistant](https://www.home-assistant.io/integrations/todo/), so you can see and check off tasks from your dashboards and automations.

## Two ways to connect

- **CalDAV (built in):** add Home Assistant's CalDAV integration and point it at Cria's CalDAV address, `https://<your Cria address>/dav/`. Sign in with a Cria [API token](#api-tokens) rather than your password.
- **The Vikunja integration (HACS):** the community [Vikunja integration](https://github.com/joeShuff/vikunja-homeassistant) talks to Cria's API, since Cria is built on Vikunja.

Try CalDAV first, and check that both adding and checking off a task work from Home Assistant.

## Repeat rules

<Status milestone="backend" />

Repeat rules (RRULE) and all-day due dates round-trip over CalDAV, so a task that repeats "every weekday" in Cria shows up that way in Home Assistant and other CalDAV apps.

## API tokens

Create a token in Cria under **Settings → API tokens**, with only the permissions it needs. You can revoke it at any time without changing your password.

## Notifications

Cria sends its own notifications, so you don't need Home Assistant for reminders. See [Notifications](/guide/notifications).
