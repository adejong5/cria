# Ollama

<Status />

Cria's AI features call a language model through [Ollama](https://ollama.com). You run Ollama yourself, on any machine on your network that has the GPU for it.

## What Cria asks the model to do

- **Reading a task:** turn a sentence into a task, as structured JSON that Cria checks field by field before showing a preview.
- **Grocery departments:** pick a department from a store's list, when Cria doesn't already remember one for that item.
- **Questions:** answer questions about your tasks by calling read-only search tools. The model only sees tasks the person asking can see. This needs a model that takes tools: `ollama show <model>` lists `tools` among its capabilities.
- **Finding a time:** pick, among the free times that Cria's own code has worked out from calendars, tasks and people's hours, the ones that suit a task.
- **How long tasks take:** estimate a length for every open task, from its title, notes, list and labels. Only when you set `cria.ai.estimates.enabled` to `true`: nobody asks for these, so the model is then told of everyone's open tasks, also of people who never use the AI features. The server does it by itself, one task at a time, while nobody has asked the model for ten minutes, and stops the moment someone does. Each person can turn it off for the tasks they make, in their settings. The app starts from the estimate where a task is given a time.

## Choosing a model

Cria is built for one consumer graphics card with around 12 to 16 GB of memory. Pick a model that:

- does **JSON schema output** and **tool calling** (Ollama lists these as a model's capabilities),
- fits in your card's memory together with a context of at least 8k tokens. What Cria asks is made to fit in that; a larger context does no harm.

Mid-size models of the common families, such as Qwen and Gemma, in the 8B to 14B range are a good place to start. Cria turns off the model's "thinking" for speed and asks at temperature 0.

There is no default model. Cria asks one question at a time, so several people asking at once wait their turn instead of slowing each other down. Each person has one place in that line, however much they ask at once.

### Comparing models

Cria's repository has tests that run against a real model. Each AI feature brings its own set with it: what a person would type or say, and what should come of it. Run them against your Ollama to see how a model does, and to compare two:

```sh
CRIA_AI_LIVE_URL=http://127.0.0.1:11434 CRIA_AI_LIVE_MODEL=<model> go test ./pkg/cria/... -run Live -v
```

Add `CRIA_AI_LIVE_CONTEXT=<tokens>` to run them with the context size your server will use. On a small server, `CRIA_AI_LIVE_BATCH=25` pauses for half a minute after every 25 sentences, and `CRIA_AI_LIVE_PART=1-25` asks only that part of the set. Both are for the sentence set.

Each test ends with a `SCORE` line that says how much the model got right, and a `WRONG` line for each miss.

## Connecting Cria

The settings, see [Cria settings](/self-hosting/cria-settings):

| Setting | Environment variable | What |
| --- | --- | --- |
| `cria.ai.url` | `VIKUNJA_CRIA_AI_URL` | Ollama's address, like `http://ollama:11434` |
| `cria.ai.model` | `VIKUNJA_CRIA_AI_MODEL` | The model's name, as `ollama list` shows it |
| `cria.ai.contextsize` | `VIKUNJA_CRIA_AI_CONTEXTSIZE` | Optional: the context to ask for, in tokens, 8192 unless set. Cria always asks for one, since what Ollama gives by itself can be too small. Set it when something else uses the same model with a size of its own: asking for the same size keeps the model from being loaded again each time. |
| `cria.ai.timeout` | `VIKUNJA_CRIA_AI_TIMEOUT` | Optional: how many seconds one answer may take, waiting its turn included. 120 unless set |

Keep Ollama on your local network: only the Cria server needs to reach it. The app asks `GET /api/v2/ai` whether the model is there, and shows the AI features only when it is.

If Ollama is down, everything except the AI features keeps working, including the quick-add bar. Nothing you type or say, and nothing the model answers, is written to Cria's log.
