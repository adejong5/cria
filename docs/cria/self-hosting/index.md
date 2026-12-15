# How it fits together

Cria is one server plus a couple of optional helpers on your network.

```text
 Browser / Android app
          │
          ▼
   Reverse proxy (HTTPS)
          │
          ▼
   Cria server ──────────► Database (SQLite, PostgreSQL or MySQL)
     │    │    │
     │    │    └─────────► Google Calendar     (optional)
     │    └──────────────► Speech-to-text      (optional, Step 4)
     └───────────────────► Ollama              (optional, Step 4)
```

## The Cria server

<Status />

A single Go binary, or a Docker image, that serves both the API and the web app. It's Vikunja's server with Cria's additions under `/api/v2`. Everything else talks to it, and only it talks to the helpers.

## Database

<Status />

SQLite is fine for a household. PostgreSQL and MySQL work too.

## Ollama

<Status milestone="ai" />

Runs the language model for dictating tasks, answering questions and finding times. It needs a machine with a decent GPU. Cria reaches it by a URL in its config, and it can stay on your local network. See [Ollama](/self-hosting/ollama).

## Speech-to-text

<Status milestone="ai" />

A Whisper server turns voice clips into text. It's light enough to run on a CPU, so it can sit on a different machine from Ollama and leave the GPU to the language model. See [Speech-to-text](/self-hosting/whisper).

## Google Calendar

<Status milestone="backend" />

Optional. Needs a Google Cloud OAuth client. See [Google Calendar setup](/self-hosting/google-calendar).

## Push notifications

<Status milestone="backend" />

Web push needs only a key pair in Cria's config. The Android app also needs a free Firebase project. See [Push notifications setup](/self-hosting/push).
