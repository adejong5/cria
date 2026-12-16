# Building the Android app

<Status milestone="android" />

The Android app wraps the new web app (`web-next/`) with [Capacitor](https://capacitorjs.com), so there's one codebase for web and phone.

The plan:

- Capacitor's push plugin with Firebase Cloud Messaging for notifications, registered against the same push subscription API as web push.
- Native microphone permission for voice input, with the phone's own recognizer as a fallback.
- A share target, so other apps can send text or links to Cria as new tasks.

Build steps, signing and the Firebase config are added here when Step 5 starts.
