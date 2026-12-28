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

## Importing as a household

<Status milestone="cutover" />

When several people share projects in Todoist, each of them imports their own account. Shared projects come over shared, and only once.

- **The first person's import** creates each shared project as a list of theirs. Tasks that are theirs in Todoist are assigned to them.
- **The next person's import** finds the shared lists already there and doesn't create them again. It gives that person access to them, and adds their side to the tasks: label names a task doesn't have yet, themselves on a task that is theirs in Todoist and still has no assignee, and their own reminders.
- Their private projects come over as lists of their own, as for anyone.

So once everyone has imported, every shared list is there once, shared between the people it was shared between, with each task assigned as in Todoist.

### Finding people by email

On a server that sends email, the first import can go further and find the other people right away, by the email address of their Todoist account. Whoever is found gets the list shared with them, with write access, and the tasks that are theirs assigned to them, before they import anything.

It follows the same rule as when you share a list by hand: Cria finds someone by their address only if they allow it. The setting is in the classic app (**More → Classic app**, then **Settings → General**): **Allow other users to add me as a member to teams or projects when they search for my full email**.

This only finds accounts whose address the server itself confirmed: accounts with a password of Cria's own, on a server that sends email (`mailer.enabled`). An account that signs in through OpenID or a directory isn't found by email, and neither is anyone on a server without email: there an address doesn't say who someone is. Those people get their shared lists by importing their own account.

A few things to know:

- Nobody gets a notification for any of this.
- A reminder in Cria belongs to the task, and everyone who follows the task gets it. So the next person's reminders are only added to tasks that are theirs or nobody's.
- A task added to a shared project in Todoist after the first import isn't brought by the next one. Import one right after the other.
- Importing the same account twice still creates its private projects twice. Shared ones stay single.
- Access that an import gave is given once. If the list's owner takes it away again, importing again doesn't bring it back.
- If the shared part of an import fails, nothing of that import is saved, and it can be tried again.
- The server's log has one line for each import with what it did, in numbers: how many lists it shared, tasks it assigned, people it couldn't find and tasks it left out.

## Doing the big switch

<Status milestone="cutover" />

A clean switch works best:

1. Start from a fresh Cria database, so nothing old gets mixed in.
2. Import from Todoist, right before you switch. With more than one person, see [Importing as a household](#importing-as-a-household).
3. Set up your stores' department orders. See [Grocery lists](/guide/grocery-lists).
4. Move any integrations, like [Home Assistant](/self-hosting/home-assistant), over to Cria.
5. Turn off Todoist's reminders, and its integrations elsewhere, so nobody gets things twice.

Repeating tasks come over with Todoist's simpler patterns. Check any tricky ones after the import and give them a [repeat rule](/guide/repeating-tasks).
