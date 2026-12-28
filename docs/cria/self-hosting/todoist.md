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

Until someone has imported their own account, they can't see the shared lists, and the tasks that are theirs have no assignee. Cria doesn't find people by the email address of their Todoist account: an address on a Cria account isn't always one the server confirmed, so it doesn't say for certain who someone is. Signing in to Todoist does.

A few things to know:

- Nobody gets a notification for any of this.
- A reminder in Cria belongs to the task, and everyone who follows the task gets it. So the next person's reminders are only added to tasks that are theirs or nobody's.
- Import one right after the other, and within 30 days. The first import remembers who each project was shared with in Todoist, and that is what lets the next person in. After 30 days it is forgotten: sharing a list is then up to its owner, in Cria. It is also forgotten for a list as soon as someone's access to that list, or to a list above it, is taken away in Cria: a share of a person or a team is removed, a team that has the list is deleted or loses a member, or the list gets a new owner. Whoever does that has the list's sharing in hand, and no import lets anyone into it after.
- Someone who can't be let in gets the project as a list of their own instead, with everything in it, not shared with anyone. That happens to someone who joined the project in Todoist after the first import, whose invitation there was still open, who comes after the 30 days, whom the list's owner has meanwhile given read-only access in Cria, or when the list has a list under it in Cria that Todoist doesn't share with them as well, or one in the trash: access to a list is access to all under it.
- A task added to a shared project in Todoist after the first import isn't brought by the next one.
- Importing the same account twice still creates its private projects twice. Shared ones stay single.
- An archived shared list is shared with the next person too, so that they see it in the archive. Nothing is added to its tasks.
- Access that an import gave is given once. If the list's owner takes it away again, importing again doesn't bring it back.
- If the shared part of an import fails, nothing of that import is saved, and it can be tried again. That is also what happens when two people import at the same moment: one of the imports fails, and works when tried again.
- The server's log has one line for each import with what it did, in numbers, and one for each list someone was let into, with the ids of the list and the people. Being let into a list, and each task assigned, also goes to the audit log and to webhooks, like a share or an assignment made by hand. Nobody gets a notification for them. The share is recorded as given by the person whose import brought the list. A webhook for an assignment an import made has `cria_quiet: true` in its payload, to tell it from one made by hand.

## Doing the big switch

<Status milestone="cutover" />

A clean switch works best:

1. Start from a fresh Cria database, so nothing old gets mixed in.
2. Import from Todoist, right before you switch. With more than one person, see [Importing as a household](#importing-as-a-household).
3. Set up your stores' department orders. See [Grocery lists](/guide/grocery-lists).
4. Move any integrations, like [Home Assistant](/self-hosting/home-assistant), over to Cria.
5. Turn off Todoist's reminders, and its integrations elsewhere, so nobody gets things twice.

Repeating tasks come over with Todoist's simpler patterns. Check any tricky ones after the import and give them a [repeat rule](/guide/repeating-tasks).
