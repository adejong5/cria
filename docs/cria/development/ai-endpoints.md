# AI endpoints

<Status milestone="ai" />

The AI features are endpoints in Cria's Go backend, on `/api/v2` like every Cria route. They run as the calling user, so Vikunja's permissions apply to everything the model sees. The exact paths are settled when Step 4 is built; this page describes the plan.

## Parse a task

Turns a sentence into a task preview. Nothing is saved.

- One Ollama chat call with `format` set to a JSON schema, thinking off and temperature 0.
- The prompt includes today's date, the user's time zone, the next 14 days with their weekday names, and the user's real lists, labels and people as enums, so the model picks from what exists.
- Output: title, notes, list, due date and time, the due-time flag, recurrence as an RRULE, reminders as relative offsets, assignees, priority and labels.
- Go code validates every field before it's returned.

## Ask about tasks

Answers a question using tool calls.

- Read-only tools: search tasks (date range, done, assignee, list, text, using Vikunja's filter syntax), get one task, and task stats.
- The answer links to the tasks it mentions.

## Suggest a time

Go code does the hard part, and the model only ranks.

1. Get free and busy times from the linked Google calendars.
2. Subtract tasks already planned in the window, and sleep and work hours.
3. Ask the model to rank two or three of the remaining slots using the task's details (length, priority, "needs daylight", "before Friday") and explain why.

Accepting a slot sets the task's time, which creates its [calendar event](/guide/calendar).

## Speech-to-text

Takes an audio clip, forwards it to the [speech-to-text server](/self-hosting/whisper) and returns the text, which the app then sends to the parser.

## Department tagging

For a grocery item, returns the remembered department if there is one. Only when there isn't does it ask the model to choose from that store's departments.
