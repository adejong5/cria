# Cria settings

<Status milestone="backend" />

Cria's own settings live under `cria.*` in `config.yml`, separate from [Vikunja's settings](/self-hosting/configuration). As environment variables they start with `VIKUNJA_CRIA_`, so `cria.push.vapid.publickey` becomes `VIKUNJA_CRIA_PUSH_VAPID_PUBLICKEY`.

Each Step 2 feature adds its keys here as it's built.

| Area | Keys | Page |
| --- | --- | --- |
| Push notifications | `cria.push.vapid.*` | [Push notifications setup](/self-hosting/push) |
| Google Calendar | `cria.google.*` | [Google Calendar setup](/self-hosting/google-calendar) |
| Ollama | URL and model | [Ollama](/self-hosting/ollama) |
| Speech-to-text | URL | [Speech-to-text](/self-hosting/whisper) |

External services are always set by URL here, never hard-coded.
