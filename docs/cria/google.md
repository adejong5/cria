# Google Calendar setup

<Status milestone="backend" />

Cria needs its own Google Cloud OAuth client to read calendars and create events. You set this up once, then each person links their own Google account.

Once it is set up, people link their account on the app's **Google Calendar** page, choose there which calendars to show, and see them in the week view. See [Calendar and Google](/guide/calendar).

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

Linking also means being invited to events: when a task with a time is assigned to someone with a linked account, they are invited to its event by that account's address. The address is then visible to the task's creator, to the event's other guests and to whoever can see the creator's calendar. There is no setting for it; someone who doesn't want that doesn't link.

Put plainly: anyone who can write to a project you are a member of can create a task with a time and assign it to you, and will then see the address of your linked Google account as a guest of the event in their own calendar. That address may be a different one from your Cria login's, which Cria otherwise doesn't show to other users. You are not asked for each task.

To begin with, the account's own calendar is the one shown. Calendars others shared with the account are in the list to choose from.

## When linking works and the calendars don't load

The account links, and then the **Google Calendar** page says that Google refuses this server's requests. The server's log has lines like:

```text
[Cria Google] Reading the calendar list for user 1: status 403 (accessNotConfigured)
```

The Google Calendar API is not enabled in the project the OAuth client belongs to. Linking doesn't need it, so this is where it first shows. Enable it (step 1 above), wait a minute or two, and reload the page. Nobody has to link again.

For any other refusal, the name in brackets is Google's reason for it, as in [its list of Calendar API errors](https://developers.google.com/workspace/calendar/api/guides/errors).

## Events for tasks with a time

A task whose due date has a time gets an event in the Google calendar of the person who created the task, once they have linked their account. It needs no setting.

- **When:** the event starts at the due date. It ends at the task's end date, or 30 minutes later without one.
- **Who:** the task's other assignees are invited, by the address of their own linked Google account. Assignees without a linked account are not invited. Guests added in Google stay.
- **What:** the task's title, its description as plain text, and a link back to the task.
- **Done:** the event stays, with a ✓ before its title. Each occurrence of a repeating task gets its own event.
- **Gone:** the event is deleted when the task is deleted, or loses its time or due date.

It goes one way. Moving or editing the event in Google changes nothing in Cria, and the task's next change writes over it.

Anyone who may edit the task changes the event with it, in the creator's calendar. Whoever can see that calendar at Google sees the task's title and description there. A creator who can no longer read the task (they left its project, or it moved to one they can't see) gets nothing more of it: at the task's next change the event is deleted.

The server writes to Google after the task is saved, so Google being slow or down never holds up a save. A write that fails is tried again, at growing intervals, for about a day, and at the task's next change. `GET /tasks/{task}/calendar-event` says how a task's event stands.

When the creator links later, their open tasks that are due from then on get events, within a minute. When they unlink, events already made stay in Google as they are, and nothing more is written until they link again.

## What is stored

- The account's email address and Google's id for it.
- A refresh token, which lets Cria act for the account until it is unlinked. It is encrypted with your key (AES-256-GCM) before it is stored, and never leaves the server. A database dump alone can't use it.
- Which calendars to show.
- For each task with an event: Google's id of the event, and a keyed hash of each address Cria invited to it (enough to take that guest off again, not the address itself).

Calendar contents are not stored. Events are read from Google when the week view asks for them, and kept in the server's memory for up to a minute.

## Unlinking, and links that end

Unlinking removes the account's address, token and calendar choice, and revokes Cria's access at Google. The ids of the person's own tasks' events stay, so that linking again finds them. Other people's events that invited the account's address drop it as a guest; where an event's owner has no working link, that happens once they link again.

A link also ends when the person removes Cria under *Third-party apps* in their Google account. Cria notices at its next call to Google and asks for the account to be linked again.

When a Cria user is deleted, their link is removed with them and revoked at Google. If Google can't be reached at that moment, the stored token is gone all the same; the entry left in the Google account can be removed there.

## Changing the encryption key

Tokens stored with the old key can't be read with a new one. Everyone has to link again, and unlinking then can't revoke the old access at Google (it ends when linking again with the same account replaces it, or can be removed in the Google account). Keep the key with your backups: a restored database needs it.
