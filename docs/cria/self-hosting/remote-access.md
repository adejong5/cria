# Remote access

<Status />

To use Cria away from home, and for the Android app and browser notifications to work at all, it needs to be reachable over HTTPS.

## What you need

- **A reverse proxy** in front of Cria that handles HTTPS, such as Caddy, Traefik or nginx. It forwards requests to Cria on port `3456`, which should only listen on the proxy's machine or private network, never directly on the internet.
- **A way in from outside**, such as a tunnel service or a forwarded port.
- **`VIKUNJA_SERVICE_PUBLICURL`** set to the address people will use, like `https://cria.example.com/`.

## Things to keep in mind

- **Close sign-ups first.** Set `VIKUNJA_SERVICE_ENABLEREGISTRATION` to `false` before Cria is reachable from outside, so strangers can't create accounts. See [Install with Docker](/self-hosting/install#close-sign-ups).
- **Browser notifications need HTTPS.** Browsers won't allow web push from a plain `http://` address, except on `localhost`.
- **Let the API through.** If you put an access gate (a login page in front of the whole site) on your proxy or tunnel, leave `/api/` open. The Android app talks to the API directly and can't get past a login page. Cria has its own login.
- **Keep the helpers private.** Ollama and the speech-to-text server don't need to be reachable from outside. Only the Cria server talks to them.
- **Websockets.** Cria uses them for live updates, so make sure your proxy passes them through.

## Example: Caddy

```text
cria.example.com {
	reverse_proxy localhost:3456
}
```

Caddy gets and renews the HTTPS certificate on its own.
