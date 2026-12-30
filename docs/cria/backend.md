# Cria backend

How Cria's Go code plugs into upstream Vikunja without editing upstream's files.
Every edit to an upstream file is a possible conflict at the next sync, so Cria
adds files and keeps the few edits it needs listed in [CRIA.md](../../CRIA.md#hooks-in-upstream-files).

## Where things go

| What | Where |
| --- | --- |
| Logic, models, migrations, event listeners | `pkg/cria/<feature>/`, one package per feature |
| `/api/v2` routes | `pkg/routes/api/v2/cria_<feature>.go` |
| Route tests | `pkg/webtests/cria_<feature>_test.go` |
| Shared helpers | `pkg/cria/` |
| Test setup | `pkg/cria/criatest` |

Routes go in upstream's `apiv2` package, not in `pkg/cria`, for two reasons:

- The OpenAPI document, and the frontend client generated from it, is built from
  the `apiv2` package alone (`pkg/routes/api/v2/cmd/openapi`). Routes registered
  from anywhere else would be missing from it.
- The handlers can use the package's helpers (`authFromCtx`,
  `translateDomainError`, the envelopes) without Cria exporting anything.

Name every file Cria adds to an upstream package with a `cria_` prefix, so a sync
can never collide with it. Cria's files start with Cria's license header (copy it
from `pkg/cria/doc.go`); the linter accepts it there.

## Routes

Follow the `api-v2-routes` skill. It is upstream's file and is written for
upstream's code, so where it and this page differ, this page wins:

- A route that needs no login is opened without editing `routes.go` (see
  below).
- A handler that locks before it writes opens `db.NewWriteSession` (see
  [Locks](#locks)), not `db.NewSession`.
- The client to regenerate is `web-next`'s as well as `frontend`'s.
- The skill's `conditionalReadResponse` takes three arguments, not four: the
  permission reaches the ETag through the body.
- `mage test:filter` does run `pkg/webtests`.

On top of it:

- Operation IDs start with `cria-` and every operation has the `cria` tag. A test
  checks that the two always go together.
- Paths are natural (`/tasks/{task}/schedule`), with no `/cria` prefix. If upstream
  later adds the same path, Huma refuses to start and CI fails, so the clash
  can't slip through. Use `/cria/...` only for something about Cria itself whose
  natural path upstream already has, like `/cria/info` next to upstream's `/info`.
- Register from an `init()` in the route file with `AddRouteRegistrar`, like
  upstream's resources. Importing the feature package from the route file is
  what links its migrations and listeners into the binary.

- A route needs a login unless its path is added to upstream's list of public
  paths, from an `init()` in a `pkg/routes/cria_<feature>.go` file, and the
  operation has an empty `Security`. `GET /google/callback` is the only one:
  Google sends the browser there without Cria's login.
- A feature that calls an outside service keeps its addresses in variables and
  ships a stand-in for tests, like `pkg/cria/google/googletest`.

`GET /cria/info` (`cria_info.go`) is the smallest example.

## Tables and migrations

- Cria creates only `cria_`-prefixed tables and never changes upstream's tables.
  To attach data to a task or user, use a `cria_` table keyed by its ID.
- A feature registers its migrations from an `init()` with
  `migration.AddPluginMigrations`. Follow the `migration` skill for what is
  safe on every database, but not its `mage dev:make-migration` or its edits to
  `pkg/migration/` and `pkg/models/`: a Cria migration is in its feature's
  package and has no rollback.
- Register each table with `db.AddCriaTable` from the same `init()`. That puts
  it in `vikunja dump` and has a restore bring it back; a test fails for a
  `cria_` table that isn't registered.
- Create a new table with `tx.Sync2`, marked
  `//nolint:forbidigo // brand-new table`. Never use plain `Sync` to change an
  existing table: it drops the table's other indexes. The first Cria migration
  that adds columns exports upstream's `partialSync` from
  `pkg/migration/cria_plugins.go`, with a test, and uses that.
- Write migrations with `Migrate`, as upstream's are, and begin and commit a
  transaction inside it if the migration needs one. Neither upgrades nor fresh
  installs wrap a migration in a transaction for you.
- Migration IDs are timestamps (`date +%Y%m%d%H%M%S`), like upstream's.

### Fresh installs

On an empty database, upstream creates its whole schema in one step and then
marks every known migration as done, plugin migrations included, so their
tables would never be created. Cria fixes this in `pkg/migration/cria_plugins.go`:
after upstream's schema is created, every plugin migration runs in ID order, as
it would on an upgrade, and is then recorded as done like the rest. If one fails,
the install stops and nothing is recorded. A failed fresh install holds no data:
empty the database and start again. `pkg/migration/cria_plugins_test.go` covers a fresh
install and an existing one. Upstream isn't taking new pull requests, so the fix
is carried here.

## Task lifecycle hooks

Some things must happen inside upstream's own transaction, where an event
listener is too late: repeating a task when it is marked done, copying Cria's
rows when a task is duplicated, deleting them when it is deleted for good. For
these, a feature registers functions with `models.AddCriaTaskHooks` from its
`init()` (`pkg/models/cria_hooks.go`). `pkg/cria/schedule` is the example.
`pkg/models` never imports Cria's packages; the hooks keep the dependency
pointing one way.

Reading needs no hook. A task can carry its stored schedule in
`Task.CriaSchedule`, set by `schedule.Attach`. Only code that needs the schedule
with the task calls it, so other task reads don't pay for the query. CalDAV
calls it where it reads tasks, because it writes a task out (GET and REPORT)
from the task alone. Storing what a CalDAV PUT says goes through
`pkg/cria/schedule` like any other write.

A project has one hook of its own: `models.AddCriaProjectDuplicated` runs once
a duplicated project's tasks are copied, with the old and new task IDs.
`pkg/cria/departments` uses it to copy a store's departments.

A new kind of hook needs a `// cria:` line in an upstream file. Add one only
when an event can't do the job, and list it in CRIA.md.

## Events

Listen to upstream's events with `events.RegisterListener` from the feature's
`init()`. `pkg/cria/push` is the example: it listens to `notification.created`
(`notifications.NotificationCreatedEvent`), which upstream fires for every
notification it stores for a user, reminders included.

A listener runs on upstream's queue, outside the request. Don't hold a database
session while it waits on another server: read, close the session, make the
calls, then open a new session to store the outcome.

A feature can dispatch events of its own: `schedule.ChangedEvent` tells that a
task's schedule changed, which upstream has no event for. Queue it on the
session with `events.DispatchOnCommit`; the route dispatches the session's
events after it commits (`events.DispatchPending`).

`pkg/cria/taskevents` shows how to keep something at another server in step
with a task: its listeners only say which task changed, and one function
(`Sync`) reads the task as it is and makes the other side match. It can run
any number of times, so a failed write is simply run again.

Where a listener only tidies up, make reads right without it. A task that moves
to another project loses its department, and upstream has no hook there:
`pkg/cria/departments` only counts a department of the project the task is in,
so the answer is right at once, and its listener removes the stale row later.
The same listener removes a project's departments when the project is deleted
for good.

## Locks

Changes that read before they write take turns by locking the row they hang
off: `cria.LockTask`, `cria.LockProject`, `cria.LockUser`. Use
`db.NewWriteSession` in the route, so SQLite queues the whole transaction.

## Cron jobs

Register a job with `models.AddCriaCron` from the feature's `init()`. The server
schedules it once its cron runs (one `// cria:` line in `pkg/initialize/init.go`).

A job that only notifies doesn't wait on another server. `pkg/cria/push` shows it: its job for
overdue reminders only finds who is due one and dispatches an event for each,
and the listener sends the push. Who is due comes from upstream's own query,
exported as `models.CriaOverdueTasks` (`pkg/models/cria_hooks.go`), so pushes
and upstream's mails can't disagree and upstream's job is left as it is.

A job whose work is to ask another server, one thing after another, may wait on
it: `taskevents.Work` writes to Google, `background.Work` asks the language
model. Such a job keeps to three rules. A compare-and-swap at its start has a
second run at the same time do nothing. Each thing has a time limit of its own.
And a run starts nothing new after about a minute: the next run goes on.

Compare stored times in Go, not in SQL: how a time is stored depends on the
database and its time zone.

## Names in the API

The schemas of the OpenAPI document are named after Go type names alone, without
the package. A Cria type with a common name (`Subscription`, `Result`) clashes
with upstream's and the server refuses to start. Wrap it in the route file in a
type with a `criaFeature...` name that embeds it (`cria_push.go`).

Request fields are optional unless tagged `required:"true"`.

## Config

See [config.md](config.md).

## Tests

A feature package's tests run on upstream's test database and fixtures, with
Cria's migrations applied and recorded, as on an upgrade:

```go
func TestMain(m *testing.M) { criatest.Main(m) }

func TestSomething(t *testing.T) {
	db.LoadAndAssertFixtures(t) // upstream's fixtures, as upstream's tests do
	// ...
}
```

Route tests in `pkg/webtests/cria_*_test.go` use upstream's `setupTestEnv()`.
Upstream's test setup applies every Cria migration linked into the test binary
(`models.AddCriaTestSetup`), so Cria's tables exist there, and in upstream's own
tests that reach Cria's hooks.

Cria's tables have no fixtures. A feature registers its tables with
`db.AddCriaTable` from `init()`, next to the migration, and loading
upstream's fixtures (`LoadAndAssertFixtures`, `setupTestEnv`) then empties them.
So every test starts with empty `cria_` tables, upstream's tests included, and
no test cleans up after itself.

CI (`go (sqlite)` and `go (postgres)` in `cria-ci.yml`) runs Cria's tests, plus
upstream's for the packages Cria hooks into: `pkg/migration`, `pkg/models`,
`pkg/caldav`, `pkg/caldavtests`, `pkg/routes/api/v2` and `pkg/webtests`.
Upstream's own CI is disabled in this repository. To run the same set locally:

```
mkdir -p frontend/dist && touch frontend/dist/index.html
go test -timeout 45m -short ./pkg/cria/... ./pkg/migration ./pkg/models ./pkg/caldav ./pkg/routes/api/v2
go test -timeout 45m ./pkg/caldavtests ./pkg/webtests
```

For Postgres, also set `VIKUNJA_TESTS_USE_CONFIG=1` and the `VIKUNJA_DATABASE_*`
variables, as the workflow does.
