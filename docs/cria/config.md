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
| `cria.push.vapid.publickey` | empty | The public half of the VAPID key pair for [push notifications](self-hosting/push.md). Push is on once both halves are set. |
| `cria.push.vapid.privatekey` | empty | The private half. A secret: pass it as `VIKUNJA_CRIA_PUSH_VAPID_PRIVATEKEY` from the deployment. |
| `cria.push.vapid.subject` | `service.publicurl` | Who runs this server, for the browsers' push services: a `mailto:` address or an `https:` URL. Some push services refuse a subject that isn't a real, public address, so set a `mailto:` address if your public URL is not reachable from the internet. |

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
