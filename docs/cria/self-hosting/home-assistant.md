# Home Assistant

<Status />

Cria can show up as to-do lists in [Home Assistant](https://www.home-assistant.io/integrations/todo/), so you can see and check off tasks from your dashboards and automations.

## Two ways to connect

- **CalDAV (built in):** add Home Assistant's CalDAV integration and point it at the address shown in Cria under **Settings → Other apps → Calendar apps (CalDAV)**. Sign in with a [CalDAV token](#tokens) rather than your password.
- **The Vikunja integration (HACS):** the community [Vikunja integration](https://github.com/joeShuff/vikunja-homeassistant) talks to Cria's API, since Cria is built on Vikunja.

Try CalDAV first, and check that both adding and checking off a task work from Home Assistant.

## Repeat rules

Repeat rules (RRULE) and all-day due dates round-trip over CalDAV, so a task that repeats "every weekday" in Cria shows up that way in Home Assistant and other CalDAV apps.

- **All-day tasks** are sent as a date without a time, and a task saved with a date only becomes all-day in Cria.
- **Changing the repeat** in a CalDAV app changes it in Cria. To remove a repeat, use Cria: many CalDAV apps leave the rule out when they save a task, so a missing rule can't be taken to mean "stop repeating".
- **Rules Cria doesn't support**, such as hourly repeats, are not stored. The save still works and the task keeps its old rule.
- **Checking off a repeating task** in a CalDAV app moves it to its next date, as in Cria.

## Tokens

- **For CalDAV**, make a token under **Settings → Other apps → Calendar apps (CalDAV)**. An API token also works, but only if it includes the CalDAV permission.
- **For the Vikunja integration**, create a token under **Settings → Other apps → API tokens**, with only the permissions it needs.

You can revoke either kind at any time without changing your password.

## Notifications

Cria sends its own notifications, so you don't need Home Assistant for reminders. See [Notifications](/guide/notifications).
