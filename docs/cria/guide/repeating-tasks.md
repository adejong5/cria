# Repeating tasks

<Status milestone="frontend" />

A task with a due date can repeat. When you check off a repeating task, it moves to its next date instead of disappearing, and the message that confirms it says which date that is.

## Setting a repeat

You can type a repeat when you add a task ("Pay rent every 17th"): see [Adding tasks](/guide/adding-tasks#repeats). To set or change one later, open the task and use **Repeat**, under the due date. The choices are named for the day the task is due. For a task due on Friday 18 December:

- Every day
- Every weekday
- Every Friday
- Every month on the 18th
- Every month on the third Friday
- Every year on 18 Dec

Choosing one saves it. Under the field, Cria says the repeat in words, like "Every other Friday".

A task needs a due date before it can repeat. The time of day always comes from the due date.

Each choice keeps its day: a task that repeats every Friday, or every year on 18 Dec, goes back to that day after you move its due date by hand.

A task due on the last day of a month is offered "Every month on the last day". A repeat on the 29th, 30th or 31st skips the months that have no such day, and Cria says so under the field. In the same way, a task due on 29 February is offered "Every year on the last day of Feb".

## A repeat of your own

Choose **Custom…** for anything else:

- **Every** so many days, weeks, months or years.
- For weeks, the days of the week.
- For months, the date or the weekday ("the third Friday").
- **Ends**: never, on a day, or after a number of times.

The form says the rule in words as you fill it in. Press **Set** to save it.

## Counting from the day you finish

Tick **Count from the day I finish it** for tasks like "water the plants every 5 days". The next date is then counted from the day you check the task off, not from the date it was due.

Without the tick, the next date is the next one the rule gives after the old due date. Dates you missed while the task was overdue are skipped.

## When a repeat has no next date

A rule can stop fitting the task. For example, the due date was moved to a day the rule never lands on. Completing the task would then end the repeat.

Cria warns you before that happens. The repeat mark on the task's row turns red, and the task's panel says that the rule gives no next date. Change the rule or the due date to fix it.

A repeat that has simply run out, because it reached its last day or its number of times, shows no warning. The task is completed like any other.

## Repeats made elsewhere

Calendar apps can save rules that Cria's form can't show, like "the last weekday of every month". Cria shows such a rule as it is written and leaves it alone. It is replaced only when you choose another repeat.

A repeat set in the classic app ("every 3 days") is shown too. Choose a repeat in Cria to replace it. Until then it keeps working as it is.

Repeat rules pass through to Home Assistant and other calendar apps that read Cria's CalDAV feed.

## Not yet

You can't type a repeat in plain words yet, like "every other Friday" in the add bar. Set the repeat on the task.
