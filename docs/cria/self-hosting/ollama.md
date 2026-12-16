# Ollama

<Status milestone="ai" />

Cria's AI features call a language model through [Ollama](https://ollama.com). You run Ollama yourself, on any machine on your network that has the GPU for it.

## What Cria asks the model to do

- **Dictated tasks:** turn a sentence into a task, as structured JSON that Cria checks field by field before showing you a preview.
- **Questions:** answer questions about your tasks by calling read-only search tools. The model only sees tasks the person asking can see.
- **Finding a time:** rank free slots that Cria's own code has already worked out from calendars and tasks.
- **Grocery departments:** pick a department from a store's list, when Cria doesn't already remember one for that item.

## Choosing a model

Pick a model that handles **JSON schema output** and **tool calling** well, and that fits in your GPU's memory with room for a context of around 32k tokens. A mid-size model in the 8B to 14B range is a good starting point for a household. Cria turns off the model's "thinking" mode for speed.

## Connecting Cria

Set Ollama's URL and the model name in [Cria settings](/self-hosting/cria-settings). Keep Ollama on your local network: only the Cria server needs to reach it.

If Ollama is down, everything except the AI features keeps working, including the quick-add bar.
