# Moving from Todoist

<Status />

Cria can import everything from Todoist: projects, tasks and subtasks, labels, due dates and repeats, reminders, priorities, comments and done tasks.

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

Your lists come where they were in Todoist: at the top, or under the list they were under there, in Todoist's order, after the lists you have. An archived project comes archived. A shared list is always at the top, and so is a list that was under a shared one: in Cria, whoever can see a list can see the lists under it, and Todoist shares each project by itself.

Your Todoist Inbox becomes your inbox in Cria, with everything in it. The inbox you had is deleted if it was empty: no task in it, none of it in the trash, no list under it, no webhook or store departments on it, and not shared. If it has something in it, it stays your inbox, and Todoist's comes as a list called Inbox beside your other lists.

An account is imported once. A second import of the same Todoist account, by you or by anyone else, ends without bringing anything, because every list would come a second time. To import it again all the same (after deleting what the first import brought, say), whoever runs Cria sets `cria.todoist.again` for that import. See [configuration](../config.md). Cria knows this of imports made with a version that has this rule: an account imported with an older version is not refused.

## What comes over

<Status milestone="cutover" />

- **Due dates.** A task due on a day is due all day in Cria; a task due at a time is due at that time. Todoist keeps most times without a time zone, as the time on your clock: Cria reads them in the time zone of your Todoist account (the server's, should Todoist name none). That zone is kept with each task, where everyone who can see the task sees it.
- **Repeats.** Todoist keeps a repeat as the words you typed. Cria reads the English ones it has a [repeat rule](/guide/repeating-tasks) for: every day, week, month, quarter or year, and every so many of them; weekdays; named days ("every Monday and Thursday", "every other Tuesday"); days of the month ("every 17th", "every 1st and 15th", "every last day"); a weekday of the month ("every 3rd Friday"); and a date in the year ("every 27 January"). "Every!" and "after 3 days" repeat from when the task was done.
- **Repeats Cria can't read.** A repeat by the hour, by workdays ("every 3 workdays"), with an end ("until 1 May", "for 3 weeks"), with two times of day, or in another language than English comes over as a task that is due once. Its notes then end with a line that starts "Repeated in Todoist:" and gives the words, so searching for that finds every one of them. Give each a repeat rule by hand.
- **Done tasks.** Every task that was finished in Todoist comes over done, however long ago, with the time it was finished. In a shared project that is everyone's: whoever imports first brings the finished tasks of all of you. A task that is open in Todoist comes over open, also when it was done before: a repeating task that you have done every week, or one you checked off and opened again. Their comments come over too. A finished task that Todoist lists only in your own history, in a shared project that someone imported before you, is added to that list by your import. An account with years of finished tasks takes longer to import, and counts against the importer's limit of items (`migration.maxitems`, 100,000 unless set). Todoist allows only so many requests in a quarter of an hour: an import that reaches that waits as long as Todoist asks and goes on, so a large account can take an hour or more. It gives up after half an hour of waiting in all, unless the server lets imports wait longer (`cria.todoist.wait`, in minutes, see [configuration](../config.md)): set that before the import of an account with thousands of finished tasks. The server runs one import at a time, so others wait meanwhile. If Todoist fails a request, nothing of the import is saved, and it can be tried again.
- **Reminders.** A reminder at a moment of its own stays at that moment. A reminder so long before the task stays that, and moves with the task when its due date does. A reminder at a place doesn't come over.
- **Comments.** A task's comments come over as comments, with the time each was written, those of a finished task too. They are all yours in Cria, since you are who imports: one that someone else wrote in Todoist starts with a line saying who. A file on a comment is attached to the task. Webhooks and the audit log hear of each imported task, not of each of its comments.
- **Calendar events.** If you have [linked your Google account](/guide/calendar), each task that is due at a time and isn't done gets its calendar event, as when you add one by hand.

The server's log has a line for each import with how many of each it read, and how many repeats and reminders it had nothing for.

## Importing as a household

<Status milestone="cutover" />

When several people share projects in Todoist, each of them imports their own account. Shared projects come over shared, and only once.

- **The first person's import** creates each shared project as a list of theirs. Tasks that are theirs in Todoist are assigned to them.
- **The next person's import** finds the shared lists already there and doesn't create them again. It gives that person access to them, and adds their side to the tasks: label names a task doesn't have yet, themselves on a task that is theirs in Todoist and still has no assignee, and their own reminders. And it adds the tasks that no import brought yet: one added in Todoist since the first import, and the finished ones that Todoist tells only the person who finished them. Those come as the person's own tasks do, with their labels, dates, reminders, subtasks and comments, created by that person. A file attached to one of their comments is not brought, nor is the section it was in.
- Their private projects come over as lists of their own, as for anyone.

So once everyone has imported, every shared list is there once, shared between the people it was shared between, with each task assigned as in Todoist.

Until someone has imported their own account, they can't see the shared lists, and the tasks that are theirs have no assignee. Cria doesn't find people by the email address of their Todoist account: an address on a Cria account isn't always one the server confirmed, so it doesn't say for certain who someone is. Signing in to Todoist does.

A few things to know:

- Nobody gets a notification for any of this.
- A reminder in Cria belongs to the task, and everyone who follows the task gets it. So the next person's reminders are only added to tasks that are theirs or nobody's.
- Import one right after the other, and within 30 days. The first import remembers who each project was shared with in Todoist, and that is what lets the next person in. After 30 days it is forgotten: sharing a list is then up to its owner, in Cria. It is also forgotten for a list as soon as someone's access to that list, or to a list above it, is taken away in Cria: a share of a person or a team is removed, a team that has the list is deleted or loses a member, or the list gets a new owner. Whoever does that has the list's sharing in hand, and no import lets anyone into it after.
- Someone who can't be let in gets the project as a list of their own instead, with everything in it, not shared with anyone. That happens to someone who joined the project in Todoist after the first import, whose invitation there was still open, who comes after the 30 days, whom the list's owner has meanwhile given read-only access in Cria, or when the list has a list under it in Cria that Todoist doesn't share with them as well, or one in the trash: access to a list is access to all under it.
- A task that an import brought, and that was moved to another list in Cria since or is in the trash, is not brought again by the next person's import. One that was deleted for good is: Cria no longer knows it was here.
- A subtask that the next person's import adds is linked to its parent only if that import adds the parent too. A subtask from another project comes with the parent that import adds, into the parent's list.
- A shared list comes at the top of the first person's lists, wherever it was in Todoist. The next person sees it among the lists shared with them. A list that was under a shared one comes at the top as well, with what was under it still under it.
- An archived shared list is shared with the next person too, so that they see it in the archive. Nothing is added to it: an archived list takes no changes. The tasks of it that no import brought yet come as an archived list of the next person's own, with the same name, so that they are not lost.
- Access that an import gave is given once. If the list's owner takes it away again, importing again doesn't bring it back.
- If the shared part of an import fails, nothing of that import is saved, and it can be tried again. That is also what happens when two people import at the same moment: one of the imports fails, and works when tried again.
- The server's log has one line for each import with what it did, in numbers, and one for each list someone was let into, with the ids of the list and the people. Being let into a list, and each task assigned, also goes to the audit log and to webhooks, like a share or an assignment made by hand. Nobody gets a notification for them, nor for a task the next person's import adds to a list. The share is recorded as given by the person whose import brought the list. A webhook for an assignment an import made, or for a task it added to a list that was there, has `cria_quiet: true` in its payload, to tell it from one made by hand.

## Doing the big switch

<Status milestone="cutover" />

A clean switch works best:

1. Start from a fresh Cria database, so nothing old gets mixed in.
2. Import from Todoist, right before you switch. With more than one person, see [Importing as a household](#importing-as-a-household).
3. Set up your stores' department orders. See [Grocery lists](/guide/grocery-lists).
4. Move any integrations, like [Home Assistant](/self-hosting/home-assistant), over to Cria.
5. Turn off Todoist's reminders, and its integrations elsewhere, so nobody gets things twice.

After the import, search for "Repeated in Todoist" to find the repeating tasks whose repeat Cria couldn't read, and give each a [repeat rule](/guide/repeating-tasks). See [What comes over](#what-comes-over).
