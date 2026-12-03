# Proposal

## Why

Database backups run today from a Python script in each server's crontab (`base/backup_mysql.py`): one copy of
the script and its credentials per host, MySQL/MariaDB only, files left on the local disk, and no place to see what
ran, what failed or what is stored. A single web console that registers the servers, queues the dumps, verifies
them and ships them to object storage replaces the per-host scripts and gives one history for every backup.

## What Changes

- New single-binary application `go-webbackup` (Go, Cobra CLI, Echo HTTP API) with the Vue 3 SPA (Vite+ `vp`,
  Tailwind 4) compiled into the binary through `go:embed`; no asset is loaded from a CDN.
- Server registry: MySQL/MariaDB and PostgreSQL servers reached either directly over the database port or through
  SSH (private key or login and password), with connection test and live database listing.
- Backup jobs: whole-server scope (every database found at run time, minus an exclude list) or a selection picked
  from the live listing; cron schedule, retention by daily, monthly and yearly classes, critical databases, e-mail
  notification; run now and cancel.
- Backup engine that keeps the safeguards of the base script: credentials never on a command line, each dump
  verified before it is published, retention that never removes the only good backups of a database, and the
  `--column-statistics` detection.
- Built for large databases: the dump is streamed from the database to the destination with constant memory and no
  copy on the platform's disk, compressed in parallel when possible, with a SHA-256 checksum and live progress.
- PostgreSQL global objects (roles, tablespaces) stored with every whole-server run, as `pg_back` does.
- Queue-driven execution with Asynq on Redis: runs and scheduling are background tasks, with a per-database result
  and a log for every run.
- Storage destinations: S3-compatible object storage as the default (AWS, RustFS, MinIO…), a local directory, or any
  rclone remote; download of a stored backup from the console.
- Square, dense "backup console" layout with themes organised as one file per theme over a shared role contract
  (same organisation as `ad-manager/frontend/src/themes`).
- Users with four roles — administrator, operator, read-only and report — managed in the console (create, edit,
  delete) and from the CLI.
- Audit trail and system log of everything that happens (who did what, from where, with which result; scheduler,
  worker and retention events), kept in the application's SQLite database and browsable in the console.
- Application data (users, servers, jobs, runs, catalog, audit) in SQLite; secrets encrypted at rest.
- All-in-one Docker image: Redis, the web console and the worker under supervisord, with the database client tools
  and rclone inside.
- Out of scope for this change: restore from the console, custom roles, backup encryption, physical backups and
  continuous WAL archiving (the `pgrwl` approach — a later change), storage lifecycle rules (Glacier and the like
  are set on the bucket), `mysqlcheck --auto-repair`, an OpenAPI document and the Asynq monitor UI.

## Capabilities

### New Capabilities

- `authentication`: sign-in to the console and API, sessions, roles, user management in the console and through the
  CLI, and how secrets are stored and returned.
- `audit-log`: the audit trail of user actions and the system log, stored in the application database.
- `server-registry`: registered database servers, their access mode (direct or SSH) and credentials, connection
  test and database listing.
- `database-backup`: how one database is dumped, verified and named, for MySQL/MariaDB and PostgreSQL, directly or
  over SSH.
- `backup-jobs`: job definitions, scheduling, queued runs, run results, cancellation, retention and notification.
- `backup-storage`: storage destinations (S3, local, rclone), the backup catalog, download and deletion.
- `web-console`: the embedded SPA — navigation, layout, modal forms, themes, screen sizes and language.
- `packaging`: CLI commands, configuration, the all-in-one container image and its health check.

### Modified Capabilities

None — this is the first change of the project.

## Impact

- New repository `go-webbackup` (GitHub); `base/` holds the reference script with real credentials and is never
  committed.
- New Go dependencies: `labstack/echo/v5`, `hibiken/asynq`, `spf13/cobra`, `gorm.io/gorm` with `libtnb/sqlite` over `modernc.org/sqlite`
  (pure Go), `pelletier/go-toml/v2`, `golang.org/x/crypto` (SSH, bcrypt).
- New frontend dependencies: `vue`, `vue-router`, `lucide-vue-next`, `tailwindcss` 4, `vite-plus`, fonts through
  `@fontsource` (bundled).
- Runtime dependencies shipped in the image: `redis-server`, `supervisor`, MariaDB and PostgreSQL client tools,
  `pigz`, `rclone`. In SSH mode the client tools of the database host are used.
- A Redis instance is required (bundled in the all-in-one image); the SQLite file (WAL mode) and the secret
  key live in the `/data` volume.
