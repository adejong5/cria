# What Cria is

Cria is a to-do app for you and the people you live with. Each person has their own lists for chores, errands, groceries, plans and work, and can share any of them with someone else.

It runs on your own server, and its AI features use a model on your own network, so nothing about your tasks goes to an outside AI service.

## What makes it different

- **Talk to it.** Say a task out loud and Cria works out the due date, repeat, reminders and who it's for. Then you check it and tap to save.
- **Ask it things.** "What did we finish last week?" or "What's overdue in House?"
- **Let it find a time.** Cria looks at your shared Google calendars and your other tasks, then suggests a couple of good slots.
- **Groceries in store order.** You save the order of each store's departments, and Cria remembers which department each item belongs to.
- **One thing at a time.** Each screen has one obvious thing to do, and extra fields stay tucked away until you open a task.

## Cria and Vikunja

Cria is built on [Vikunja](https://vikunja.io), an open source task app with a Go backend. Cria keeps Vikunja's backend, data and API, and adds:

- a new web app in the style of Todoist
- AI endpoints that talk to [Ollama](https://ollama.com)
- voice input through [Whisper](https://github.com/SYSTRAN/faster-whisper)
- repeating rules, push notifications and Google Calendar events
- an Android app (planned, see the [roadmap](/getting-started/roadmap))

The code still says "vikunja" in most places. That's on purpose: it keeps Cria easy to update when Vikunja releases something new. See [Keeping up with Vikunja](/development/upstream).

## Where things stand

Cria is being built in stages. Most pages in these docs start with a small tag:

<Status />

means you can use it today.

<Status milestone="android" />

means it's on the way, and names the [roadmap](/getting-started/roadmap) stage it arrives in.
