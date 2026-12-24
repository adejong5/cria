# Backups and updates

<Status />

## Backups

Cria keeps everything in two places: the **database** and the **files folder** (attachments and backgrounds). Back up both.

The simplest way is Cria's own dump, which bundles the database (Cria's own tables too) and the files into one zip. Write it into the mounted `files` folder so it survives the container being replaced:

```sh
docker compose exec cria /app/vikunja/vikunja dump -p /app/vikunja/files
```

The zip lands in `./files` on the host. Move it somewhere safe, off this machine.

The zip doesn't hold the server's settings: its config file and its `VIKUNJA_` environment variables, with every secret and key in them. Keep those somewhere else, the Google encryption key above all: a restore needs the same ones, and without that key everyone has to link Google again. (Vikunja's own dump puts them in the zip. Cria's leaves them out, because with them the zip would hold the key beside the Google access it opens.)

To have them in the zip all the same, add `--with-config`:

```sh
docker compose exec cria /app/vikunja/vikunja dump -p /app/vikunja/files --with-config
```

To restore into a fresh install of the same version, put the zip back in `./files` (the path you give is inside the container) and run the command below. It asks you to confirm, then empties the database before it fills it.

```sh
docker compose exec cria /app/vikunja/vikunja restore /app/vikunja/files/<dump file>.zip
```

Before it asks, it reminds you that this server needs the settings of the one the dump came from.

Both commands read the server's settings the way the server does, so they work as shown in the running Cria container. In a container you start only for a dump or a restore, pass the same settings: its config file or its `VIKUNJA_` variables, the database's among them. Without a public URL (`service.publicurl` in the config file, or `VIKUNJA_SERVICE_PUBLICURL`), and with CORS on as it is by default, either command stops at once, before it reads anything, with `service.publicurl is required when cors.enable is true`.

A dump made by `0.4.0-beta.6` or anything older holds none of Cria's own tables: repeat rules and due times, store departments and what Cria has learned of them, linked Google accounts and each task's calendar event, push subscriptions and settings, and the hours kept free of tasks. A restore from one brings tasks back without them, and on PostgreSQL those versions can't restore a dump that has a task in it at all. So on those versions back up the database with its own tool.

Your database's own tool works as well: `pg_dump` or `mysqldump`, or for SQLite a copy of the database file while Cria is stopped. Together with a copy of the files folder, that is everything too.

::: warning Keep backups private
A backup holds everything: every task, password hashes, API and CalDAV tokens, the access to each linked Google account, and every browser's push subscription. The Google access is encrypted in the database. A dump made with `--with-config` also holds the server's config and `VIKUNJA_` environment variables, the key that opens it and the push keys among them: whoever has such a zip can read the linked Google calendars and send notifications to people's browsers. Keep dumps somewhere only you can read, encrypt them if they leave the machine, and delete old ones you no longer need.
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
