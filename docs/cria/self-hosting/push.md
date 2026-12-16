# Push notifications setup

## Web push

<Status milestone="backend" />

Browser notifications use the standard Web Push protocol with your own VAPID key pair. No outside account is needed.

1. Generate a key pair, for example with:

   ```sh
   npx web-push generate-vapid-keys
   ```

2. Put both keys in [Cria settings](/self-hosting/cria-settings) under `cria.push.vapid.*`.
3. Make sure Cria is served over HTTPS. See [Remote access](/self-hosting/remote-access).

Keep the private key secret. If you change the keys, everyone needs to allow notifications again.

## Android

<Status milestone="android" />

The Android app gets notifications through Firebase Cloud Messaging. Firebase is used only to deliver them, and its free tier is plenty.

1. Create a Firebase project and add an Android app to it.
2. Download the service account key for the server, and `google-services.json` for the app build.
3. Point Cria's settings at the service account key.

The exact settings are added here when this feature lands.
