# Settings

<Status />

Your own settings are on one page: **Settings** in the sidebar, or under **More** on a phone. Each choice is saved as you make it, and the page says so. Fields you type into (your name, a new password) have a button.

## Profile

- **Name** is what the people you share lists with see. Without one, they see your username.
- **Picture**: your initials, a pattern, your Gravatar, or a picture you upload.
- **Email address**: enter the new address and your password. If the server sends mail, the change waits until you open the link sent to the new address. Until then, **Keep the old address** gives it up.

## Date, time and language

- **Time zone** decides which day is today and when a reminder is due. Change it and Today changes at once.
- **The week starts on** sets the first day of the week in the calendar, and what Ask takes "this week", "last week" and "next week" to be.
- **Language of emails and notifications** is for what the server writes. The app itself is in English.
- **Inbox** is the list a new task goes to when you give it no other.

## Adding tasks and looks

- **Shortcuts when adding a task**: Todoist's signs, Vikunja's, or none. The page shows the signs of the set you chose. See [Adding tasks](/guide/adding-tasks).
- **Theme**, and light, dark or as the device. The theme is kept with your account, so it is the same wherever you sign in. See [Themes](/guide/themes).

## Reminders by email

- **A summary of overdue tasks, every day**, and the time it is sent. The push for overdue tasks comes at the same time.
- **An email when a task's reminder is due.**

Push notifications have a page of their own, linked from here. See [Notifications](/guide/notifications). So does [Google Calendar](/guide/calendar).

## Hours kept free of tasks

This part shows only on a server with a [language model](/guide/voice-and-ai).

- When you go to sleep and get up, when work starts and ends, and the days you work: Cria suggests no time for a task in these hours. See [Find a time](/guide/voice-and-ai#find-a-time).
- **People who may see when I am free**: the usernames of the people who may have Cria look at your time, with Find a time for a task that is given to you, or by asking Cria when you and they are both free. They see times when you are free and never what you are doing. You aren't told when they look, and nobody you haven't named has anything of yours looked at. Empty until you add someone.

## How long tasks take

This part shows only on a server that has its language model [guess how long tasks take](/guide/voice-and-ai#how-long-tasks-take).

- **Estimate how long my tasks take**: on unless you turn it off. Turned off, the tasks you make are no longer given to the model for a guess, and the guesses they had are deleted. Turn it on again and they are guessed anew, as the model has time.

## Signing in

- **Password**: enter the current one and the new one. A new password signs you out everywhere, here too; sign in again with it.
- **Two-factor codes**: with them on, signing in asks for a code from an authenticator app as well as your password. To set them up, enter your password, scan the picture with the app (or type the key into it), and enter the code it shows. Turning them on signs you out everywhere. Turning them off takes your password and a current code.
- **Signed-in devices** lists every browser and app you are signed in on, and when each was last used. **Sign out there** ends one you no longer use or don't recognise.

If you sign in through another service (OpenID or LDAP), your password and two-factor codes are looked after there, and this section says so.

## Other apps

- **Calendar apps (CalDAV)**: a calendar or to-do app signs in with your username and a token as its password, at the address the page shows. **Make a token** shows the token once; copy it then.
- **API tokens** are for programs that work with your tasks: a home automation, a script. Say what the token is for, how long it works, whether it may only read or also change things, and which areas it may work with. A new token is **Read only** unless you choose **Read and change**. It is shown once. A token works as you, in the areas you allowed, until it expires or you delete it.

Deleting a token stops whatever used it at once.
