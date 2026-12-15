# Backups and updates

<Status />

## Backups

Cria keeps everything in two places: the **database** and the **files folder** (attachments and backgrounds). Back up both.

The simplest way is Cria's own dump, which bundles the database, files and config into one zip:

```sh
docker compose exec cria /app/vikunja/vikunja dump
```

To restore into a fresh install:

```sh
docker compose exec cria /app/vikunja/vikunja restore /path/to/dump.zip
```

If you use SQLite, copying the database file while Cria is stopped works too.

## Updates

1. Read the [release notes](https://github.com/adejong5/cria/releases). Each one says which Vikunja version it's built on.
2. Take a backup.
3. Pull the new image and restart:

   ```sh
   docker compose pull && docker compose up -d
   ```

Database changes run on their own at startup. They can't be undone, which is why the backup comes first.

Cria is pre-1.0: minor versions (`0.2`, `0.3`) bring features, patch versions bring fixes.
