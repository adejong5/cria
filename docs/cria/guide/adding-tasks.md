# Adding tasks

<Status />

Type a task the way you'd say it, and Cria picks out the details as you type. Recognised bits light up as chips, so you can see what it understood before you save.

```text
Pick up the dry cleaning tomorrow at 5pm *errands +House !3
```

That makes a task called "Pick up the dry cleaning", due tomorrow at 5 PM, labelled *errands*, in the House list, with high priority.

## Dates

Words like these set the due date:

- `today`, `tomorrow`, `next week`, `this weekend`, `end of month`
- weekdays: `monday`, `next friday`
- `in 3 days`, `in 2 weeks`
- a date: `jan 17`, `17/01`, `2027-01-17`
- a time: `at 5pm`, `at 17:00`

## Lists, labels, people and priority

There are two sets of shortcuts. Pick the one you like in your settings.

| What | Vikunja style | Todoist style |
| --- | --- | --- |
| Label | `*errands` | `@errands` |
| List | `+House` | `#House` |
| Assignee | `@name` | `+name` |
| Priority | `!1` to `!5` | `!1` to `!5` |

Coming from Todoist? Switch to Todoist style for the label, list and assignee shortcuts you already know.

::: warning Priority numbers run the other way
In quick add, `!1` is the lowest priority and `!5` the highest. That's the opposite of Todoist, where P1 is the most urgent.
:::

## Priorities

<Status milestone="frontend" />

The new app shows priorities the Todoist way:

- <span class="cria-priority p1"></span>**P1**: urgent
- <span class="cria-priority p2"></span>**P2**: high
- <span class="cria-priority p3"></span>**P3**: medium
- <span class="cria-priority p4"></span>**P4**: no priority

## Saying it instead

Tap the mic to say a task instead of typing it. See [Voice and AI](/guide/voice-and-ai).
