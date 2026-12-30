# Building the Android app

<Status />

The Android app wraps the new web app (`web-next/`) with [Capacitor](https://capacitorjs.com), so there's one codebase for web and phone.

What the first version has: push notifications through Firebase Cloud Messaging, with *Done* and *Snooze* on them, and Android's own microphone permission for voice input. A share target and a home-screen widget are left for later.

## Building the app

You need Node 24 or later, a JDK 21 and the Android SDK (`ANDROID_HOME` set). Gradle fetches the SDK parts it needs.

```sh
cd web-next
pnpm install
pnpm run app:apk     # builds the web app, syncs it into android/, builds a debug APK
```

The APK is `web-next/android/app/build/outputs/apk/debug/app-debug.apk`. Install it with `adb install -r` on a phone with USB debugging on, or copy it over. It is a debug build, signed with a key of the computer that built it: Android won't install it over a build from another computer. Every pull request that touches the app builds one too (the `android` job), kept for a week as the artifact `cria-debug-apk`.

`pnpm run app:sync` alone does the first two steps, for when you build from Android Studio (open `web-next/android`). It also writes the Gradle files that name the Capacitor plugins. Those are not in the repository, so a fresh clone has to be synced once before Gradle can read the project.

## The Android project

`web-next/android/` is the project Capacitor's CLI made (`cap add android`), with these changes:

- **The app's ID** is `app.cria.android`. Android tells apps apart by it: a build with another ID is another app, with its own sign-in.
- **The icon and the start screen** are drawn from `public/favicon.svg` as a vector (`res/drawable/ic_launcher_foreground.xml`) on the brand green. There are no pictures in fixed sizes: every Android the app runs on (8 and later) draws icons from layers.
- **The link back from signing in**: the main activity opens for `vikunja-cria://signed-in` (`AndroidManifest.xml`).
- **The link back from linking a Google account**: `vikunja-cria://google-linked`, in the same way. It carries nothing. The app begins no linking itself (`src/app/linking.ts`): the server ties a linking to the browser it began in with a cookie, and can't tell the app's browser tab from the browser of someone who was sent a consent screen. So the app opens the server's own Google Calendar page, where the person is signed in to the server in the browser, and that page links back.
- **The microphone.** The manifest asks for `RECORD_AUDIO` and `MODIFY_AUDIO_SETTINGS`. The web app records as it does in a browser (`getUserMedia`, `src/tasks/recorder.ts`); Capacitor turns the page's request into Android's own permission question, the first time the mic button is pressed. A refusal is remembered by Android, and the app then says where to allow it again.
- **Nothing is backed up.** The app keeps the server's address and a sign-in, and neither is copied to a cloud backup or to a new phone (`allowBackup`, `res/xml/data_extraction_rules.xml`).
- **The version** comes from the build: `./gradlew assembleDebug -PcriaVersionName=1.2.3 -PcriaVersionCode=1020399`. The code is the number Android compares to tell an update; [a release](#a-release) makes it from its tag, and a build of your own that is to install over a release needs one at least as high.
- The template's example tests, its splash pictures and its file provider (which shared the whole of external storage, for plugins the app doesn't have) are gone.
- **Native code** of the app's own is Java, in `app/src/main/java/app/cria/android/`. What needs no phone is tested on the computer: `./gradlew testDebugUnitTest` (`app/src/test/`), which CI runs before it builds the APK.
- **Gradle itself** is checked: the wrapper names the SHA-256 of the distribution it downloads (`gradle-wrapper.properties`), and CI checks the wrapper jar against the ones Gradle published.
- **What Gradle downloads** is checked too: `gradle/verification-metadata.xml` records the SHA-256 of every plugin and library the builds take, and Gradle refuses one whose content is another. The pnpm lockfile does the same for the web side.

  After changing a version (in `variables.gradle`, a `build.gradle`, or a Capacitor plugin in `package.json`), record the new ones. Use a Gradle home that is empty, or Gradle leaves out what it already had:

  ```sh
  GRADLE_USER_HOME="$(mktemp -d)" ./gradlew --write-verification-metadata sha256 \
      testDebugUnitTest assembleDebug assembleRelease
  ```

  Then read the diff: it should name the versions you changed, and what they brought along, and nothing else. The file is what a release is checked against, so a line in it is a statement that this content is the right one. Entries of versions no longer used can be deleted.

  Two things are written by hand. `aapt2` comes as one jar for each of Linux, macOS and Windows, and Gradle records only the one for the system it runs on: the other two are in the file with where they were read from, and need the same when the Android Gradle plugin's version changes (a build on that system says which hash it found). And sources and documentation jars, which only an IDE fetches, are trusted without a hash.

The JavaScript that talks to the native side is `web-next/src/app/shell.ts`, loaded only by the app build and at work only inside the app:

- `openOutside()` opens the server's site in a browser tab on top of the app (Capacitor's Browser plugin, a Custom Tab), with the person's own browser behind it.
- The link a sign-in comes back with is turned into the app's page `/signed-in`, once, also when the link started the app. The link back from linking a Google account leads to the Google Calendar page.
- The back button goes back a page, and from the first page puts the app in the background.

## With push notifications

The app gets its notifications through Firebase Cloud Messaging, from a server that signs in to the same Firebase project ([Push notifications](/self-hosting/push#android)). A build is for one project:

1. In the Firebase console, in the project the server uses, add an Android app with the package name `app.cria.android` (or your own ID, if you changed it).
2. Download its `google-services.json` and put it in `web-next/android/app/`. Git ignores it there. It holds no secret a server would need, but it names your project, so it stays out of the repository.
3. Build as before. Gradle applies Google's plugin when the file is there, and says so in its log when it isn't.

Without the file the app builds and works, and its settings say that it was made without push notifications.

How it works, in `app/src/main/java/app/cria/android/`:

- **Subscribing** (`Pushes`, `CriaApi`). When the person turns notifications on, the app asks Android for the permission (Android 13 and later), gets its registration token from Firebase, and tells the server. The server sends a code to that token through Firebase; the app sends it back, and is subscribed. The app registers with Firebase only then: until notifications are turned on it has no token.
- **Receiving** (`MessagingService`). The server sends data messages, so Android hands every one to the app, running or not, and the app draws the notification itself (`Notes`): that is what lets a reminder have buttons. A message for someone other than whoever is signed in is dropped. `PushMessage` reads the server's message as the web app's service worker does (`src/worker/message.ts`); keep the two alike.
- **Done and Snooze** (`ActionReceiver`) are requests to the server's API, made with the sign-in the native part keeps (`Session`), inside the ten seconds Android gives a receiver.
- **Tapping** opens the app with `vikunja-cria://open?path=…&key=…`, sent to the app's own activity by name. Any app on the phone can send the app such a link, so the pages (`openedBy` in `src/app/push.ts`, `setupShell`) follow one only when it carries the key the native part made for its own notifications (`PushStore.tapKey`), and only to where a notification leads: a task, the list of notifications, or their settings.
- **The pages are told** when something changed outside them (`NativePlugin.changed`), and ask the server again.

What needs no phone is tested on the JVM (`PushMessageTest`, `CriaApiTest`); what a notification looks like, and that Android delivers one, has to be tried on a phone with a Firebase project.

## A release

A tag of a Cria release builds the app too (`.github/workflows/cria-image.yml`), from the tagged commit, with the tag's version, and attaches it to the GitHub release as `cria-<version>.apk` with its SHA-256 beside it. Two jobs do it:

- **`apk-build`** runs the project's build and makes an unsigned APK. It can change nothing in the repository and never sees the key: a build runs every plugin and library it takes, and none of that should be near the key.
- **`apk-sign`** runs no code of the project. It takes that APK, signs it, checks that the signature is the release key's, and attaches it.

What they go by:

- **The version code**, the number Android compares to tell an update, comes from the tag (`ci.sh apk-version-code`): `X.Y.Z` is `X·1000000 + Y·10000 + Z·100 + 99`, and its beta `N` ends in `N` instead of `99`, so every release is above its betas and below the next version's.
- **The key** is held by a GitHub *environment* named `android-release`, not by the repository, so only the signing job gets it. In the repository's settings, under **Environments**, make `android-release` and give it:

  | Environment secret | What it is |
  | --- | --- |
  | `CRIA_ANDROID_KEYSTORE` | The keystore file, base64-encoded (`base64 -w0 release.jks`) |
  | `CRIA_ANDROID_KEYSTORE_PASSWORD` | The keystore's password |
  | `CRIA_ANDROID_KEY_ALIAS` | The key's name in the keystore |
  | `CRIA_ANDROID_KEY_PASSWORD` | The key's password |

  **Before the key goes in**, narrow who can reach it, in this order:

  1. Under the environment's **Deployment branches and tags**, allow only tags named `cria-v*`.
  2. Add yourself as a **required reviewer**, so each release's signing waits for a yes.
  3. Make a tag ruleset that lets only maintainers create `cria-v*` tags.
  4. Only then add the four secrets.

  The workflow can't set or check these: they are settings of the repository. Without them, anyone who can push a branch can write a workflow that names the environment and reads the key.

  Without the keystore secret (a fork, say) the release is made without an APK, and the job says so.
- **Whose signature it is** is checked before anything is attached: the repository *variable* `CRIA_ANDROID_CERT_SHA256` holds the SHA-256 of the key's certificate (`keytool -list -v -keystore release.jks`, or what the job prints as "Signed by the certificate"). It is no secret. A release signed by any other key fails instead of being published.
- **Firebase**: the repository secret `CRIA_ANDROID_GOOGLE_SERVICES`, optional, is the content of the project's `google-services.json`, for the build job. Without it the APK has no push notifications.
- **What the signature says**: which key signed the APK. What went into it is checked by the build: every library and plugin has to be the one recorded (see above), and the build fails otherwise.
- **Keep the key.** Android installs an update only over an app signed with the same key. A lost key means every phone has to uninstall and install anew. Make one with `keytool -genkeypair -keystore release.jks -alias cria -keyalg RSA -keysize 4096 -validity 10000`, and keep the file and its passwords somewhere safe outside the repository. Git ignores `*.jks` and `*.keystore` in `web-next/android`.
- **Signing a build of your own**: Gradle signs a release when the environment names a keystore, `CRIA_KEYSTORE_FILE` (its path), `CRIA_KEYSTORE_PASSWORD`, `CRIA_KEY_ALIAS` and `CRIA_KEY_PASSWORD`, then `./gradlew assembleRelease -PcriaVersionName=1.2.3 -PcriaVersionCode=1020399`. Without them `assembleRelease` leaves an unsigned APK, which no phone installs.

## A server on your computer

The app's pages come over https (`https://localhost`, inside the app), so the browser inside it won't talk plain http to a server, and Android itself forbids plain http too. The server screen says so when it is given an `http://` address. A release build therefore needs a server with https.

A **debug** build makes one exception, for the device itself (`app/src/debug/`). That is how to try the app against a server on your computer, with a phone on USB or an emulator:

```sh
adb reverse tcp:3456 tcp:3456    # the phone's localhost:3456 is your computer's
```

Then give the app `http://localhost:3456` as its server. A release build is refused that address by Android itself, and its server screen says so. The sign-in page opens in the phone's browser at the same address, and comes back to the app.

## The app build of the web app

The app carries the web app inside it: its pages are not served by a Cria server. `web-next` has a second build for that, which `app:sync` runs for you:

```sh
cd web-next
pnpm run build:app   # into dist-app/, with VITE_CRIA_APP=1
```

`IN_APP` (`src/app/mode.ts`) is true in that build and false in the one the server serves. The server's build has the app's screens and sign-in as files of their own, which it never asks for. What differs:

- **Which server.** The first screen asks for the server's address (`src/pages/app/ServerPage.vue`) and keeps it on the device. The address is checked by asking it for `/api/v2/cria/info`, which a Cria server refuses with "sign in first" in the server's own words (a numbered error in JSON). A server without that route says "not found", and a login page or basic auth in front of a site refuses in words of its own, so neither is taken for a Cria server. Every API call then goes there (`knownOrigin()` in `src/app/server.ts`).
- **Signing in.** The server's refresh cookie is `SameSite=Lax`, so it never reaches the app. The app signs in the way native apps do, with the OAuth 2.0 authorization code flow with PKCE that upstream's server has (`src/app/signIn.ts`). It opens the server's own site in a browser at `/oauth/authorize`; the person signs in there, by password, codes or OpenID, and agrees (`src/pages/auth/AppSignInPage.vue`, a page of the normal build); the browser comes back to the app's link, `vikunja-cria://signed-in`, with a code; the app swaps the code for a token and a refresh token at `/api/v2/oauth/token`. The refresh token is kept on the device with the server it belongs to, swapped for a new one each time it is used, and forgotten when the app is turned to another server.
- **Who keeps the sign-in.** On a phone, the app's native part does (`android/app/src/main/java/app/cria/android/Session.java`, reached from the pages through the plugin `CriaNative`, `src/app/native.ts`). The server takes each token that continues a sign-in once, and a notification's buttons have to work while no page is open, so one place holds it and both ask there. It is kept in the app's own preferences, which only the app reads and which are in no backup. In a browser (development and the tests) the page keeps it itself.
- **Pages the app doesn't have.** Addresses that belong to the classic app open on the server's site, in a browser.
- **Push.** Web push is off in the app build: the app gets its pushes through Firebase, in its native part (below). To the pages that part is what a browser's push is (`src/app/push.ts`, made known to `src/notifications/device.ts` when the app starts), so the settings page and the rest ask one thing in both.

On the server, two things are there for the app:

- Its origin, `https://localhost`, is let in beside `cors.origins`, without the allowance for credentials that the origins named there get: the app sends none (`pkg/routes/cria_cors.go`).
- A sign-in by the client `cria-app` with the code sent to the app's link lasts as long as one with "stay signed in" ticked (`service.jwtttllong`, 30 days without use by default), where other OAuth clients get three days (`pkg/cria/app`).

`cria.app.disabled` turns both off.

## Trying the app build in a browser

The app build runs in a browser too, served from another origin than the server, which is how the end-to-end tests run it (`e2e/app.*.spec.ts`, the `app` project):

```sh
cd web-next
pnpm run build:app
pnpm run preview:app
```

Open `http://127.0.0.1:3479` and give it the address of a Cria server on the same machine. Served from `http://127.0.0.1` or `http://localhost`, the sign-in comes back to a page of the build (`/signed-in`) in place of the app's link, because that is the only web address the server sends a code to. Upstream's default `cors.origins` lets those origins in.


A second project, `inapp`, runs the build under the origin it has inside the app, `https://localhost` (`e2e/inapp.*.spec.ts`, served by `e2e/serveInApp.mjs` with a certificate made for the run). That is where the server's answer to the app's own origin is tested: let in, without the allowance for credentials. The app's native part is not in either: where it would take the link a sign-in comes back with, the test does.