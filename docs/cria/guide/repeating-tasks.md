# Repeating tasks

## What works today

<Status />

A task can repeat:

- **every so often**: every day, every 3 days, every 2 weeks
- **every month** on the same date
- **from when you finish it**: "water the plants 5 days after I last did it"

When you check off a repeating task, it jumps to its next date instead of disappearing.

## Repeat rules

<Status milestone="backend" />

Cria is adding full repeat rules, the same kind calendars use (RRULE). That covers the patterns people actually need:

- every weekday
- Mondays and Thursdays
- the second Tuesday of every month
- the last day of the month
- every year on March 3

You'll be able to say or type these in plain words, like "every other Friday", and Cria turns them into a rule. Old repeating tasks keep working as they are.

Repeat rules also pass through cleanly to Home Assistant and other calendar apps that read Cria's CalDAV feed.
