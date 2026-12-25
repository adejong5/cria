# Remote access

<Status />

To use Cria away from home, and for browser notifications (and, once there is one, the Android app) to work at all, it needs to be reachable over HTTPS.

## What you need

- **A reverse proxy** in front of Cria that handles HTTPS, such as Caddy, Traefik or nginx. It forwards requests to Cria on port `3456`, which should only listen on the proxy's machine or private network, never directly on the internet.
- **A way in from outside**, such as a tunnel service or a forwarded port.
- **`VIKUNJA_SERVICE_PUBLICURL`** set to the address people will use, like `https://cria.example.com/`.

## Things to keep in mind

- **Close sign-ups first.** Set `VIKUNJA_SERVICE_ENABLEREGISTRATION` to `false` before Cria is reachable from outside, so strangers can't create accounts. See [Install with Docker](/self-hosting/install#close-sign-ups).
- **Browser notifications need HTTPS.** Browsers won't allow web push from a plain `http://` address, except on `localhost`.
- **Let the API through.** If you put an access gate (a login page in front of the whole site) on your proxy or tunnel, leave `/api/` open. Calendar apps, scripts and the planned Android app talk to the API directly and can't get past a login page. Cria has its own login.
- **Cria's app can't be shown inside another page.** The server tells browsers not to load it in a frame, such as a web page card on a dashboard, because a page that frames it could trick someone into pressing a button in it. Link to it instead. The classic app under `/classic` is as upstream ships it.
- **Leave CORS on for the Android app.** The app's pages live in the app, not on your server, so its requests come from another origin (`https://localhost`, which is the app itself). Cria lets that origin in as long as `cors.enable` is on, which it is unless you turned it off. That origin is the same for every Android app built the way Cria's is, so if nobody uses the app, you can shut it out with [`cria.app.disabled`](/config). A proxy in front must pass the `Origin` header and `OPTIONS` requests through to Cria.
- **Keep the helpers private.** Ollama and the speech-to-text server don't need to be reachable from outside. Only the Cria server talks to them.
- **Websockets.** The classic app under `/classic` uses them for live notifications, so let your proxy pass them through. Cria's own app doesn't need them.

## Example: Caddy

```text
cria.example.com {
	reverse_proxy localhost:3456
}
```

Caddy gets and renews the HTTPS certificate on its own.
