# Lists, groups and sorting

## Lists and groups

<Status />

Every task lives in a list. A group is a collection of lists: it holds lists, and no tasks of its own. For example:

- **Planning**, a group: Trips, Projects, Someday
- **Work**, a list on its own
- **Grocery stores**, a group: one list per store
- **Christmas**, a group: Gifts, Cards, Baking

<Status milestone="frontend" />

Make a group with **New group**, below **New list**. Put a list into it from the group's menu (**New list in this group**), by choosing the group when you make or edit a list, or by moving a list there. A list is in one group or in none; a group isn't in another group.

A group is a heading in the sidebar. Select it to fold its lists away or open them again; the app remembers which groups are folded on that device.

To move a list, drag it: onto the upper or lower half of another list to put it before or after that one, onto the middle of a group to put it into the group. With a keyboard, open the list's menu (the three dots): it has **Move up**, **Move down**, **Move into** the group above, and **Move out of its group**.

The same menu edits a list's name, colour and group, archives it, and deletes it. Deleting says what goes with it. It all goes to the trash for 30 days, and **Undo** brings it straight back. Archived lists are on the **Lists** screen under **Show archived lists**.

In the stock app, and for CalDAV clients, a group is a project with projects inside it. The server keeps tasks out of it wherever they come from. That is the one rule the server keeps: the stock app can still put a project inside any other, and Cria shows what it finds.

### Lists inside lists, from before

Until 0.3 a group was a list with lists inside it. When you upgrade, each of those that has no tasks of its own becomes a group. One that does have tasks, even only in the trash, stays a list with its lists shown under it. To make a group of it, move its tasks to a list and choose **Make it a group** from its menu.

The Inbox isn't among the lists: it is the first entry of the navigation.

## Inbox, Today and Upcoming

<Status milestone="frontend" />

Three screens in the new app show tasks without you picking a list:

- **Inbox** is the list a task goes to when you don't name another.
- **Today** has what is due today in every list, and above it what is overdue, the longest overdue first.
- **Upcoming** has what is due after today, under a heading for each day.

"Today" is today where you are: the time zone of your account. A task with a time shows that time in your time zone. A task without one is due on its day wherever you read it, and shows no time.

Today and Upcoming show your own tasks: the ones assigned to you, and the ones assigned to nobody. A task in a shared list that is assigned to someone else alone stays out of them, and is still in its list.

On Today, the line at the top adds a task that is due today, to your inbox.

## Checking tasks off

<Status milestone="frontend" />

Tap a task's circle to check it off. A message confirms it, with **Undo**. A repeating task isn't finished by this: it moves on to its next date, and the message says which. **Undo** puts it back.

Checked-off tasks leave the open ones. In a list, **Show completed** lists them below, the last finished first, and each can be reopened there. The app remembers the choice on that device.

Under its title, a task shows when it is due (in red when it is late), and small marks for what it has: a repeat, subtasks, notes, comments, attachments, labels and the people it is assigned to. The colour of its circle is its priority.

A task's [subtasks](/guide/subtasks) show indented under it.

## Sorting

<Status milestone="frontend" />

Every list has a sort picker, and each list remembers its own choice on that device:

- **Manual**: your own order. Drag a task, or move to its handle (the six dots) with the keyboard and press the up or down arrow key.
- **A to Z**
- **Due date**: tasks without a date come last
- **Priority**

A fifth order, **Department**, comes with grocery lists: the department order you saved for that store (see [Grocery lists](/guide/grocery-lists)).
