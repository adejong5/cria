# Android app

<Status milestone="android" />

The Android app is the same Cria you use in the browser, wrapped as a real app with [Capacitor](https://capacitorjs.com). That means one look and one set of features everywhere, plus the things a phone is good at:

- **Push notifications**, with Done and Snooze on each reminder
- **The mic**, to say a task from anywhere in the app
- **Share to Cria**, to turn a link or some text from another app into a task
- **Bottom navigation** for Inbox, Today, Calendar and your lists

A home screen widget may come later.

## Signing in

On its first start the app asks for your Cria server's address. Signing in then happens on your server's own page, which opens in your phone's browser: sign in there as you would on the web, agree that the app may use your account, and you are back in the app, signed in. The app stays signed in until it has gone unused for about a month.

Your server needs to be reachable from wherever your phone is, and over `https`: the app does not talk plain `http`. See [Remote access](/self-hosting/remote-access).

## The microphone

The first time you press the mic button, Android asks whether Cria may record audio. What you say goes to your own Cria server, which has the speech-to-text server it is set up with write it down ([Voice and AI](voice-and-ai.md)). The app sends it nowhere else. If you said no and changed your mind, allow the microphone in your phone's settings, under the app's permissions.

## Building it yourself

See [Building the Android app](/development/android).
