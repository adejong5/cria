# Cria: Built on Vikunja

Cria is a to-do app with sharable lists, voice entry and AI help, built on [Vikunja](https://vikunja.io).
This repository is current upstream Vikunja with Cria's work on top.

Read this file together with [AGENTS.md](AGENTS.md), which holds upstream
Vikunja's rules. Where they differ, this file wins for Cria code.

## Keep this repo generic

No personal, household or machine-specific details in this repo: no names,
hostnames, IP addresses, hardware, store lists or deployment setup. Anything
site-specific is configuration, supplied at deploy time.

## Clean from the start

- **API: `/api/v2` only.** Every Cria endpoint is a Huma route on `/api/v2`
  (see the `api-v2-routes` skill). Cria code never adds to or calls `/api/v1`.
  Upstream still ships v1 for older clients; it's frozen, and Cria leaves it alone.
- **Frontend: the generated client only.** Cria's UI talks to the API through the
  client generated from the v2 OpenAPI spec (`@hey-api/openapi-ts`). No
  hand-written `services/` or `modelTypes/` layers.

## Repository layout

| Path | What |
| --- | --- |
| `pkg/`, `frontend/` | Upstream Vikunja (Go API, existing Vue UI). Keep changes here small and well-placed so upstream merges stay easy. |
| `pkg/cria/` | Cria backend code, one package per feature, and the test harness (`criatest`). See [docs/cria/backend.md](docs/cria/backend.md). |
| `cria_*.go` in upstream packages | Files Cria adds where Go requires it: `/api/v2` routes (`pkg/routes/api/v2/cria_*.go`), the ones that need no login (`pkg/routes/cria_google.go`), serving the two apps (`pkg/routes/cria_static.go`, tested in `cria_static_test.go` beside it), their tests (`pkg/webtests/cria_*_test.go`), the fresh-install fix (`pkg/migration/cria_plugins.go`), task lifecycle hooks (`pkg/models/cria_hooks.go`), the schedule over CalDAV (`pkg/caldav/cria_schedule.go`, tests in `pkg/caldavtests/cria_*_test.go`), registering Cria's tables for dump and restore and emptying them between tests (`pkg/db/cria_fixtures.go`), a test of restoring Cria's tables (`pkg/modules/dump/cria_restore_test.go`), the `cria` commands of the server binary and what a dump leaves out (`pkg/cmd/cria_*.go`, `pkg/modules/dump/cria_dump.go`), letting the Android app's origin in (`pkg/routes/cria_cors.go`, tested in `cria_cors_test.go` beside it), the shared part of the Todoist import (`pkg/modules/migration/todoist/cria_household.go`, tested in `cria_household_test.go` beside it) and the step it adds to an import's transaction (`pkg/modules/migration/cria_then.go`). |
| `docs/cria/` | Cria docs, built into a site with VitePress (`pnpm dev` there to preview): [contributing.md](docs/cria/contributing.md), [backend.md](docs/cria/backend.md), [config.md](docs/cria/config.md). |
| `.github/cria/` | Cria CI checks (`ci.sh`), the step that says whether paths changed (`changed/`), agentic PR reviews (`review.sh`, prompts in `review/`), the upstream sync helper (`sync-upstream.sh`) and the release smoke test (`smoke/`). |
| `.github/workflows/cria-*.yml` | Cria CI (`cria-ci.yml`), PR reviews (`cria-review-trigger.yml` starts `cria-review.yml`), the image build to GHCR (`cria-image.yml`) and the docs site to GitHub Pages (`cria-docs.yml`). Upstream's workflows are kept but disabled in GitHub. |
| `web-next/android/` | The Android app: a Capacitor project that wraps the web app's build for it (`pnpm run app:apk`). A release tag builds it signed and attaches it to the GitHub release (the `apk-build` and `apk-sign` jobs of `cria-image.yml`). See [android.md](docs/cria/development/android.md) |
| `web-next/` | Cria's web app (Vue 3, TypeScript), served at `/`. Upstream's app in `frontend/` is served under `/classic` until this one does everything it is needed for. See [local-dev.md](docs/cria/development/local-dev.md). Quick add reads a task's text with upstream's parser, taken from `frontend/src/modules/quickAddMagic` at build time and not copied (`web-next/vite.config.ts`): a sync that changes what those files import or export shows up in `web-next`'s build and tests. Its service worker (`web-next/src/worker/`, built into `/sw.js`) shows push notifications; it takes the address the stock app's worker had at `/`, and removes that worker's caches from a browser that still has them. A task's notes are the HTML that upstream's editor writes; `web-next/src/notes/html.ts` lists what Cria's own editor can hold, and notes with anything else are shown but not edited: a sync that changes what upstream's editor writes is checked against that list. |

## Issues, PRs, merges and upstream syncs

Issues, commits and PRs: see [CONTRIBUTING.md](CONTRIBUTING.md). Merges and
upstream syncs: see [docs/cria/contributing.md](docs/cria/contributing.md). In short: Cria PRs
are squash-merged; upstream (github.com/go-vikunja/vikunja) arrives only through
sync PRs of release tags, merged with a merge commit, never squashed or rebased.

## Hooks in upstream files

Every place Cria changes an upstream-owned file. Keep each one small and mark
code hooks with `// cria:`. A sync can only conflict here.
Files changed without such a mark are in the table too: the ones replaced or
removed, and for example `go.mod`, a test and the generated client.

| File | Change |
| --- | --- |
| `README.md`, `CONTRIBUTING.md` | Replaced by Cria's (`merge=ours`) |
| `AGENTS.md` | One line pointing to this file |
| `.github/ISSUE_TEMPLATE/bug-report.yml`, `config.yml` | Replaced by Cria's (`merge=ours`) |
| `.gitattributes` | `merge=ours` entries for the files above |
| `renovate.json` | Removed (dependency updates come through syncs) |
| `.golangci.yml` | `# cria:` lines: Cria's files (`pkg/cria/`, `cria_*.go`, `web-next/`) keep Cria's license header, and the `Sync` ban covers `pkg/cria/` too |
| `pkg/models/tasks.go` | `// cria:` lines for Cria's recurrence rules (a field on `Task`, `isRepeating`, the update path, `updateDone`), for carrying a task's stored schedule (`Task.CriaSchedule`, set by `schedule.Attach` for callers that need it) and for removing Cria's rows when a task is deleted for good (`hardDeleteTask`). The code is in `pkg/models/cria_hooks.go`, with `CriaReadableProjects`, an exported batch form of upstream's project read check, `CriaProjectTitles`, the titles of the projects a user can read by the project list's own access check (`getProjectAccessForUser`), `CriaSharedProjects`, which of some projects have a share of their own (it reads the tables of upstream's `ProjectUser` and `TeamProject`), and `CriaOverdueTasks`, which runs the query of upstream's overdue-reminder job (`getUndoneOverdueTasks` in `task_overdue_reminder.go`, unchanged) for Cria's push job. `CriaReadableProjects`, `CriaProjectTitles` and `CriaOverdueTasks` call upstream's unexported code: check them when a sync changes it. So do, for an import (`pkg/cria/imported`): `CriaUserAccessOf`, what a user may do with projects in their own right, by `getProjectAccessForUser` without the instance admin's bypass, which decides who an import lets into a shared list; `CriaProjectChanged`, by `updateProjectLastUpdated`; and `CriaAssignQuietly`, which copies `addNewAssigneeByID`. Check them when a sync changes upstream's access rules, how a project is marked as changed, or how an assignee is added. `CriaSharedProjects` calls none, and depends on those two models having a `project_id` column: check it when a sync changes how a project is shared. `CriaOverdueTasks` also copies that query's rule for a user's time of day (`criaOverdueTimeFallsIn`), to skip the query in minutes when nobody is due; keep the copy the same as upstream's. `TestCriaOverdueTimeAgreesWithUpstream` fails when they differ. And it leaves users whose stored time zone doesn't load (`criaOverdueZone`) out of the query, which fails as a whole on one; `TestCriaOverdueTasks` shows when upstream's no longer does and the step can go. `CriaLockTasksForWrite` (`cria_hooks.go`) is `lockViewsAndTasksForWrite` for other packages: `pkg/cria/completed` holds a round's tasks with it, in upstream's order of locks, before it deletes them through `Task.Delete`: check it when a sync changes the order of locks there, or what `lockTaskForWrite` checks. `Task.criaQuiet` and the line in `Task.Delete` that copies it to the `TaskDeletedEvent` are for `CriaDeleteTaskQuietly` (see `events.go` below), and one `// cria:` line in `createTasksInViews` that copies the same `Task.criaQuiet` to the `TaskCreatedEvent`, for `CriaCreateTasksQuietly`. |
| `pkg/initialize/init.go` | One `// cria:` call, `models.RegisterCriaCrons()`, that schedules the cron jobs Cria's packages added with `AddCriaCron` (`pkg/models/cria_hooks.go`) |
| `pkg/models/events.go`, `listeners.go` | Seven `// cria:` places: a field `CriaQuiet` on `TaskAssigneeCreatedEvent`, on `TaskDeletedEvent` and on `TaskCreatedEvent`, and a line each in `SendTaskAssignedNotification.Handle`, `SendTaskDeletedNotification.Handle`, `SendTaskCreatedNotification.Handle` and `HandleTaskCreateMentions.Handle` that skips an event so marked. An import's assignments (`CriaAssignQuietly`), the deletes of a list's completed tasks (`CriaDeleteTaskQuietly`, which sets the unexported `Task.criaQuiet` that `Task.Delete` copies to its event) and the tasks an import creates in a list that is here already (`CriaCreateTasksQuietly`, which sets the same field for `createTasksInViews` and creates them through upstream's `CreateTasksForImport`) reach the audit log and webhooks and notify nobody. A webhook's payload for one has `cria_quiet: true`, which is meant: whoever receives it can tell an import's assignment or task, or one delete of many, from one made by hand |
| `pkg/models/project_access_cleanup.go` | One `// cria:` call at the top of `cleanupAfterProjectAccessLossForUsers`, which every way of taking someone's access to a project away calls: a user's or a team's share, a deleted team, a team member removed (also by a team sync), a new owner (`AddCriaProjectUnshared` in `cria_hooks.go`). An import then lets nobody into that project any more. Check at a sync that a new way of taking access away calls it too |
| `pkg/models/task_assignees.go` | One `// cria:` call in `BulkAssignees.Create`, which can remove assignees without an event (`AssigneesSet` in `cria_hooks.go`) |
| `pkg/models/user_delete.go` | One `// cria:` call so a deleted user's Cria rows go with them (`AddCriaUserDeleted` in `cria_hooks.go`) |
| `pkg/models/setup_tests.go` | One `// cria:` loop so the test database gets Cria's tables |
| `pkg/db/test_fixtures.go` | One `// cria:` call so loading test fixtures empties Cria's tables (`pkg/db/cria_fixtures.go`) |
| `pkg/models/kanban_task_bucket.go` | One `// cria:` call so a move into a Kanban done bucket repeats a task with a Cria rule |
| `pkg/models/task_duplicate.go`, `project_duplicate.go` | `// cria:` lines so duplicated tasks keep their Cria rows, and one so a duplicated project keeps its own (`AddCriaProjectDuplicated` in `cria_hooks.go`: a store's departments) |
| `pkg/caldav/caldav.go`, `parsing.go`, `objects.go`, `sync.go`, `replace.go` | `// cria:` lines so CalDAV writes and reads Cria's schedule: `RRULE` from the rule, dates without a time (`DUE`, `DTSTART`) for an all-day task, both read back from a PUT, and tasks read with their stored schedules. The code is in `pkg/caldav/cria_schedule.go`. |
| `pkg/routes/static.go` | One `// cria:` line: `criaStatic()` in place of `static()`, so that Cria's app is served at `/` and upstream's under `/classic` (`cria_static.go`, which hands `/classic` requests on to `static()`). The stock app's `index.html` and `web-next/index.html` carry the same `window.API_URL = ''` marker, which `injectAPIURL` fills in |
| `Dockerfile`, `.dockerignore` | `# cria:` lines: the stock app is built for `/classic` (`VIKUNJA_FRONTEND_BASE`), and a stage (`criawebbuilder`) builds `web-next/` into the binary. That stage copies `frontend/src/` beside it, for the quick-add parser `web-next` takes from there. That stage starts from the same Node image as `frontendbuilder`: when a sync changes one line, change the other (CI checks) |
| `go.mod`, `go.sum` | Cria's dependencies (`rrule-go`, `webpush-go`) |
| `pkg/cmd/dump.go` | One `// cria:` line: the dump is made through `criaDump` (`cria_dump.go`), so that the command ends in an error when a dump fails. `cria_dump.go` also adds `--with-config` to upstream's `dumpCmd`, sets its `Short` and gives it a `PostRunE`, which runs upstream's `PostRun`, and wraps the `PreRun` of `restoreCmd` to say that the settings have to match |
| `pkg/modules/dump/dump.go` | Six `// cria:` lines: the config file and the environment are in a dump only when `CriaWithSettings` (`cria_dump.go` beside it) is set, by `--with-config`, and the log says which it was |
| `pkg/modules/dump/restore.go` | One `// cria:` line: a task's `percent_done` is among the float columns a restore reads back, so that a dump restores on PostgreSQL. Upstream bug, carried here (tested in `cria_restore_floats_test.go` beside it) |
| `pkg/routes/routes.go` | One `// cria:` line: `criaAppCORS()` (`cria_cors.go`) stands in front of upstream's CORS middleware and lets the Android app's origin in, without credentials, unless `cria.app.disabled` is set |
| `pkg/modules/auth/oauth2server/token.go` | Two `// cria:` lines, an import and a call: a sign-in of the Android app lasts as long as one with "stay signed in" (`LongSession` in `pkg/cria/app`) |
| `pkg/modules/migration/todoist/todoist.go` | Fourteen `// cria:` places, for a household's shared projects (`cria_household.go`, the work is in `pkg/cria/imported`) and for when tasks are due and their comments (`cria_dates.go`, which reads Todoist's repeats with `cria_repeat.go`): one field on `project` (`is_shared`, which is what Todoist's answers call the `shared` of its documentation), one on `item` (`note_count`, by which a completed task's comments are asked for), two fields on `reminder` (whose it is, and how long before the task), one on `note` (who wrote it), `criaSync` embedded in `sync` (the collaborators of Todoist's answer, the account's time zone, and what Cria collects), four in `convertTodoistToVikunja`: two calls that tell which Todoist project and task became which created one (the task's also sets its due date, repeat and reminders as Cria has them), one that puts subtasks back among the tasks notes are looked up in, and two lines around upstream's adding a note to the description, which make a comment of it and leave the description as it was; and four in `Migrate`: `criaCompleted` (`cria_done.go`), first thing in upstream's loop over Todoist's completed tasks, reads all of them from the list Todoist documents (`tasks/completed/by_completion_date`) and ends the loop, which is kept as it is and no longer runs: check that when a sync changes the loop. `criaMerge` takes the collaborators of each archived project's answer, `criaBefore`, when upstream has fetched everything (it is given the request's headers and the count of items, as `criaCompleted` is), takes the shared projects an earlier import brought out of what is converted, with those of their tasks an import brought (the others stay: upstream's conversion converts a task of a project it doesn't have and puts it in no project, which is relied on, and the task's call gives it to `pkg/cria/imported` to create in the project that is here; a project that is archived here is kept as one of the person's own for them), and then reads what Todoist gives for one completed task at a time (`criaOneByOne`: what the documented list leaves out, from upstream's own list `tasks/completed`, asked to tell each task whole and its comments, with a task it doesn't tell fetched by itself as upstream's loop does, and the comments of completed tasks), without the tasks an earlier import brought to those projects, and the import is saved through `migration.CriaInsertFromStructure` in place of `InsertFromStructureWithFileProvider`, with `criaAfter` as its last step, which saves the schedules and comments of the created tasks, shares and assigns. `pkg/cria/imported` writes a project share and a label on a task as upstream's `ProjectUser.Create` and `LabelTask.Create` do, with the share's event and without the label's: check them when a sync changes those. In `pkg/models/cria_hooks.go`, `CriaAssignQuietly` is upstream's `addNewAssigneeByID` for many tasks, with its `TaskAssigneeCreatedEvent` marked `CriaQuiet` and without its `TaskUpdatedEvent` (with `criaSubscribeImplicitly`, upstream's `subscribeUserImplicitly` for many tasks), and `CriaTasksChanged` and `CriaProjectChanged` do what `touchTaskAndProject` and `updateProjectLastUpdated` do. `pkg/cria/imported/dated.go` writes the comments of the tasks an import created as rows, as upstream's `TaskComment.CreateWithTimestamps` writes one, without its lock, its touch of the task and its `TaskCommentCreatedEvent`: check it when a sync changes what a comment's row holds. |
| `pkg/modules/migration/todoist/limits_test.go` | One `// cria:` case in `fakeTodoist`: it answers for the list Cria reads the completed tasks from (`tasks/completed/by_completion_date`) as it answers for upstream's, a page with one task and always a next one, so that upstream's test of the item limit still reaches it. |
| `pkg/modules/migration/todoist/main_test.go` | One `// cria:` line in `TestMain`: `criaSetupDatabase` (`cria_whole_test.go`) gives the package's tests the database of the fixtures, for the test of a whole import. Upstream's tests of the package need none. |
| `pkg/modules/migration/create_from_structure.go` | Two `// cria:` places in `insertFromStructureWithFileProvider`: a last parameter, and a call before the commit that runs it (`cria_then.go`), so that Cria's part of an import is saved with the import or not at all. It relies on the import writing the new ids into the structure it was given (`TestFirstImport` in `pkg/cria/imported` fails when it no longer does). |
| `pkg/caldavtests/crud_test.go` | One test compares a round trip without the answer's timestamp. Upstream test fix, carried here; no `// cria:` mark |
| `frontend/src/views/user/OAuthAuthorize.vue` | One `// cria:` line: served under `/classic`, the stock app's page for signing an app in hands the request to Cria's own (`web-next/src/pages/auth/AppSignInPage.vue`), which asks the person first. The stock page gives a code as soon as it is opened |
| `frontend/src/client/generated/` | Regenerated, so it holds Cria's operations too. At a sync, regenerate it and never merge it by hand |
| `pkg/migration/migration.go` | `// cria:` lines in `AddPluginMigrations` and `initSchema`, so fresh installs create plugin and Cria tables (`cria_plugins.go`). Upstream bug, carried here because upstream isn't taking PRs. |

## Rules for Cria code

- Put new Cria backend code in its own packages (`pkg/cria/...`). Where Go needs
  a file in an upstream package (routes), add a new `cria_*.go` file rather than
  editing upstream's. See [docs/cria/backend.md](docs/cria/backend.md).
- `/api/v2` operation IDs start with `cria-` and carry the `cria` tag.
- Only `cria_` tables, created by migrations registered with
  `migration.AddPluginMigrations` from the feature package. Never change
  upstream's tables.
- Cria options live under `cria.*` ([docs/cria/config.md](docs/cria/config.md)),
  never in upstream's `config-raw.json`.
- External services (the Ollama LLM, the Whisper speech-to-text server) are
  reached through URLs in Cria's config, never hard-coded.
