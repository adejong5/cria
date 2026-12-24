# Backups and updates

<Status />

## Backups

Cria keeps everything in two places: the **database** and the **files folder** (attachments and backgrounds). Back up both.

Back up the database with its own tool: `pg_dump` or `mysqldump`, or for SQLite a copy of the database file while Cria is stopped. Together with a copy of the files folder, that is everything.

::: warning The built-in dump leaves out Cria's own data
The `dump` command below comes from Vikunja and saves Vikunja's tables, the files and the config in one zip. It doesn't save any of the tables Cria adds (the ones named `cria_`): repeat rules and due times, store departments and what Cria has learned of them, linked Google accounts and each task's calendar event, push subscriptions and settings, and the hours kept free of tasks. A restore from it brings back tasks without them. Don't rely on it alone.
:::

To write that zip into the mounted `files` folder, so it survives the container being replaced:

```sh
docker compose exec cria /app/vikunja/vikunja dump -p /app/vikunja/files
```

The zip lands in `./files` on the host. Move it somewhere safe, off this machine.

To restore into a fresh install of the same version, put the zip back in `./files` (the path you give is inside the container) and run the command below. It asks you to confirm, then empties Vikunja's tables before it fills them. Cria's own tables are left as they were, so restore only into an empty database: over an install that has data, old repeat rules, Google links and the rest would stay, tied to tasks and people that may now be others.

```sh
docker compose exec cria /app/vikunja/vikunja restore /app/vikunja/files/<dump file>.zip
```

::: warning Keep backups private
A backup holds everything: every task, password hashes, and API and CalDAV tokens. The dump zip also holds the server's `VIKUNJA_` environment variables, secrets and keys among them. Keep dumps somewhere only you can read, encrypt them if they leave the machine, and delete old ones you no longer need.
:::

## Updates

1. Read the release notes on the repo's GitHub releases page. Each one says which Vikunja version it's built on.
2. Take a backup.
3. Pull the new image and restart:

   ```sh
   docker compose pull && docker compose up -d
   ```

Database changes run on their own at startup. They can't be undone, which is why the backup comes first.

Cria is pre-1.0: minor versions (`0.2`, `0.3`) bring features, patch versions bring fixes.
