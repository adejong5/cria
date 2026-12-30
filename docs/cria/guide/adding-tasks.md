# Adding tasks

<Status />

Type a task the way you'd say it, and Cria picks out the details as you type. What it understood shows as chips below the line, so you can see it before you save.

```text
Pick up the dry cleaning tomorrow at 5pm @errands #House !2
```

That makes a task called "Pick up the dry cleaning", due tomorrow at 5 PM, labelled *errands*, in the House list, with high priority.

Press **Q** on any screen to add a task, or tap the round **+** button on a phone. The task goes to the list you're looking at, or to your inbox, unless the line names another list. The bar stays open, so you can add several in a row. The line at the top of a list, your inbox and Today reads the same way.

## When Cria gets it wrong

Each chip has a small **×**. Tap it and that part goes back to being plain words in the title. So "Read Tomorrow Never Dies" can keep its "tomorrow".

Two more ways to keep words as they are:

- Put the whole line in quotes: `"Call 9/11 memorial tomorrow"` is saved exactly as typed.
- A list or a person that Cria doesn't know stays in the title. `Fix issue #42` is safe unless you have a list called 42.

A label that doesn't exist yet is made when you save. Its chip says *new label*, so a typo is easy to spot.

## Dates

Words like these set the due date:

- `today`, `tomorrow`, `next week`, `this weekend`, `end of month`
- weekdays: `monday`, `next friday`
- `in 3 days`, `in 2 weeks`
- a date: `jan 17`, `17/01`, `2027-01-17`
- a time: `at 5pm`, `at 17:00`, `tonight`, `in 2 hours`

A date with a time makes a task that is due at that time. A date alone makes a task that is due on that day, with no time.

"Today" and "tomorrow" count from the clock of the device you're typing on. The date and time you type are then read in your account's time zone.

## Lists, labels, people and priority

There are two sets of shortcuts. Cria starts with Todoist's. To change that, choose another under **Shortcuts when adding a task** in [Settings](/guide/settings), or **None** there to have every line taken as a plain title. The classic app reads the same setting, so both apps use the set you chose.

Until you choose, the two apps differ: the classic app reads Vikunja style, and Cria reads Todoist style.

| What | Vikunja style | Todoist style |
| --- | --- | --- |
| Label | `*errands` | `@errands` |
| List | `+House` | `#House` |
| Assignee | `@name` | `+name` |
| Priority | `!1` to `!4` | `!1` to `!4` |

A name of several words goes in quotes: `#"Grocery run"`. An assignee is written by username, and has to be someone the list is shared with.

The number after `!` is the priority as Cria shows it: `!1` is P1, the most urgent, `!2` is P2, `!3` is P3, and `!4` is P4, no priority.

::: warning The classic app counts the other way
In the classic app's quick add, `!1` is the lowest priority and `!5` the highest.
:::

## Repeats

Words that start with `every` make the task repeat:

| You type | The task repeats |
| --- | --- |
| `every day`, `daily` | Every day |
| `every weekday` | Monday to Friday |
| `every week`, `every 2 weeks`, `every other month`, `yearly` | That often, on the day it is due |
| `every monday`, `every mon and thu` | On those days of the week |
| `every other friday` | Every second Friday |
| `every 17th` | Every month on the 17th |
| `every last day` | Every month on its last day |
| `every 3rd friday`, `every last thursday` | Every month on that weekday |
| `every 3 march`, `every mar 3` | Every year on that date |

A task that repeats is always due. Without a date, it is first due on the rule's first day from today: "every 17th" is due on the next 17th. With a date, it counts from that date: `every monday starting jan 1` is first due on the first Monday from 1 January. A time (`every weekday at 9am`) is kept.

The repeat shows as a chip of its own, next to the date. Take the chip away and the words stay in the title. Repeats that end, and ones counted from the day you finish the task, are set on the task itself: see [Repeating tasks](/guide/repeating-tasks).

## Priorities

The new app shows priorities the Todoist way:

- <span class="cria-priority p1"></span>**P1**: urgent
- <span class="cria-priority p2"></span>**P2**: high
- <span class="cria-priority p3"></span>**P3**: medium
- <span class="cria-priority p4"></span>**P4**: no priority

## Whole sentences

On a server with a language model, an **AI** button shows beside **Add**. It reads a whole sentence, with a repeat, reminders and who the task is for, and shows you what it read before anything is saved. See [Voice and AI](/guide/voice-and-ai).

On a server with speech-to-text there is a mic in the box: tap it and say the task instead of typing it.

On a phone, and beside the calendar, **AI** and **Add** show below the box once there is something in it.
