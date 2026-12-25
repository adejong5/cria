# Local development

<Status />

You'll need the versions pinned in `mise.toml`: Go, Node and pnpm. With [mise](https://mise.jdx.dev) installed, `mise install` sets them all up.

## The API

Go tasks run through [Mage](https://magefile.org). List them with `mage -l`.

```sh
mage build          # build the binary
./vikunja           # run it on :3456
```

To change settings, run `mage generate:config-yaml true` to write `config.yml.sample`, and copy that to `config.yml`. SQLite is the default, so there's nothing else to set up.

### Tests

Plain `go test` needs `frontend/dist/index.html` to exist (see [Backend structure](/backend)); Mage makes it for you:

```sh
mage test:feature                 # feature tests
mage test:web                     # web tests
mage test:filter TestCriaTaskSchedule # the tests whose names match
```

Cria's own packages run with plain `go test ./pkg/cria/...` in CI.

### Lint

```sh
mage lint:fix
```

## The new app

Cria's web app is in `web-next/`: Vue 3 and TypeScript, built with Vite. The
server serves its build at `/`.

```sh
cd web-next
pnpm install
pnpm dev            # on :4174, with /api and /classic sent to the API on :3456
```

Set `CRIA_API_URL` to use an API somewhere else. Before a commit:

```sh
pnpm lint:fix
pnpm typecheck
pnpm test
```

A few screens are still only in the classic app, such as importing from other
services, teams and the trash. An address that has no screen here is handed to the classic app: the list is in
`src/router/classic.ts`, and an entry leaves it when its screen is built.

### The API client

The app talks to the API only through the client in `src/client/generated/`,
which is generated from the `/api/v2` OpenAPI document, and the query modules
in `src/client/queries/` on top of it. A request written by hand fails lint.

After a change to a route, generate the client again and commit it. CI fails
when it is out of date:

```sh
go run ./pkg/routes/api/v2/cmd/openapi > /tmp/openapi.json
cd web-next
VIKUNJA_OPENAPI_INPUT=/tmp/openapi.json pnpm generate:api-client
```

### The service worker

Push notifications are shown by a service worker, `src/worker/sw.ts`. It is built
by itself into one file at a fixed address, `/sw.js`, in the same `pnpm build`
(`vite.config.ts`); `pnpm dev` builds it when the browser asks for it. It goes
through the generated client too, and continues the sign-in with the refresh
cookie, since it runs when no page is open. What it does with a push and with a
tap is in `src/worker/handlers.ts`, which takes what it works with as arguments
and so runs in the unit tests.

Browsers allow push only over `https` or on `localhost`, and the server needs
its [push keys](/self-hosting/push).

### End-to-end tests

The `run-e2e-tests` skill and `mage test:e2e` run the classic app's suite in
`frontend/`, not this one. `web-next/e2e/` has the flows a person goes through, in a real browser against
a real server: signing in, adding a task and checking it off, a repeating task,
sorting and reordering a list, a grocery list in store order, a task opened from
its address. Each runs on a desktop-sized and a phone-sized window.

```sh
cd web-next
pnpm exec playwright install chromium   # once
pnpm e2e:build                          # the app, built into a server binary
pnpm e2e
```

The run needs the `openssl` program: the Android app's build is tested under
`https://localhost`, the address it has inside the app, with a certificate made
for the run.

The server is started for the run, on port 3478 (`CRIA_E2E_PORT` for another),
with an empty database under `web-next/e2e/.run/`. Every test signs up a person
of its own, so the tests don't see each other's tasks. They run one at a time:
the database is SQLite, which answers the second of two sign-ups at the same
moment with an error.

The classic app isn't tested here: where it hasn't been built, `pnpm e2e:build`
puts an empty page in its place (`frontend/dist/index.html`), which the server
needs to build.

`pnpm e2e:build` again after a change to the app or the server: the tests run
what was built, not the source. A failing test leaves its trace and a screenshot
in `web-next/test-results/`; CI keeps them with the run, as `e2e-failures`.

### In the binary

`pnpm build` writes `web-next/dist/`, which the next `mage build` puts into the
binary. Without a build, the binary has no app at `/`.

## The classic app

Upstream's stock app, in `frontend/`. The server serves it under `/classic`,
as a fallback for what the new app doesn't do yet.

```sh
cd frontend
pnpm install
pnpm dev
```

For the binary, build it for that path, as the Dockerfile does:

```sh
VIKUNJA_FRONTEND_BASE=/classic/ pnpm build
```

## These docs

See [Writing these docs](/development/docs).
