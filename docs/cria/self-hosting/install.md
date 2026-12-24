# Install with Docker

<Status />

Cria is published as a Docker image on the GitHub Container Registry, at `ghcr.io/<owner>/cria`, where `<owner>` is the GitHub account that hosts the repo.

## Image tags

| Tag | What it is |
| --- | --- |
| `latest` | The newest release |
| `X.Y` | The newest patch of a minor version, like `0.2` |
| `X.Y.Z` | One exact release |
| `X.Y.Z-beta.N` | A beta of the release to come. `latest` and `X.Y` never point to one |
| `main` | The latest build of `main`, not a release |

The image is built for `linux/amd64` only.

Stick to `latest` or an `X.Y` tag unless you're testing something. What a beta brings is not in `latest` until its release: the AI and speech features are in the `0.4.0` betas.

## Docker Compose

```yaml
services:
  cria:
    image: ghcr.io/<owner>/cria:latest
    restart: unless-stopped
    ports:
      # Only this machine can reach Cria directly; the HTTPS proxy talks to it.
      # If the proxy runs on another machine, bind to this machine's private
      # address instead of 127.0.0.1.
      - "127.0.0.1:3456:3456"
    environment:
      VIKUNJA_SERVICE_PUBLICURL: https://cria.example.com/
      VIKUNJA_SERVICE_SECRET: ${CRIA_SECRET:?set CRIA_SECRET in .env}
      VIKUNJA_DATABASE_TYPE: sqlite
      VIKUNJA_DATABASE_PATH: /db/vikunja.db
    volumes:
      - ./files:/app/vikunja/files
      - ./db:/db
```

The secret signs everyone's logins, so it must be your own long random value. Put it in a `.env` file next to `docker-compose.yml`, and Compose refuses to start without it:

```sh
echo "CRIA_SECRET=$(openssl rand -hex 32)" > .env
```

The container runs as user `1000`, so make sure it can write to `./files` and `./db`:

```sh
mkdir -p files db && sudo chown 1000:1000 files db
docker compose up -d
```

Then open the address you set as `VIKUNJA_SERVICE_PUBLICURL` and create everyone's accounts. The app talks to the server at that address, so to try it on this machine before the proxy is set up, set it to `http://localhost:3456/` first.

## Close sign-ups

Anyone who can reach Cria can create an account until you turn sign-ups off. Once everyone at home has an account, add this to the `environment` list and restart:

```yaml
      VIKUNJA_SERVICE_ENABLEREGISTRATION: "false"
```

Do this before you make Cria reachable from outside your home.

## Next steps

- Put it behind HTTPS: [Remote access](/self-hosting/remote-access)
- Tune settings: [Cria settings](/self-hosting/cria-settings) and [Vikunja settings](/self-hosting/configuration)
- Bring your tasks over: [Moving from Todoist](/self-hosting/todoist)
