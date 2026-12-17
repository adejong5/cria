# Calendar and Google

<Status milestone="backend" />

Link your Google account once, and Cria can show your calendars and put timed tasks on them.

## The week view

<Status milestone="frontend" />

Pick which of your Google calendars to show, including ones others have shared with you. Cria lays them out in a week, with what's due on the selected day in a list beside it.

## Timed tasks become events

When a task has a due date *and* a time, Cria creates a Google Calendar event for it:

- The event goes on the calendar of whoever created the task.
- Everyone assigned to the task who has linked a Google account is invited, by that account's address. Whoever created the task then sees that address on the event.
- The event starts at the due time and ends at the task's end time, or 30 minutes later if there isn't one.
- Change the task's title, time, assignees or notes, and the event follows.
- Remove the time, or delete the task, and the event goes away.
- Check the task off and the event stays as a record, marked with a ✓.

Tasks with just a date, and no time, stay off the calendar.

For now this only goes one way: moving the event in Google doesn't move the task.

## Finding a time

<Status milestone="ai" />

Not sure when to fit something in? Ask Cria to find a time. It checks everyone's free and busy times and the tasks already planned, then suggests two or three good slots and says why. See [Voice and AI](/guide/voice-and-ai).

## Setting it up

Whoever runs Cria needs a Google Cloud OAuth client first. See [Google Calendar setup](/self-hosting/google-calendar).
