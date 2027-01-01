# Cria configuration

Cria is configured like Vikunja: a `config.yml`, or environment variables. All of
upstream's options apply unchanged
([Vikunja's config docs](https://vikunja.io/docs/config-options)).

Cria's own options live under the `cria` key. Each can also be set through an
environment variable: `VIKUNJA_`, then the key path in capitals with `.` replaced
by `_`. For example, `cria.push.vapid.publickey` is
`VIKUNJA_CRIA_PUSH_VAPID_PUBLICKEY`.

Site-specific values (URLs, keys, store names) are always configuration, never
code. Secrets are best passed as environment variables or files from the
deployment, not written into `config.yml`.

## Options

Each option is added to this table by the change that introduces it.

| Key | Default | What |
| --- | --- | --- |
| `cria.ai.url` | empty | The address of your [Ollama](self-hosting/ollama.md) server, like `http://ollama:11434`. The AI features are on once this and the model are set. Keep it on your local network: only the Cria server calls it. |
| `cria.ai.model` | empty | The name of the model to ask, as Ollama lists it. There is no default: which model fits is up to your hardware. |
| `cria.ai.contextsize` | `8192` | How many tokens of context to ask the model for (`num_ctx`). It is always asked for: what a model server gives by itself can be too small for what Cria tells the model. Where something else uses the same model, name the size it asks for. A size under 4096 is too small for what Cria tells the model: it is logged, and 4096 is asked for. |
| `cria.ai.timeout` | `120` | How many seconds one answer may take, waiting its turn included. A model that isn't in memory has to be loaded first. |
| `cria.ai.background.quiet` | `10` | How many minutes nobody must have asked the model before the server gives it work of its own, which nobody waits for. Someone who has just asked is likely to ask again. Such work is done one piece at a time, and dropped the moment a person asks. |
| `cria.ai.background.disabled` | `false` | Set to `true` to have the server give the model no work of its own. The model is then asked only when a person asks. |
| `cria.ai.estimates.enabled` | `false` | Set to `true` to have the model estimate how long every open task takes, as work of the server's own. It is off unless you set it: the model is then told the title, notes, list and labels of everyone's open tasks, also of people who never use the AI features. Each person can turn it off in their settings for the tasks they make. The app starts from the estimate where a task is given a time. |
| `cria.ai.speechurl` | empty | The address of your [speech-to-text server](self-hosting/whisper.md), like `http://speech:8000`. The microphone shows once this and the speech model are set. Keep it on your local network: only the Cria server calls it. |
| `cria.ai.speechmodel` | empty | The name of the speech model, as the speech-to-text server knows it. |
| `cria.ai.speechlanguage` | empty | Optional: the language people speak, as a two-letter code like `en`. Left empty, the speech model tells the language itself, which can go wrong for a few words. |
| `cria.app.disabled` | `false` | Set it to `true` if nobody uses the Android app with this server. The server then does nothing for the app: its origin, `https://localhost`, is not let in beside `cors.origins`, and a sign-in of the app lasts as any other OAuth client's. |
| `cria.todoist.wait` | `30` | How many minutes in all one [Todoist import](self-hosting/todoist.md) may wait when Todoist has too many requests. Todoist takes only so many in a quarter of an hour, and an account with thousands of finished tasks needs several of those. The server runs one import at a time, so a long wait holds up everyone else's: raise it for the import of a large account, like `180`. |
| `cria.todoist.again` | `false` | Whether a Todoist account that was imported before may be [imported](self-hosting/todoist.md) again. Unless it is `true`, a second import of the same account, by anyone, ends without bringing anything: all its lists would come a second time, among the others. Set it for the one import, and take it away again. |
| `cria.google.clientid` | empty | The ID of your Google OAuth client, see [Google Calendar setup](google.md). Linking Google accounts is on once this, the secret, the encryption key and `service.publicurl` are set. |
| `cria.google.clientsecret` | empty | The OAuth client's secret. Pass it as `VIKUNJA_CRIA_GOOGLE_CLIENTSECRET` from the deployment. |
| `cria.google.encryptionkey` | empty | The key stored Google tokens are encrypted with: 32 random bytes as base64 (`openssl rand -base64 32`). A secret, and one to keep: tokens stored with it can't be read with another. |
| `cria.push.vapid.publickey` | empty | The public half of the VAPID key pair for [push notifications](self-hosting/push.md). Push is on once both halves are set and there is a subject. |
| `cria.push.vapid.privatekey` | empty | The private half. A secret: pass it as `VIKUNJA_CRIA_PUSH_VAPID_PRIVATEKEY` from the deployment. |
| `cria.push.vapid.subject` | `service.publicurl`, if it is `https` | Who runs this server, for the browsers' push services: a `mailto:` address or an `https:` URL. Push services refuse anything else, so push stays off (with a line in the log) when this is unset and the public URL is not `https`, or when it is set to something else. Set a `mailto:` address if your public URL is not reachable from the internet. |
| `cria.push.fcm.credentialsfile` | empty | The path of the service-account file of your Firebase project, for [notifications in the Android app](self-hosting/push.md#android). The path, not the file's content: the file holds a private key, so keep it where only the server reads it. It is read once, within a minute of the server's start. Without it the Android app gets no push notifications. |

## Signing in with OpenID Connect

Set up providers as upstream describes (`auth.openid`). The address to register
at the provider as the redirect URI is the one upstream uses:

```
<service.publicurl>auth/openid/<provider key>
```

Cria's app signs in at that address. The classic app, which is served under
`/classic`, uses `<service.publicurl>classic/auth/openid/<provider key>`: register
that one as well if people link a provider to an existing account from the
classic app's settings.

## For contributors

- Read options with upstream's `config.Key`, for example
  `config.Key("cria.push.vapid.publickey").GetString()`. Read them at request or startup
  time, never in `init()`, which runs before the config is loaded.
- Don't add Cria options to upstream's `config-raw.json`. That would edit an
  upstream file, and `config.yml.sample` is generated from it.
- An option that turns a feature on or off is checked in the handlers, which
  refuse requests while the feature is off. The routes always register: the
  OpenAPI document and the generated client are built with the default config,
  so a route registered only when enabled would be missing from them.
