# Install with Docker

<Status />

Cria is published as a Docker image on the GitHub Container Registry, at `ghcr.io/<owner>/cria`, where `<owner>` is the GitHub account that hosts the repo.

## Image tags

| Tag | What it is |
| --- | --- |
| `latest` | The newest release |
| `X.Y` | The newest patch of a minor version, like `0.2` |
| `X.Y.Z` | One exact release |
| `main` | The latest build of `main`, not a release |

Stick to `latest` or an `X.Y` tag unless you're testing something.

## Docker Compose

```yaml
services:
  cria:
    image: ghcr.io/<owner>/cria:latest
    restart: unless-stopped
    ports:
      - "3456:3456"
    environment:
      VIKUNJA_SERVICE_PUBLICURL: https://cria.example.com/
      VIKUNJA_SERVICE_SECRET: change-me-to-a-long-random-string
      VIKUNJA_DATABASE_TYPE: sqlite
      VIKUNJA_DATABASE_PATH: /db/vikunja.db
    volumes:
      - ./files:/app/vikunja/files
      - ./db:/db
```

The container runs as user `1000`, so make sure it can write to `./files` and `./db`:

```sh
mkdir -p files db && sudo chown 1000:1000 files db
docker compose up -d
```

Then open `http://localhost:3456` and create your account.

## Next steps

- Put it behind HTTPS: [Remote access](/self-hosting/remote-access)
- Tune settings: [Cria settings](/self-hosting/cria-settings) and [Vikunja settings](/self-hosting/configuration)
- Bring your tasks over: [Moving from Todoist](/self-hosting/todoist)
