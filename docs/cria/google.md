# Google Calendar setup

<Status milestone="backend" />

Cria needs its own Google Cloud OAuth client to read calendars and create events. You set this up once, then each person links their own Google account from their settings.

## 1. Create a Google Cloud project

In the [Google Cloud console](https://console.cloud.google.com/), create a project and enable the **Google Calendar API** for it.

## 2. Set up the consent screen

Under **Google Auth Platform**, set up the consent screen as an **External** app, and add the scopes Cria uses:

- `calendar.events`: create and update events for timed tasks
- `calendar.calendarlist.readonly`: list your calendars for the week view
- `openid` and `email`: know which Google email to send invites to

Then **publish** the app. While it's left in *Testing*, Google expires its sign-ins after 7 days and everyone has to link again. You'll see an "unverified app" warning when linking; for a household's own server that's fine.

## 3. Create the OAuth client

Create an OAuth client of type **Web application**, with this redirect URI:

```text
https://<your Cria address>/api/v2/cria/google/callback
```

## 4. Configure Cria

Put the client's details in Cria's settings under `cria.google.*`, along with an encryption key used to protect stored Google tokens. The exact key names are listed in [Cria settings](/self-hosting/cria-settings) once this feature lands.

## 5. Link accounts

Each person opens their settings, links their Google account, and picks which calendars show in the week view. Unlinking also revokes Cria's access at Google.
