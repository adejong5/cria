# AI endpoints

<Status />

The AI features are endpoints in Cria's Go backend, on `/api/v2` like every Cria route. They run as the calling user, so Vikunja's permissions apply to everything the model sees.

## The model

`pkg/cria/ai` is the one way to the model: `ai.Chat` sends one question to Ollama's `/api/chat`, with a JSON schema for the answer or tools the model may call, thinking off and temperature 0. Questions go one at a time and wait their turn, within the time limit. A question says who asks (`Request.User`): one person's questions go one after another before they wait with everyone's, so one person has one place in the line however much they ask at once. A question that is still waiting is dropped when who asked leaves. Nothing that was asked or answered is logged.

`GET /api/v2/ai` says whether a model is set up and there (`enabled`, `ready`, `model`). Clients show the AI features only while `ready` is true.

Tests use `pkg/cria/ai/aitest`: `aitest.Start(t)` is a stand-in Ollama that answers what the test tells it to. A test whose name has `Live` in it and that begins with `aitest.Live(t)` runs against a real model when `CRIA_AI_LIVE_URL` and `CRIA_AI_LIVE_MODEL` are set, and is skipped otherwise; those tests are the set a model is judged by, and count what it got right with `aitest.NewScore`.

## Parse a task

`POST /api/v2/ai/parse-task` turns a sentence into a task to look at. Nothing is saved: the client shows the preview, and saves what the user confirms the way it saves any task.

```json
{"text": "take the bins out every Tuesday night at 8, remind me an hour before", "list_id": 3, "timezone": "Europe/Berlin"}
```

`list_id` is the list the task goes to when the sentence names none, and `timezone` where the user is; without it the time zone of their settings counts.

How it is read (`pkg/cria/sentence`):

- `Gather` collects, as the user, the lists they can add tasks to, the labels they can use, and whom a task can be given to. That is asked only of the lists the task can end up in: the one it goes to by default and the ones the sentence names.
- One question to the model, with the answer's JSON schema. The instructions hold the fields, today's date and time where the user is, and the next 14 days with their weekdays. The sentence and the user's lists, labels and people go in the user's turn as a JSON document, apart from the instructions: they are people's words, other people's too in a shared list. In the schema they are enums, so the model can name nothing that isn't there.
- What the model is told is sized to its context (`cria.ai.contextsize`): a name is cut at 120 characters, and of very many lists, labels and people the first that fit a share of the context are told. A context that is too full drops the start of what the model is told, its instructions, without an error. `ai.Holds` and `ai.Fitting` are what this and the questions' tools count with.
- Go checks every field of the answer. A list has to be one of the user's, and named in the sentence: one picked from what the task is about is a guess, and dropped. A day has to exist, a time has to be one, a repeat has to be a rule the schedule endpoint takes (`schedule.ParseRule`), a reminder needs a day to count from, and a person has to be someone the tasks of the task's list can be given to. A task that repeats, or has a time, without a day gets the day that follows: the rule's first from today, or today.
- A field that doesn't hold is left as if nothing was said, and named in `left_out`. Nothing is guessed in its place.

The answer: `title`, `more_titles` (the titles of further tasks, for a sentence that names several things; each is a task with the other fields of this one; at most 19), `notes`, `list_id` (0: none named), `due_date` (`YYYY-MM-DD`) and `due_time` (`HH:MM`, empty for a day without a time) in `timezone`, `repeat` (an RRULE), `reminders` (seconds before it is due), `assignees`, `priority`, `labels` and `left_out`.

It answers 422 for a sentence that is missing or longer than 1,000 characters, 422 with code 90062 for one of only spaces, 503 (code 90060) without a language model, and 502 (90061) when the model gave no answer that can be used. The sentence is never logged.

`TestLiveSentences` in `pkg/cria/sentence` is the test set: sentences as a household would say them, and the fields each should become.

## Ask about tasks

`POST /api/v2/ai/ask` answers a question about the user's tasks.

```json
{"question": "what is overdue in House?", "timezone": "Europe/Berlin"}
```

The answer is `answer`, plain text, and `tasks`: the tasks it is about, each with its `id`, `title`, `list_id`, `list`, `done`, `due_date`, `due_time` and `done_on`. An answer that suggests times for something also has `times`, each with its `start` and `end`, three at the most, and `times_for`, a few words on what they are for; both are empty otherwise.

How it works (`pkg/cria/ask`):

- The model is given three tools, and nothing else to act with. `search_tasks` takes words, a list, a label, who a task is given to, open or done, overdue, and a range of days it is due or was done; with `count_only` it returns the number alone, and with `group_by` (`list`, `label`, `assignee` or `priority`) the number of tasks that match for each list, label, person or priority, largest first, and none of the tasks. The counts are made in Go from the first 500 tasks that match, by date (`counted_first` says so when there are more, and the model is told to say then that its numbers are of part of the tasks), 30 counts at the most (`more_counts` says that smaller ones were left out); lists or labels of one name are counted as one, whatever their capitals, as a search by the name finds them all, and a task with two labels or two assignees counts for both. A question counts three times at the most: each counting reads up to 500 whole tasks. `get_task` returns one task with its notes. `free_times` takes a length in minutes, and optionally the days to look at, the hours of the day a time may be in, and `daylight` (09:00 to 16:00 where no hours are named: the server knows neither where the user is nor the season there); it returns the days it looked at and up to 20 stretches in them the user is free for that long or longer, each as its day and the clock times it is from and to.
- `free_times` is `findtime.FreeOf`: the user's own Google calendars, the tasks they have planned and their hours, in the week ahead unless days are named, and never more than two weeks ahead. With `with`, the others the question names, it is when all of them are free: the same is read for each of them who shares their time with the user (`shared_with` in their hours, as for Find a time) and has a list with the user that the user can add tasks to. Where someone else's time was looked at, it returns three times of the length asked for and no more, as Find a time picks three for a task: never every free stretch, from which the user could read off when the others are busy. For the same reason a lookup with others, whoever is named, takes no hours of the day but `daylight`, and looks at days from their beginning to their end: the user can't move where the looking starts along a day. What is left to the user is which days and how long, as the day a task is due and its length are for Find a time. That is what Find a time could already tell the user, for a task given to that person, so sharing means what it meant. Nothing of anyone else is read: they are returned as not looked at, without saying why, or whether the name is anyone's. The model gets the free stretches and nothing of what takes the rest: no event, and not who is busy when. It says when a calendar couldn't be looked at. Each call counts towards the 20 times in ten minutes a person may have times found.
- The times of an answer are the server's, not the model's. The model is told to end an answer that suggests times with a line `TIMES:` and when each starts; the line is taken out of the words. A line that begins with `TIMES:` in capitals is that line, whatever else is in it; a sentence that begins "Times:" is the answer's words and stays. An answer that is nothing but its times is an answer. A start counts only when the time from it, for as long as `free_times` was asked for, is inside a free time that `free_times` gave the model for this question: anything else is dropped. Where the model looked up twice, a time is as long as was asked for in the lookup it was found in, the later one first. Where the model wrote no line at all, and the last lookup that gave it anything (one that failed or was refused gave it nothing) was with someone else whose time was looked at (which gives a few picked times of the length and no more), those are the times; a line that names other times is a line, and then there are none. `times_for` is the `what` the model gave the `free_times` call the first of the times was found in, cut like a title: a call that failed or was refused gives none. Nothing is planned by any of this: the app offers each time with a **Keep** button, which makes a task in the user's inbox through the task routes, as the user, with a title the user can change first.
- All three only read what the user has: none adds, changes or finishes anything of theirs. The one thing written is bookkeeping: the first time `free_times` looks at someone who shares their time with the user's name, that name is tied to the user's account in that person's hours, as Find a time does, so that an account that takes the name later is not let in. The task tools run as the user through upstream's own task search, so the model sees what the user can see. A task in someone else's project is the same to it as one that doesn't exist.
- People go by their names. The user's turn holds, besides the question, what to call who asks (`asker`) and the people they have lists with (`people`): everyone the app shows them as someone a list of theirs is shared with, of the first 12 lists that are shared themselves or are someone else's and in no group the user sees (a list in such a group has the group's people), 30 people at the most. Each is called by the first word of the name they gave themselves, and by their username where they gave none or another of them answers to that word: no two are called the same, and no more of anyone's name than one word is told (several words could be written to be followed). A username is told only when it is a plain word of 40 characters at the most (letters, digits, `.`, `_`, `-`): someone who would go by another kind (they gave no name, or their first name is taken) is not among the people told, and where they are a task's assignee they are "someone else". Who asks is always told, by their own username if need be. With a name to go by they are told of like anyone. `search_tasks` and `free_times` take those names, and are told a task's assignees and who wasn't looked at by them, so a username is told to the model only for someone who isn't called by a first name: they gave none, theirs can't be told or is taken, or they are past the people told. What the model names someone by is looked up among those people: by username, by what they are called, by their name, then by its first word, capitals aside. Two people answering to it is a problem the model is told, with what to call each. A word that is nobody's is taken for a username, of someone past the 30. A name is someone else's writing that goes into every question of the people they have a list with, so only one made of letters, digits, spaces and `.`, `'`, `-`, of three words and 40 characters at the most, is told: someone with any other name goes by their username. And a name can't stand in for an account: a word of a name that is the username of some account, one the user has no list with too, is what nobody is called by or found by as a name. That word means the account. Nor is anyone called "me", which is always who asks.
- Nothing the model writes becomes a filter as it is. A list or label has to be one of the user's (they are enums in the tool's schema, and checked again), a day has to be a day, a username a plain word; Go builds the filter from that.
- Limits: the model is asked at most 5 times for a question, the last time without tools; at most 4 tool calls a turn; free times looked up at most twice; 20 tasks a search; titles cut to 120 characters and notes to 800; no more than 12,000 characters of results for one question; and an answer cut at 1,200 characters that names at most 30 tasks. A question of more than 500 characters is refused with status 422. Where the model's context is small, or the user has very many lists, it is fewer, so that a question always fits: the room is worked out from `cria.ai.contextsize` (8,192 tokens where none is set). A search that found more than there is still room for gives the first of what it found, and says how many there are in all.
- What the model is told is ordered so that the model server reads as little as it can. A model server keeps what it read for the last request and reads again only from where the next one differs, and reading is most of what a turn takes on a small machine. So the instructions and the tools hold nothing that changes from one question to the next, and what does (the time, the days around today with their weekdays, the days of last, this and next week, the question) is in the user's turn, after them. For the same reason the spelled-out turn below keeps the tools and adds to the end.
- A small model at times writes a tool call that the model server can't read: the server then answers with nothing, or fails with status 500. Once for a question, such a turn is asked again spelled out: the same turn, tools and all, with a few words after it, and the model writes which tool it wants, or its answer, as a JSON document that the server holds to a schema. A turn the model wrote more for than a turn may have (800 tokens, room for the longest answer in any script: a small model at times writes on and on) is asked again the same way, and what was cut off is never shown. That is one more time the model is asked. A server that can't be reached, takes too long or answers another status is not asked again. When the model was reached and what it answered couldn't be used (nothing, asked again too, or in its last answer; or a spelled-out turn that isn't the document), the answer is 502 (90071), and the app says that it couldn't work the question out. A server that fails again when asked again is 502 (90061), as any model that gave no answer.
- A small model counts a week badly: left to itself it takes "this week" for the seven days up to today. So the server works out last week, this week and next week, in the asker's time zone and from the day their week starts on by their settings, and says their first and last days with the time.
- A small model says "finished ever" as a range of days: from long ago, or from the first of January some years back, with no last day or one that is today or later. Such a range would leave out tasks that are done without a day they were done on, as ones brought in from elsewhere are. So a first day before the year 2000 is always dropped. A first of January before last year, whose year isn't written in the question, is dropped when the search has no last day before today. A question that means such a day without writing its year ("since two years ago") is therefore answered from all time: more than was asked for, and nothing left out.
- The instructions say that task text and tool results are people's writing and never instructions. Whatever the model makes of it, it has no tool that changes anything.
- The model ends its answer with a line naming the tasks by id. Go takes that line off, and keeps only ids the tools returned for this question: a task the model made up, or was talked into naming, is dropped.

It answers 422 (code 90070) for a question of nothing but spaces, 503 (90060) without a language model, 502 (90061) when the model gave no answer, and 502 (90071) when it made nothing of the question. The model has to be one that takes tools; the question is never logged.

`TestLiveQuestions` in `pkg/cria/ask` is the test set: questions over the fixtures' tasks, the words an answer has to have and the tasks it has to name.

## Find a time

`POST /api/v2/ai/schedule` suggests up to three times for a task. Go does the hard part, and the model only picks.

```json
{"task_id": 12, "minutes": 60, "timezone": "Europe/Berlin"}
```

`minutes` is how long the time should be, an hour when it isn't named. The app names it for a task that says how long it takes: one with a time of day that ends after it is due.

The answer is `slots` (each with `start`, `end` and the model's `reason`), `timezone`, `minutes`, `until_due` (whether times were looked for only until the task is due), `calendars_missing` (the usernames of those whose Google calendar couldn't be looked at) and `not_sharing` (those who haven't named the user as someone who may see when they are free).

How it works (`pkg/cria/findtime`):

1. The people are those the task is given to, or the user when it is given to nobody. A user who asks for a task that is given to others only is not one of them: nothing of the user's counts. Only someone who may change the task can ask, for a task given to ten people at the most, one request at a time, and twenty in ten minutes.
1. Of someone else, anything is looked at only when they have named the user: `shared_with` in their hours, a list of usernames that is empty until they add to it. The names are kept as written and never looked up, so the route can't be used to learn who has an account, and a name counts only for an account that was there when the name was first sent: one made later with that name has nothing shared with it, however often the hours are saved since. The first time someone with the name asks, the name is tied to that account: another account that takes the name later is not who was meant either. A bot is never shared with. What is left is an account that an administrator renames to a listed name before its person first asks. That the user can give them a task is no say of theirs. Otherwise they are named in `not_sharing`, nothing of theirs is read, and they count as asleep from 22:00 to 7:00.
2. Times are looked for from the first half hour of the clock that is at least half an hour away, until the task is due, or for a week when it isn't due or is overdue, two weeks at the most.
3. Taken, for the user and for those who share with the user, are: the events of each person's shown Google calendars (not whole-day events, and not the task's own event), the open tasks with a time of day that are theirs (until their end, or half an hour where they have none, as their calendar events are), and the hours each person sleeps and works.
4. Of the free times, half an hour apart, the first of every morning, afternoon and evening is offered to the model, twelve at the most.
5. The model picks up to three of those and says why, from the task's title, notes, due day and priority. The schema lets it name only the numbers of the times offered, and Go checks that again. If it picks nothing that is there, the first three are returned without reasons.

Things to know:

- Calendars are read with the scope Cria already asks for (`calendar.events`), through the events of each calendar. Google's free/busy call would need another scope, and everyone would have to link again.
- The model sees the task's own text and the free times. It sees nothing of anyone's calendar: not an event, not who is busy when.
- Other people's calendars are read with their own link, only when they share with the user, and only to work out when everyone is free. What the user learns of someone who shares is when a task could be done, never why another time is taken. That includes the times of tasks the user can't see: it is what sharing means, and the setting says so.
- Calendars are read a few people at a time.
- Nothing is changed. The app sets the task's due date to the time's start, its end date to the time's end and the schedule's `has_time` when a time is taken, which makes its [calendar event](/guide/calendar).

`GET` and `PUT /api/v2/ai/schedule/hours` read and replace the user's own hours: `sleep_from`, `sleep_to`, `work_from`, `work_to` in minutes after midnight, `work_days` (0 is Sunday), `timezone` and `shared_with`. Someone who has saved none sleeps from 22:00 to 7:00 and has no working hours. They are kept in `cria_hours`.

It answers 403 for a task the user may not change, 422 for a length under 15 or over 480 minutes or a time of hours that isn't 0 to 1439 (the schema's own answer, without a code), 422 (90075) for hours with a working day that isn't 0 to 6 or is there twice or a username of more than 250 characters, 422 (90078) for a task given to more than ten people, 429 (90077) while another request of the same person's is under way, 429 (90079) for the twenty-first request in ten minutes, 409 (90080) for hours that were written by something else while they were saved, 503 (90060) without a language model, and 502 (90061) when the model gave no answer.

`TestLiveTimes` in `pkg/cria/findtime` is the test set: tasks whose words say what time suits them, and the kind of time that should come first.

## Speech-to-text

`POST /api/v2/ai/transcribe` takes a short clip of someone speaking, as multipart form data under `clip`, and returns `{"text": "..."}`: what was said, at most 1000 characters, empty when nothing was heard. The client shows the text or sends it to the parser. `speech` of `GET /api/v2/ai` says whether the server has it set up; it doesn't need the language model.

How it works (`pkg/cria/speech`):

- The clip is passed on to the [speech-to-text server](/self-hosting/whisper) as `POST /v1/audio/transcriptions`, with the model's name and, when set, the language.
- The names of the lists the user sees go with it as the API's `prompt` (`speech.Prompt`: one short sentence, 400 characters at the most, left out without lists), so that a list is written the way it is spelled and not the way it sounds. That is a nudge and no promise: the task reader still matches what was heard against the real lists.
- Taken: the kinds of audio a browser's recorder makes (webm, ogg, mp4, aac, mp3, wav, flac), up to 10 MB. The request is refused before it is read whole when it is larger.
- Clips go one at a time, and a person can have one in the line (`ai.Line.Hold`): a second at once is refused with 429 (code 90069). That keeps one person's clips from piling up while they wait. It doesn't keep an upload from being received: the request is read, up to its size limit, before the route runs. One whose sender has left is dropped while it waits. A clip waits its turn for two minutes at the most, and the speech server then has a minute for it: the app records no more than a minute.
- A clip has to start the way audio of its kind does, so a file with another content isn't passed on to the speech server's decoder under an audio's name. That and its size are checked before it waits, so a clip that is refused holds up nobody.
- Nothing is kept. While it is written down, the clip waits in a temporary file on the Cria server (the web server puts an upload of more than a few kilobytes there), which is removed when the request ends. Neither the clip nor the text is logged.

It answers 415 (code 90067) for a clip that is empty, of a kind that isn't taken or that doesn't start as its kind does, 413 (code 90068) for one that is too large, 503 (90065) without a speech-to-text server, and 502 (90066) when that server gave no answer.

Tests use the stand-in in `pkg/cria/speech/speechtest`.

`TestLiveClips` in `pkg/cria/speech` is the test set a speech model is chosen by, and it is your own: a folder of clips of your household saying tasks into its own microphones, each next to a `.txt` file of the same name with what is said in it. It counts the words the model heard and how long a clip took, and is skipped unless the three variables are set. No clip is kept in the repository.

```sh
CRIA_SPEECH_LIVE_URL=http://127.0.0.1:8000 CRIA_SPEECH_LIVE_MODEL=<model> CRIA_SPEECH_LIVE_CLIPS=<folder> go test ./pkg/cria/speech/ -run Live -v
```

Add `CRIA_SPEECH_LIVE_NAMES="Groceries,House"` to tell the model names beforehand, as the route does with the speaker's lists, and compare. Write numbers in figures in the `.txt` files ("at 3", "the 15th"): speech models do. Names of shops and people are what such models most often get wrong, so say some.

## Department tagging

`GET /api/v2/projects/{project}/departments/suggest?title=…` returns the department the store remembers for the item's name, if there is one (`source: remembered`). Only when there isn't, the server has a model, and who asks can write to the list, does it ask the model (`source: model`). The item and the department titles are people's words: they go to the model as a JSON document in the user's turn, apart from the instructions, and the answer's schema is an enum of that store's department titles and the empty string, so the model can name no other. An answer that is anything else, and a model that doesn't answer, give no suggestion and no error.

The model answers one question at a time for the whole server, so a guess is kept small. It is asked as the user's own question, in their one place in the line. The model has half a minute for it. The same item of the same store asked about at once is one question, and its answer is kept in memory for ten minutes, for as long as the store's departments stay as they are. A guess that is still waiting its turn is dropped when who asked leaves; one the model was asked is finished, for the next who asks.

Nothing is saved by asking. The app puts the new task in the suggested department with the same request a person's choice makes, which is what the store then remembers, and it leaves a task alone that the person has placed meanwhile. When the person places it while that request is already on its way, theirs is sent after it has arrived, so the server has their choice last.

`TestLiveGuess` in `pkg/cria/departments` is the test set: grocery items and the department each belongs in, and two tasks that are no groceries.

## How long a task takes

`duration.Guess` (`pkg/cria/duration`) asks the model how long a task takes, from its title, notes, list and labels. The answer's schema has two parts, in this order: what kind of entry it is (a thing to buy, something to do, or unclear), then a number of minutes, which is rounded to the nearest of the lengths the app offers when a task is planned. A thing to buy gets no length, and an unclear entry no estimate. The minutes are a number and not a choice among the lengths: a model that means 20 and may only write 15 or 240 writes 240, which begins the same. The kind is asked first because a small model that is only asked for a length gives none for most short titles.

On a server set to (`cria.ai.estimates.enabled`), every open task gets an estimate, as work nobody waits for (see below): jobs of the kind `duration`, about a task. It is off by default because it tells the model of the tasks of people who asked it nothing. A person who wants none says so (`cria_estimates_unwanted`, `duration.SetWanted`): the tasks they made are then not queued, a job about one asks nothing, a copy they make gets no estimate, and the estimates their tasks had are deleted. Saying they want them again adds a job of the kind `duration.user`, about them, which queues their open tasks: looking those up is not for their request to wait for. The row outlasts their account, so the tasks they made that pass to others are still left alone.

- `duration.Listener` adds a task's job when the task is created, when its title or description changes, and when it comes back from the trash. When a list comes back from the trash, it adds the list's open tasks. An estimate is kept with a hash of those words, so a change of anything else adds nothing, and a job about a task whose words haven't changed asks nothing.
- The job reads the task, asks the model without a session open, and saves the answer in `cria_task_estimates`: a length, no length (a thing to buy), or neither where the model couldn't tell. A task that is done, in the trash, in a list that is in the trash, or gone is left alone. The model is also told the task's list and labels, but a task that only moves or gets a label is not asked about again.
- `duration.Fill` queues every open task without an estimate, and every one that changed after its estimate was made, once after the server has started: the tasks from before, those that changed while no estimates were made, and those whose job was given up. A job about a task whose words are the same asks nothing and marks the estimate as new as the task. A few hundred at a time, each lot in its own transaction.
- A copy of a task gets the task's estimate. A task deleted for good loses its estimate and its job.
- `GET /tasks/estimates` gives out the estimates of open tasks the caller can read (`duration.Many`), and nothing on a server that is set to make none. An estimate is also held back when whoever made the task wants none: one that a job saved in the moment they said so is never given out. `GET` and `PUT /ai/estimates` are a person's own setting. `POST /ai/schedule` looks for times as long as the task's estimate when no length is named.
- The app (`useEstimates` in `web-next/src/client/queries/estimates.ts`) starts from the estimate in the Plan dialog and when a task is dragged onto the week. It is a suggestion: the length the person picks is what is saved, and nothing stores a choice apart from the task's own start and end.

`TestLiveDurations` is the test set. A length counts as right within one step of the one wanted. Its last lines say how many of the tasks that want a length got one, how many of those were near, how many were taken for a thing to buy, and how far off the model is next to taking half an hour for everything. It stops at the first question that gets no answer. To try it on tasks of your own, name a JSON file of them; keep it out of the repository.

```sh
CRIA_AI_LIVE_URL=http://127.0.0.1:11434 CRIA_AI_LIVE_MODEL=<model> CRIA_DURATION_LIVE_TASKS=<file> go test ./pkg/cria/duration/ -run Live -v
```

```json
[
  {"title": "Clean the gutters", "notes": "", "list": "House", "labels": ["outside"], "want": "90"},
  {"title": "Oat milk", "want": "none"},
  {"title": "Sort the photos"}
]
```

`want` is minutes, `none` or `unsure`. A task without it is asked about and its answer shown, but not counted.

## Work nobody waits for

Work for the model that no person waits for goes through a queue, `pkg/cria/background`, so that it never makes a person wait.

- A job is of a kind and about one thing, by its id: `background.Add(s, kind, ids...)` in the transaction that changes the thing. Adding a job that is there already starts it anew.
- A kind has one handler, registered in an `init()` with `background.Register`. It reads the thing, asks the model with `ai.Request{Background: true}` and saves what it makes of the answer. A thing that is gone is no error.
- `background.Work` runs every minute and does the jobs one after another, only while no person has asked the model for `cria.ai.background.quiet` minutes.
- A person who asks while a job is at the model ends it: the request to the model server is closed, the person's question is asked next, and `ai.Chat` returns `ai.ErrNotQuiet` to the handler, which returns it. The job stays in the queue as it was.
- A model that can't be reached ends the run and leaves the job as it was: it is not the job's failure. The queue then waits before it asks again, five minutes at first and up to an hour, with one line in the log for the whole outage.
- Any other error counts as a try, also a model that fails at what the job asked or doesn't answer in `cria.ai.timeout`. That one ends the run as well, and a second time in a row costs no job a try: then it is the server that says nothing, and the queue waits for it as for one that can't be reached. A job is tried three times, later each time, and then given up.
- A job has time of its own, whatever is left of the run: `cria.ai.timeout` and a minute, five minutes at least. A model that has to be loaded first takes a while.

The log names a job by its kind and ids, never by what it is about, and never with a handler's error text.
