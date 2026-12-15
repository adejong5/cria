# Backups and updates

<Status />

## Backups

Cria keeps everything in two places: the **database** and the **files folder** (attachments and backgrounds). Back up both.

The simplest way is Cria's own dump, which bundles the database, files and config into one zip. Write it into the mounted `files` folder so it survives the container being replaced:

```sh
docker compose exec cria /app/vikunja/vikunja dump -p /app/vikunja/files
```

The zip lands in `./files` on the host. Move it somewhere safe, off that folder, so it isn't included in the next dump.

To restore into a fresh install, put the zip back in `./files` (the path you give is inside the container) and run:

```sh
docker compose exec cria /app/vikunja/vikunja restore /app/vikunja/files/<dump file>.zip
```

If you use SQLite, copying the database file while Cria is stopped works too.

::: warning Keep backups private
A dump holds everything: every task, password hashes, and API and CalDAV tokens. Keep dumps somewhere only you can read, encrypt them if they leave the machine, and delete old ones you no longer need.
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
