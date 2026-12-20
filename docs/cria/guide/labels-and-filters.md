# Labels and filters

<Status milestone="frontend" />

A label marks tasks that belong together, in whatever list they are. A filter shows the tasks that match what you ask, from every list.

## Labels

**Labels**, at the bottom of the sidebar (on a phone, under **More**), lists every label you can put on a task.

- **New label** makes one, with a name and a colour.
- The **⋯** menu beside a label renames it, changes its colour, or deletes it.
- Selecting a label shows its open tasks, from every list.

You put a label on a task from the [task's details](./task-details), or by typing it while [adding a task](./adding-tasks).

A label someone else made, which you see on a task they share with you, says whose it is. You can put it on tasks, but only its maker can change or delete it.

### Deleting a label

Deleting a label takes it off every task that has it. Before it does, Cria says how many tasks that is, finished ones included. The tasks themselves stay. A deleted label can't be brought back.

## Filtering the list you are looking at

**Filter**, above a list's tasks, narrows the list for now:

| By | Shows |
| --- | --- |
| Labels | Tasks with any of the labels you tick |
| Assigned to | Tasks given to that person |
| Priority | P1, P2, P3, or P4 (no priority) |
| Due | Overdue, today, or the next 7 days |

Everything you set must hold at once. The button says how many you have set. **Clear** shows the whole list again.

Nothing is kept: when you leave the list, the filter is gone. While a list is filtered you can't drag tasks into another order, because a task's place is among all of the list's tasks, not only the ones shown.

## Saved filters

A saved filter has a name and shows under **Filters** in the sidebar, below your lists (on a phone, on the **Lists** screen). It opens like a list and shows the matching tasks from every list, each with its list's name.

There are two ways to make one:

- Filter a list, then choose **Save as a filter…**. The new filter shows that list's open tasks that match. A day you chose ("today", "next 7 days") is counted from the day you look, not the day you saved.
- **New filter**, under Filters, where you write what it shows yourself.

The **⋯** menu on a filter's screen changes or deletes it. Deleting a filter doesn't touch its tasks.

Every account starts with one filter, **My Open Tasks**: the open tasks assigned to you.

### What a filter asks

A filter is written in the same words as in the classic app, so a filter made in either app works in both and shows the same tasks. A few examples:

| Filter | Shows |
| --- | --- |
| `done = false && priority >= 3` | Open tasks of priority P1 or P2 |
| `done = false && due_date < now/d+7d` | Open tasks due within a week, overdue ones too |
| `done = false && labels in 4,7` | Open tasks with label 4 or label 7 |
| `done = false && assignees in sam` | Open tasks given to the person whose username is `sam` |
| `project = 12 && done = false` | The open tasks of list 12 |

Join conditions with `&&` (both) or `||` (either). A label and a list are named by their numbers, which are in their addresses: `/labels/7`, `/lists/12`. If the server can't read what you wrote, it says which word, and nothing is saved.

A filter shows finished tasks too unless it says `done = false`.

A filter's order, and anything else set for it in the classic app, is kept when you change it here.

## Not here yet

Cria can't yet filter for tasks with no due date, or sort a saved filter. Both can be set up in the classic app, and the filter then shows the same in Cria.
