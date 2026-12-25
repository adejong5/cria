# Android app

<Status milestone="android" />

The Android app is the same Cria you use in the browser, wrapped as a real app with [Capacitor](https://capacitorjs.com). That means one look and one set of features everywhere, plus the things a phone is good at:

- **Push notifications**, with Done and Snooze on each reminder
- **The mic**, to say a task from anywhere in the app
- **Bottom navigation** for Inbox, Today, Calendar and your lists

Sharing a link or text from another app into Cria, and a home screen widget, may come later.

## Installing it

The app is not in an app store. Each Cria release on GitHub has it as a file, `cria-<version>.apk`:

1. On your phone, open the releases page of the Cria repository on GitHub (`github.com/<owner>/cria/releases`, where `<owner>` is the account that hosts the repo, as for the server's image) and download the APK of the release your server runs, or a newer one.
2. Open the downloaded file. Android asks whether your browser (or file manager) may install apps: allow it for this once, and install.

The file next to it, `cria-<version>.apk.sha256`, is its checksum, for whoever wants to check the download.

**Updating** is the same: download the newer APK and open it. Android installs it over the one you have, and you stay signed in. It only does so for an APK signed with the same key, so an app from the releases page can't be replaced by one someone else built, and the other way round: to switch between the two, uninstall first.

The app and the server don't have to be the same version, but an app much newer than its server may ask for things the server doesn't have yet. Update the server first.

## Signing in

On its first start the app asks for your Cria server's address. Signing in then happens on your server's own page, which opens in your phone's browser: sign in there as you would on the web, agree that the app may use your account, and you are back in the app, signed in. The app stays signed in until it has gone unused for about a month.

Your server needs to be reachable from wherever your phone is, and over `https`: the app does not talk plain `http`. See [Remote access](/self-hosting/remote-access).

## The microphone

The first time you press the mic button, Android asks whether Cria may record audio. What you say goes to your own Cria server, which has the speech-to-text server it is set up with write it down ([Voice and AI](voice-and-ai.md)). The app sends it nowhere else. If you said no and changed your mind, allow the microphone in your phone's settings, under the app's permissions.

## Notifications

Turn them on in the app under **Settings**, then **Notifications**. Android asks whether Cria may show notifications; after that, reminders, assignments, comments and mentions arrive also while the app is closed. Which kinds arrive is set on the same page, for all your devices at once.

- A reminder has **Done** and **Snooze**. Both work without opening the app: Done checks the task off, Snooze reminds you again in an hour. Neither works on a locked phone: Android 12 and later ask you to unlock it first, and on older versions the buttons do nothing until you have. If that can't be done (no connection, or the task is gone) the notification says so. If the server takes too long to answer, it says that the task *may* not have been changed: open the task to see.
- Tapping a notification opens what it is about.
- Reminders and everything else are two kinds in Android's own settings for the app, so you can give them different sounds, or silence one.
- Notifications are shown only to whoever is signed in. Signing out takes down what is showing.

Notifications reach an Android phone through Google's Firebase Cloud Messaging, which means Google's servers carry their title and text. They need your server to be set up for it, and an app built for your server's Firebase project: see [Push notifications](/self-hosting/push#android). An app that wasn't says so on the settings page, and works without them.

## Building it yourself

See [Building the Android app](/development/android).
