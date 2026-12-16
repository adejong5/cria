# Local development

<Status />

You'll need the versions pinned in `mise.toml`: Go, Node and pnpm. With [mise](https://mise.jdx.dev) installed, `mise install` sets them all up.

## The API

Go tasks run through [Mage](https://magefile.org). List them with `mage -l`.

```sh
mage build          # build the binary
./vikunja           # run it on :3456
```

Copy `config.yml.sample` to `config.yml` to change settings. SQLite is the default, so there's nothing else to set up.

### Tests

Plain `go test` doesn't work for most packages. Use Mage:

```sh
mage test:feature                 # feature tests
mage test:web                     # web tests
mage test:filter TestTaskSchedule # one test
```

Cria's own packages run with plain `go test ./pkg/cria/...` in CI.

### Lint

```sh
mage lint:fix
```

## The existing app

```sh
cd frontend
pnpm install
pnpm dev
```

## The new app

<Status milestone="frontend" />

Setup for `web-next/` is added here when it lands.

## These docs

See [Writing these docs](/development/docs).
