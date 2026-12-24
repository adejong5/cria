# Speech-to-text

<Status />

In the `0.4.0` betas for now, not yet in `latest`. See [image tags](/self-hosting/install#image-tags).

When someone taps the mic, Cria records a short clip and sends it to a speech-to-text server on your network, which turns it into text. Where you also run a [language model](/self-hosting/ollama), that text is then [read as a task](/guide/voice-and-ai). Without one, it goes in the add bar as if it was typed.

Cria works with any server that speaks the transcription API OpenAI made common: `POST /v1/audio/transcriptions`. Servers built on [faster-whisper](https://github.com/SYSTRAN/faster-whisper) do, and so you can swap one for another. With each clip it sends the names of the speaker's lists as that API's `prompt`, which helps the model write a list's name the way it is spelled.

## Where to run it

Whisper's small models run well on a CPU, turning a 5 to 10 second clip into text in a second or two on a modern processor. That means it doesn't need to share a graphics card with Ollama. Any always-on machine with a few spare cores will do.

## An example

[Speaches](https://speaches.ai) is one such server. As a Compose service, on a processor alone:

```yaml
services:
  speech:
    # Name a release and not "latest": this service hears what people say.
    image: ghcr.io/speaches-ai/speaches:<version>-cpu
    restart: unless-stopped
    volumes:
      - speech-models:/home/ubuntu/.cache/huggingface/hub
    # No ports: only the Cria server calls it, over the Compose network.

volumes:
  speech-models:
```

It listens on port 8000. Put a release from that project's releases in place of `<version>`, and move to a newer one on purpose. Download a speech model once, as [its documentation](https://speaches.ai/usage/speech-to-text/) describes; `Systran/faster-distil-whisper-small.en` is a small one for English. Check that documentation for the current image and commands: they are that project's, and change with it.

## Connecting Cria

| Setting | Environment variable | What |
| --- | --- | --- |
| `cria.ai.speechurl` | `VIKUNJA_CRIA_AI_SPEECHURL` | The server's address, like `http://speech:8000` |
| `cria.ai.speechmodel` | `VIKUNJA_CRIA_AI_SPEECHMODEL` | The speech model's name, as that server knows it |
| `cria.ai.speechlanguage` | `VIKUNJA_CRIA_AI_SPEECHLANGUAGE` | Optional: the language people speak, like `en` |

The mic shows in the add bar once the address and the model are set. See [Cria settings](/self-hosting/cria-settings) for where settings go.

To check the speech server by itself, send it a recording:

```sh
curl -s http://speech:8000/v1/audio/transcriptions -F "file=@audio.wav" -F "model=<the model's name>"
```

## How the audio travels

1. The app records the clip in the browser: up to a minute.
2. It uploads the clip to the Cria server.
3. Cria passes it on to the speech-to-text server over your local network. Clips go one at a time.
4. The text comes back to the app.

The app never talks to the speech-to-text server itself, so that server can stay private. Cria doesn't keep the clip, and writes neither the clip nor the text to its log.

A browser only lets a page use the microphone over HTTPS (or on `localhost`), so Cria has to be served that way for the mic to work.

## When it's out of reach

Cria says so in the add bar, and the task can be typed instead.

<Status milestone="android" />

On Android, the phone's own speech recognizer can stand in if your server can't be reached.
