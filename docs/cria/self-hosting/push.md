# Push notifications setup

## Web push

<Status />

Browser notifications use the standard Web Push protocol with your own VAPID key pair. No outside account is needed. Messages are encrypted for the browser, so the browser vendor's push service that passes them on can't read them.

1. Make a key pair with Cria itself:

   ```sh
   vikunja cria push-keys
   ```

   With Docker, run it in the container, for example `docker compose exec cria /app/vikunja/vikunja cria push-keys`. It prints the two keys as environment variables and saves nothing.

2. Give both to the server, as the environment variables printed or as `cria.push.vapid.publickey` and `cria.push.vapid.privatekey` in [Cria settings](/self-hosting/cria-settings). Also set `cria.push.vapid.subject` to a `mailto:` address where a push service could reach you. It is required unless `service.publicurl` is an `https` URL, which is used in its place.
3. Restart Cria.
4. Make sure Cria is served over HTTPS: browsers only allow push there. See [Remote access](/self-hosting/remote-access).

Keep the private key secret. A browser's subscription only works with the keys it was made with: if you change the keys, Cria drops the old subscriptions, and each browser subscribes again the next time the app is opened there.

### What the server needs

- **Outgoing HTTPS** to the browsers' push services (Google, Mozilla, Apple, Microsoft). The server calls them; nothing calls in.
- The same rules as Vikunja's other outgoing requests: the `outgoingrequests.*` settings (proxy, timeout) apply, and addresses on private networks are refused.

### What is pushed

Every notification that shows up in the app's notification list: reminders, assignments, comments, mentions and the rest, including kinds added later. Each person can turn kinds off for themselves, and each keeps up to 20 subscribed browsers.

A browser's subscription lasts as long as the login it was made in. Signing out there, ending that session from the session list on another device, or changing the password stops its notifications.

Overdue reminders are pushed too, once a day at the time each person set for them in their settings: one overdue task by name, or a summary of several. This needs no mailer. Each person's overdue-reminder setting decides for the push as it does for the email, and they can turn off the push alone with the other kinds.

### Check it

With a browser subscribed, **Send a test** in the app's notification settings ([Notifications](/guide/notifications)) sends a test notification and says how many browsers it reached. Without the app, `POST /api/v2/push/test` does the same.

While the server has no keys, that page says that push isn't set up, and the list of notifications in the app works as before.

## Android

<Status milestone="android" />

The Android app gets notifications through Firebase Cloud Messaging (FCM): Android wakes an app that isn't running only for a message that comes through it. Firebase is used only to deliver them, and its free tier is plenty. It needs a Firebase project of your own, in two places: the server signs in to it to send, and the app is built for it to receive.

This is apart from web push: a server can have either, or both.

### What the server needs

1. In the [Firebase console](https://console.firebase.google.com/), create a project. Analytics is not needed.
2. In the project's settings, under **Service accounts**, generate a new private key. The console downloads a JSON file: the service account's key.
3. Put the file where the server can read it and nothing else can, and give Cria its path:

   ```yaml
   # docker-compose.yml
   services:
     cria:
       environment:
         VIKUNJA_CRIA_PUSH_FCM_CREDENTIALSFILE: /run/secrets/firebase
       secrets:
         - firebase
   secrets:
     firebase:
       file: ./secrets/firebase-service-account.json
   ```

4. Start the server again. The file is read once, within a minute of the start. If something is wrong with it, a line in the log says what, and pushes to the app stay off until the server is started again with a file that is right.

The file is a secret: whoever has it can send messages to every copy of your app. Cria never shows its content, in the API or in the log. An app's registration token is not shown either, only its hash. The project's id is not a secret; the server tells it to anyone signed in, so that an app can tell whether this server can reach it.

### What the app needs

An app is built for one Firebase project and can be reached by that project's server alone. The build takes the project's `google-services.json`: see [Building the Android app](/development/android#with-push-notifications). An app built without one works, without notifications.

### How the app subscribes

The app tells the server its registration token, the name Firebase knows that copy of the app by. Saying a token proves nothing, so the server sends a code to it through Firebase, and saves the subscription when the app sends the code back: only the phone with that token gets the code. So nobody who has learnt someone's token can have their own notifications shown on that phone. Codes are limited: one person gets one every ten seconds and three for one phone in ten minutes, and one phone is sent twenty in ten minutes whoever asks, so that asking for a phone that isn't yours neither floods it nor, short of many accounts doing it together, keeps its owner from subscribing. When another person signs in on the phone, the subscription moves to them the same way.

### What is sent through Firebase

The same message a browser gets: the notification's title and text, the task's number, and which buttons to show. Web push encrypts that for the browser; a message through Firebase is encrypted on its way, but Google's servers can read it. That is the price of notifications on an Android phone without the app running.

### Check it

`GET /api/v2/push/key` names the project in `fcm_project` once the file was read. With the app subscribed, **Send a test** reaches it as it reaches a browser.
