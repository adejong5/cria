# Calendar and Google

<Status />

Link your Google account once, and Cria can show your calendars and put timed tasks on them.

## Linking your Google account

Open **Settings** (in the sidebar, or under **More** on a phone), then **Google Calendar**, and choose **Link a Google account**. Google asks what Cria may do; leave both calendar permissions ticked. You come back to the same page, which says how it went. Linking has to finish within 10 minutes, in the browser you started it in.

In the Android app, **Link a Google account** opens the same page of your server in a browser on top of the app. Sign in there if it asks, link the account on that page, and choose **Back to the app** when it says your account is linked.

The page says what linking does before you do it:

- Cria reads the events of the calendars you choose to show.
- Your tasks with a time get events in your own Google calendar.
- When a task with a time is assigned to you, you are invited to its event by the address of your linked Google account. Whoever made the task and the event's other guests then see that address.

If Google stops accepting the link, for example because you removed Cria's access in your Google account, the page and the calendar say so. Choose **Link again**. **Unlink…** ends Cria's access at Google and forgets your choice of calendars. Events already in your Google calendar stay there.

## The week view

Under **Calendars to show**, tick the calendars you want, including ones others have shared with you. To begin with, your own calendar is the one shown.

**Calendar** lays them out in a week:

- Events are at their times in your time zone. All-day events are in a row on top, on the day their date says wherever you are.
- Your tasks with a time are among the events. Tasks due on the chosen day without a time are in the list beside the week, where you can check them off or add one for that day.
- Choose a day to see what's due on it. The arrows move a week; **Today** comes back.
- An event opens in Google Calendar. An event that was made for a task opens the task.
- On a narrow screen the chosen day has the only column.

A calendar that can't be read is named above the week, and the others still show. A change made at Google can take a minute to show.

Without a linked account the calendar shows your tasks alone, and offers to link.

## Planning a task

The **Planning tray** on the calendar page has your open tasks without a date, from every list. Items in a list with store departments are left out.

1. Drag a task from the tray onto a time in the week. A dashed box shows where it would start, in steps of 15 minutes. You can also choose **Plan** beside the task, which works on a phone and with a keyboard.
2. Check the day, start, duration and end. A new duration moves the end, and a new end changes the duration. The duration starts at 30 minutes, or at Cria's guess of how long the task takes where the server [makes such guesses](/guide/voice-and-ai#how-long-tasks-take). The dialog says when it is a guess, and the duration you pick is the one that is saved.
3. Choose **Save**. The task gets that time and leaves the tray. **Undo** puts it back.

To move a task that has a time, drag it to another time in the week. It moves at once and lasts as long as before, or 30 minutes if it had no end. **Undo** puts it back. Only tasks can be dragged, not other calendar events.

Tasks due on the chosen day without a time can be planned the same way. With a linked Google account, a planned task becomes an event, as described next.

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

Not sure when to fit something in? Ask Cria to find a time. It checks everyone's free and busy times and the tasks already planned, then suggests up to three times and says why. See [Voice and AI](/guide/voice-and-ai).

## Setting it up

Whoever runs Cria needs a Google Cloud OAuth client first. See [Google Calendar setup](/self-hosting/google-calendar).
