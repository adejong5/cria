# Backups and updates

<Status />

## Backups

Cria keeps everything in two places: the **database** and the **files folder** (attachments and backgrounds). Back up both.

The simplest way is Cria's own dump, which bundles the database (Cria's own tables too), the files and the config into one zip. Write it into the mounted `files` folder so it survives the container being replaced:

```sh
docker compose exec cria /app/vikunja/vikunja dump -p /app/vikunja/files
```

The zip lands in `./files` on the host. Move it somewhere safe, off this machine.

The zip also holds the server's settings: its config file and its `VIKUNJA_` environment variables, with every secret and key in them. To leave them out, add `--without-config`:

```sh
docker compose exec cria /app/vikunja/vikunja dump -p /app/vikunja/files --without-config
```

That needs room for the dump twice while it is made: the whole one is first written to the container's folder for temporary files, and removed again. If the command is killed outright on the way, the whole dump stays there until the next `--without-config` dump, which removes it.

Then keep the settings somewhere else, the Google encryption key above all: a restore needs the same ones, and without that key everyone has to link Google again.

To restore into a fresh install of the same version, put the zip back in `./files` (the path you give is inside the container) and run the command below. It asks you to confirm, then empties the database before it fills it.

```sh
docker compose exec cria /app/vikunja/vikunja restore /app/vikunja/files/<dump file>.zip
```

A dump made by `0.4.0-beta.6` or anything older holds none of Cria's own tables: repeat rules and due times, store departments and what Cria has learned of them, linked Google accounts and each task's calendar event, push subscriptions and settings, and the hours kept free of tasks. A restore from one brings tasks back without them, so on those versions back up the database with its own tool.

Your database's own tool works as well: `pg_dump` or `mysqldump`, or for SQLite a copy of the database file while Cria is stopped. Together with a copy of the files folder, that is everything too.

::: warning On PostgreSQL, use `pg_dump`
Restoring the zip fails on PostgreSQL when it has a task in it, after the database has been emptied: a known fault, issue 162 on the repo. Until that is fixed, back a PostgreSQL install up with `pg_dump` and a copy of the files folder.
:::

::: warning Keep backups private
A backup holds everything: every task, password hashes, API and CalDAV tokens, the access to each linked Google account, and every browser's push subscription. The Google access is encrypted in the database, but the dump zip also holds the server's config and `VIKUNJA_` environment variables, the key that opens it and the push keys among them. So whoever has a dump zip can read the linked Google calendars and send notifications to people's browsers, unless it was made with `--without-config`. Keep dumps somewhere only you can read, encrypt them if they leave the machine, and delete old ones you no longer need.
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
