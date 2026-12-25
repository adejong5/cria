# Building the Android app

<Status milestone="android" />

The Android app wraps the new web app (`web-next/`) with [Capacitor](https://capacitorjs.com), so there's one codebase for web and phone.

What the first version has: push notifications through Firebase Cloud Messaging, with *Done* and *Snooze* on them, and Android's own microphone permission for voice input. A share target, the phone's own speech recognizer as a fallback, and a home-screen widget are left for later.

The Android project, signing and the Firebase config are added here as they are built. What is there so far is the web app's side of it.

## The app build of the web app

The app carries the web app inside it: its pages are not served by a Cria server. `web-next` has a second build for that:

```sh
cd web-next
pnpm run build:app   # into dist-app/, with VITE_CRIA_APP=1
```

`IN_APP` (`src/app/mode.ts`) is true in that build and false in the one the server serves. The server's build has the app's screens and sign-in as files of their own, which it never asks for. What differs:

- **Which server.** The first screen asks for the server's address (`src/pages/app/ServerPage.vue`) and keeps it on the device. The address is checked by asking it for `/api/v2/cria/info`, which a Cria server refuses with "sign in first" in the server's own words (a numbered error in JSON). A server without that route says "not found", and a login page or basic auth in front of a site refuses in words of its own, so neither is taken for a Cria server. Every API call then goes there (`knownOrigin()` in `src/app/server.ts`).
- **Signing in.** The server's refresh cookie is `SameSite=Lax`, so it never reaches the app. The app signs in the way native apps do, with the OAuth 2.0 authorization code flow with PKCE that upstream's server has (`src/app/signIn.ts`). It opens the server's own site in a browser at `/oauth/authorize`; the person signs in there, by password, codes or OpenID, and agrees (`src/pages/auth/AppSignInPage.vue`, a page of the normal build); the browser comes back to the app's link, `vikunja-cria://signed-in`, with a code; the app swaps the code for a token and a refresh token at `/api/v2/oauth/token`. The refresh token is kept on the device with the server it belongs to, swapped for a new one each time it is used, and forgotten when the app is turned to another server.
- **Pages the app doesn't have.** Addresses that belong to the classic app open on the server's site, in a browser.
- **Push.** Web push is off in the app build. The app gets its pushes through Firebase.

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
