# A task's details

<Status milestone="frontend" />

Click or tap a task's title to open it. On a wide screen the task opens in a panel beside the list, and the list stays usable. On a phone it fills the screen. Close it with the ✕, the Escape key, or your browser's Back.

A task has an address of its own, like `/tasks/12`. Links in emails and notifications open the task this way.

## Changes save by themselves

There is no Save button. Each field saves as soon as you change it:

- the **title** when you leave it or press Enter
- the **notes** a moment after you stop typing, and when you close the task
- everything else when you choose it

Only the field you changed is sent. If someone else changed another part of the same task in the meantime, their change stays.

If a change can't be saved, Cria says so and shows the task as the server has it.

## What you can change

- **Title** and the checkbox that completes the task.
- **Notes**, with bold, italics, lists and checklists.
- **Due** date. Leave the time empty for a task that is due on a day. Fill it in for a task with a time.
- **Subtasks**. See [Subtasks](/guide/subtasks).
- **Repeat**. See [Repeating tasks](/guide/repeating-tasks).
- **List**. Choosing another list moves the task there.
- **Priority**, P1 to P4.
- **Labels**. Open **Add a label**, tick the ones you want, or type a new name and press Enter to create it.
- **Assigned to**. You can assign anyone the task's list is shared with.
- **Reminders**. See [Due dates and reminders](/guide/dates-and-reminders).

Under **Start, end and time zone** are the fields most tasks don't need:

- **Starts** and **Ends**. For a task with a time, the end is also when its calendar event ends.
- **Time zone**. See below.

The **⋯** menu has **Duplicate** and **Delete**. A deleted task goes to the trash, and the message that confirms it has an **Undo**.

## Time zones

A task's dates are meant in one time zone. That is your own time zone unless you choose another. The date fields show the task's dates in that zone, so 9:00 there stays 9:00 there.

When a task's time zone isn't yours, Cria also says the time where you are, under the due date.

Changing the time zone keeps what the fields say. A task due at 17:30 in one zone becomes due at 17:30 in the other.

## Google Calendar

A task with a time can have an event in Google Calendar. Under the due date, the panel says whether the event is written, with a link to open it. The link is shown only to whoever made the task, because the event is in their calendar. See [Calendar and Google](/guide/calendar).

## Tasks you can only view

If a list is shared with you as **Can view**, its tasks open without any fields. You see what the task says, and nothing that changes it.

## Notes written in the classic app

The classic app's editor can do more than Cria's: tables, images, mentions of people, and links to other apps (like `obsidian:`). Cria shows such notes but doesn't let you edit them, because saving them from Cria would drop those parts. The panel links to the task in the classic app, where you can change them.

Images in notes are not loaded. Cria shows `[image]` in their place.

## Still in the classic app

Attachments are not in the panel yet. The panel links to the task in the classic app for those. [Comments](./comments) are at the end of the panel.
