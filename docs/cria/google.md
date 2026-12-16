# Google Calendar setup

<Status milestone="backend" />

Cria needs its own Google Cloud OAuth client to read calendars and create events. You set this up once, then each person links their own Google account.

So far the server side is there, over the API: linking, the list of calendars, the choice of which to show, and their events for a week view. The settings page and the week view itself come with the new app, and events for timed tasks with a later backend change.

## 1. Create a Google Cloud project

In the [Google Cloud console](https://console.cloud.google.com/), create a project and enable the **Google Calendar API** for it.

## 2. Set up the consent screen

Under **Google Auth Platform**, set up the consent screen as an **External** app, and add the scopes Cria uses:

| Scope | What Cria does with it |
| --- | --- |
| `.../auth/calendar.events` | Reads the events of the calendars you show, and creates and updates events for timed tasks |
| `.../auth/calendar.calendarlist.readonly` | Lists your calendars, so that you can choose which to show |
| `openid`, `email` | Knows which Google account is linked, and its address for invites |

Then **publish** the app. While it's left in *Testing*, Google ends its links after 7 days and everyone has to link again. You'll see an "unverified app" warning when linking; for a household's own server that's fine.

## 3. Create the OAuth client

Create an OAuth client of type **Web application**, with this redirect URI:

```text
https://<your Cria address>/api/v2/google/callback
```

It has to match `service.publicurl` exactly, followed by `api/v2/google/callback`.

## 4. Configure Cria

Three settings, all needed, plus `service.publicurl`:

| Setting | Environment variable | What |
| --- | --- | --- |
| `cria.google.clientid` | `VIKUNJA_CRIA_GOOGLE_CLIENTID` | The OAuth client's ID |
| `cria.google.clientsecret` | `VIKUNJA_CRIA_GOOGLE_CLIENTSECRET` | The OAuth client's secret |
| `cria.google.encryptionkey` | `VIKUNJA_CRIA_GOOGLE_ENCRYPTIONKEY` | A key of your own that stored Google tokens are encrypted with: 32 random bytes, as base64 |

Make the key with:

```sh
openssl rand -base64 32
```

Pass the secret and the key from your deployment's secrets, not in `config.yml`. If something is missing or the key is not 32 bytes, linking stays off and the server's log says why.

## 5. Link accounts

Each person links their own Google account. Google shows its consent screen; both calendar permissions have to stay ticked, or the account isn't linked. A person has one Google account linked at a time: linking another replaces it.

Linking has to finish within 10 minutes, in the browser it was started in.

To begin with, the account's own calendar is the one shown. Calendars others shared with the account are in the list to choose from.

## What is stored

- The account's email address and Google's id for it.
- A refresh token, which lets Cria act for the account until it is unlinked. It is encrypted with your key (AES-256-GCM) before it is stored, and never leaves the server. A database dump alone can't use it.
- Which calendars to show.

Calendar contents are not stored. Events are read from Google when the week view asks for them, and kept in the server's memory for up to a minute.

## Unlinking, and links that end

Unlinking removes all of the above and revokes Cria's access at Google. If Google can't be reached at that moment, unlinking fails and can be tried again, so that no access is left behind.

A link also ends when the person removes Cria under *Third-party apps* in their Google account. Cria notices at its next call to Google and asks for the account to be linked again.

When a Cria user is deleted, their link is removed with them and revoked at Google. If Google can't be reached at that moment, the stored token is gone all the same; the entry left in the Google account can be removed there.

## Changing the encryption key

Tokens stored with the old key can't be read with a new one. Everyone has to link again, and unlinking then can't revoke the old access at Google (it ends when linking again with the same account replaces it, or can be removed in the Google account). Keep the key with your backups: a restored database needs it.
