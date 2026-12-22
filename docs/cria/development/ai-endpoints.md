# AI endpoints

<Status milestone="ai" />

The AI features are endpoints in Cria's Go backend, on `/api/v2` like every Cria route. They run as the calling user, so Vikunja's permissions apply to everything the model sees. The exact paths are settled when Step 4 is built; this page describes the plan.

## The model

`pkg/cria/ai` is the one way to the model: `ai.Chat` sends one question to Ollama's `/api/chat`, with a JSON schema for the answer or tools the model may call, thinking off and temperature 0. Questions go one at a time and wait their turn, within the time limit. A question says who asks (`Request.User`): one person's questions go one after another before they wait with everyone's, so one person has one place in the line however much they ask at once. A question that is still waiting is dropped when who asked leaves. Nothing that was asked or answered is logged.

`GET /api/v2/ai` says whether a model is set up and there (`enabled`, `ready`, `model`). Clients show the AI features only while `ready` is true.

Tests use `pkg/cria/ai/aitest`: `aitest.Start(t)` is a stand-in Ollama that answers what the test tells it to. A test whose name has `Live` in it and that begins with `aitest.Live(t)` runs against a real model when `CRIA_AI_LIVE_URL` and `CRIA_AI_LIVE_MODEL` are set, and is skipped otherwise; those tests are the set a model is judged by, and count what it got right with `aitest.NewScore`.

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

`GET /api/v2/projects/{project}/departments/suggest?title=…` returns the department the store remembers for the item's name, if there is one (`source: remembered`). Only when there isn't, the server has a model, and who asks can write to the list, does it ask the model (`source: model`). The item and the department titles are people's words: they go to the model as a JSON document in the user's turn, apart from the instructions, and the answer's schema is an enum of that store's department titles and the empty string, so the model can name no other. An answer that is anything else, and a model that doesn't answer, give no suggestion and no error.

The model answers one question at a time for the whole server, so a guess is kept small. It is asked as the user's own question, in their one place in the line. The model has half a minute for it. The same item of the same store asked about at once is one question, and its answer is kept in memory for ten minutes, for as long as the store's departments stay as they are. A guess that is still waiting its turn is dropped when who asked leaves; one the model was asked is finished, for the next who asks.

Nothing is saved by asking. The app puts the new task in the suggested department with the same request a person's choice makes, which is what the store then remembers, and it leaves a task alone that the person has placed meanwhile. When the person places it while that request is already on its way, theirs is sent after it has arrived, so the server has their choice last.

`TestLiveGuess` in `pkg/cria/departments` is the test set: grocery items and the department each belongs in, and two tasks that are no groceries.
