# Push notifications setup

## Web push

<Status milestone="backend" />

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

The Android app gets notifications through Firebase Cloud Messaging. Firebase is used only to deliver them, and its free tier is plenty.

1. Create a Firebase project and add an Android app to it.
2. Download the service account key for the server, and `google-services.json` for the app build.
3. Point Cria's settings at the service account key.

The exact settings are added here when this feature lands.
