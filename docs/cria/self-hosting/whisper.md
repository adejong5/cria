# Speech-to-text

<Status milestone="ai" />

When you tap the mic, Cria records a short clip and sends it to a [faster-whisper](https://github.com/SYSTRAN/faster-whisper) server on your network, which turns it into text. That text then goes to the [task parser](/guide/voice-and-ai).

## Where to run it

Whisper's small English model runs well on a CPU, turning a 5 to 10 second clip into text in a second or two on a modern processor. That means it doesn't need to share a GPU with Ollama. Any always-on machine with a few spare cores will do.

## How the audio travels

1. The app records the clip in the browser or on the phone.
2. It uploads the clip to the Cria server.
3. Cria forwards it to the speech-to-text server over your local network.
4. The text comes back and goes to the task parser.

The app never talks to the speech-to-text server directly, so it can stay private.

## Connecting Cria

Set the speech-to-text server's URL in [Cria settings](/self-hosting/cria-settings).

## When it's out of reach

On Android, the phone's own speech recognizer can stand in if your server can't be reached.
