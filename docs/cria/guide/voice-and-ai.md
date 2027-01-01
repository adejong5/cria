# Voice and AI

Cria's AI runs on your own network through [Ollama](https://ollama.com), and its speech-to-text runs on your own server too. Nothing you say or type goes to an outside AI service.

Whoever runs your server sets the AI up, see [Ollama](/self-hosting/ollama). Without it everything else in Cria works, and the AI parts described here don't show.

## Have the AI read a task

<Status />

Type a task the way you would say it, and press **AI** beside **Add**:

> "Take the bins out every Tuesday night at 8, remind me an hour before."

After a few seconds Cria shows what it read: the title in the line, and the rest as chips under it. That can be the list, the day and time, a repeat, reminders, who it's for, a priority, labels and a note. Nothing is saved until you press **Add**.

- **Something is wrong?** Take its chip away with the ✕. Taking the date away also takes the repeat and the reminders, which count from it. Taking the list away also takes who it's for, since that depends on the list.
- **The title** is yours to change before you add it.
- **Several things at once** become a task each: "add milk, eggs and paper towels to the groceries list" is three tasks. The first is in the line and the others are chips that say **Also:**. Take one away with its ✕, or press **Add all 3**: the number is how many are left. They share the rest: the list, the day, the labels. Something with "and" in its name, like fish and chips, stays one task.
- **Back to what I typed** drops what the AI read and gives you your line back, read the [quick way](/guide/adding-tasks).
- It only picks from lists, labels and people that really exist, so it won't invent a list called "Chores-ish". A task only goes to another list when you name that list.
- When the AI understood something it couldn't use, such as a person the list isn't shared with, Cria says so under the chips and leaves it out.

The AI button is for whole sentences. For a short line, the quick reader is instant, works without the AI, and is still what reads a line you simply add.

## Say a task

<Status />

On a server with [speech-to-text](/self-hosting/whisper), a mic shows in the add bar. Tap it, say the task, and tap it again when you are done. The first time, your browser asks whether Cria may use the microphone.

Cria writes down what you said and has the AI read it, as above: you see the chips, and nothing is saved until you press **Add**. **Back to what I typed** gives you the words as they were heard, to fix by hand.

- A clip ends by itself after a minute.
- What you say is added after anything the line already has.
- On a server without a language model, the words go in the line and are read the quick way.

## Ask about your tasks

<Status />

Ask from any screen: on a phone, tap the speech-bubble half of the round button at the bottom right (the other half adds a task). On a computer, choose **Ask** beside **Add a task** in the sidebar, or press <kbd>A</kbd>. Ask opens over the screen you are on. Then ask a question in plain words:

- "What did we finish last week?"
- "What's overdue in House?"
- "What's on for Saturday?"
- "How many things are assigned to me?"
- "Which list has the most open tasks?" or "Who has the most to do?"
- "What does Sam still have to do?" (anyone you share a list with, by the name they gave themselves or their username)
- "I need three hours of daylight to change the tires. When could I do that this week?"

Cria looks up the answer in your tasks, says it in a sentence or two, and lists the tasks it is about under it. Tap one to open it: the answer is still there when you close the task, until you close Ask. An answer takes a little while, often half a minute and at times longer.

- **A time for something:** say how long it takes and when it should be, and Cria suggests times you are free: by your Google calendar, the tasks you have planned and the [hours you keep free of tasks](#find-a-time). It doesn't know where you are or what the weather will be: "daylight" is 9 am to 4 pm unless you name the hours yourself ("between 8 and 6"). Name someone else you have a list with ("when can Sam and I change the tires?"), by first name, whole name or username, and the times are free for both of you, if they share their time with you and you have a list together that you can add tasks to: the same people Find a time looks at for a task you give them. See [Find a time](#find-a-time). Cria then suggests up to three times and no more: it never lists everything that is free for someone else, and with others it doesn't take hours of the day ("between 10 and 11"): ask for days, and for daylight if it matters. Otherwise Cria says their time wasn't looked at and suggests times by your own days. It plans nothing by itself: under the answer, each time it suggests has a **Keep** button. Tap it, change what the task is called if you like, and **Add task** puts it in your inbox at that time, for as long as you asked for, which also puts it on your [calendar](/guide/calendar). The task is yours alone: open it to move it to a list or give it to the others. For a task that exists, and for one that is given to others too, use [Find a time](#find-a-time).
- **Say it:** on a server with [speech-to-text](/self-hosting/whisper), a mic shows beside **Ask**. Tap it, say your question, and tap it again: the question is asked as soon as it is written down.
- The AI is told when you are free and nothing of what is in your calendar.
- It can only see what you can see, and it can't change anything: asking it to finish or delete a task does nothing.
- The answer is written by the AI. It is usually right about which tasks match, and the list under the answer is taken from your real tasks, but check what matters.
- Only the last answer is shown, and nothing of it is kept.

## Find a time

<Status />

Open a task and tap **Find a time** under its due date. Cria suggests up to three times when everyone the task is given to is free (you, when it is yours or given to nobody, and the others who share their time with you), each with a few words on why, like "Daylight for work outdoors". Tap one and the task is due then, which also puts it on your [calendar](/guide/calendar). The times are as long as the task says it takes (from when it is due until it ends). For a task that doesn't say, they are as long as Cria [guesses it takes](#how-long-tasks-take), or an hour without a guess.

What counts as taken, for each of those people:

- events in the Google calendars each person has linked and shows in Cria (events for a whole day don't count),
- tasks that already have a time,
- the hours each person sleeps and works.

Set your own hours under **Settings**, in **Hours kept free of tasks**. Until you do, Cria takes it that you sleep from 10 pm to 7 am and keeps no working hours free. Your hours are in the time zone you were in when you first set them, and stay in it when you change them somewhere else: the settings say which it is, and let you move them to where you are.

- Times are looked for until the task is due, two weeks ahead at the most. A task with no due date, one that is overdue, or one due too soon for a time before it, gets the week ahead.
- Nothing of someone else's is looked at unless they have named you under **People who may see when I am free**, in the same part of their settings. That covers Find a time for a task given to them, and asking Cria when you are both free, which it answers only for people you could give a task to. It works the other way round too: the people you name there can have Cria look at when you are free, up to twenty times in ten minutes each, and you aren't told when they do. Otherwise Cria says under the times that they don't share with you, and the times may not suit them. Someone who shares shows only when they are free, never what they are doing. Usernames have to be written exactly, capitals too: Cria doesn't say whether a name is someone's.
- If someone who shares hasn't linked a Google account, Cria says so under the times. Their tasks and hours still count.
- The times themselves come from the calendars, tasks and hours, not from the AI. The AI only chooses which three to show and says why, and it sees nothing of anyone's calendar.

## Grocery departments

<Status />

Add "oat milk" to a store's list and Cria files it under the right department for that store. See [Grocery lists](/guide/grocery-lists).

## Typing still works

The quick-add bar doesn't need the AI at all. It's instant, and works even when the AI server is off. See [Adding tasks](/guide/adding-tasks).

## How long tasks take

Some servers have the language model guess how long each open task takes. Whoever runs the server turns this on; it is off otherwise.

- The guess is made from the task's title, notes, list and labels, some time after you make the task or change its words. The model does this when nobody is using it, so a new task may have no guess for a while.
- It is one of 15, 30 or 45 minutes, or 1, 1½, 2, 3 or 4 hours. A thing to buy gets none, and neither does a task whose words don't tell.
- It is used where a task is given a time: the [Plan dialog](/guide/calendar#planning-a-task) and dragging onto the week start from it, and Find a time looks for times that long. It is only where these start: the length you pick is the one that counts, and a task's own start and end always come first.
- Only open tasks are looked at. A task that is done or in the trash is not.
- To have none for the tasks you make, turn off **Estimate how long my tasks take** in [Settings](/guide/settings#how-long-tasks-take). The tasks you make are then no longer given to the model for this, and the guesses they had are deleted. Tasks other people make go by their own setting, also in a list you share. If you delete your account, the tasks you made that stay in other people's lists are still left alone: Cria keeps a note of your choice, which is nothing but your account's number.
