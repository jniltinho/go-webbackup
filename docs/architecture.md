# Architecture

This page explains how go-webbackup is built: the two processes and what connects them, how one run goes from the
queue to the catalog, how a dump is made and verified without touching the platform's disk, what the database
holds, and where each part lives in the source tree. It is written for whoever operates it and wants to know what
happens, and for whoever changes the code.

![The pieces of go-webbackup: the browser reaches serve; serve puts runs on Redis; the worker dumps the database servers and writes to the destinations](images/diagram-overview.png)

## The pieces

| Piece | What it does |
|---|---|
| **`go-webbackup serve`** | The web process: the JSON API under `/api`, sessions, roles, the audit trail, and the console itself, which is compiled into the binary (`go:embed`) and served from memory |
| **`go-webbackup worker`** | The queue worker: it executes the runs, fires the schedules, applies the retention, sends the notification mails, and once a minute ends runs that were left without a task |
| **Redis** | The queue ([Asynq](https://github.com/hibiken/asynq)): one task per run, the scheduler's entries, the notification tasks. Nothing else is kept there |
| **SQLite** | Everything that must last: servers, destinations, jobs, runs with their logs, the backup catalog, users, sessions, the audit trail, settings. One file, in WAL mode |
| **The data directory** | The SQLite file, the secret key, the generated certificate, short-lived private files |
| **Client tools** | `mysqldump` or `mariadb-dump`, `pg_dump`, `pg_dumpall`, `gzip` or `pigz`: they make the dumps. go-webbackup does not read a database's files or speak its replication protocol |
| **rclone** | Writes to S3 and to every rclone destination. A local directory is written by go-webbackup itself |

`serve` and `worker` are the same binary and the same business code (`internal/service`); what differs is who calls
it: HTTP handlers in one, queue tasks in the other. They never talk to each other directly: `serve` writes a run to
SQLite and a task to Redis, the worker picks the task up and writes its progress to SQLite, and the console reads
it from there by polling.

The all-in-one image runs the three under supervisord in one container;
`docker-compose.services.yaml` runs each in its own container on the same image and the same data directory; with the
release binary you start `serve` and `worker` yourself beside your Redis. See
[Install with Docker](install-docker.md) and [Install the binary](install-binary.md).

## One run, from the queue to the catalog

![One run: queued in SQLite and Redis, then for each database a .part file, the dump piped through gzip, verification, and commit or abort](images/diagram-backup-run.png)

1. **Start.** *Run now* in the console, or the job's schedule in the worker. The run is committed to SQLite as
   `queued` first, then a task is put on Redis. A job has at most one queued or running run: a second *Run now*
   answers "this job already has a run queued or running", and a schedule that fires while the previous run is
   still going is **skipped** (and recorded in the system log), never run later.
2. **Pick up.** The worker takes the task. `worker_concurrency` runs execute at the same time (2 by default).
3. **Check the destination.** Before anything is dumped the destination is asked whether it can receive a stream
   and move or copy a file on its side. A run does not start on a destination that cannot.
4. **Connect and list.** The worker connects to the database server (directly, or over SSH) and lists its
   databases; the job's scope turns that list into the run's items, one per database (and `(globals)` for a
   PostgreSQL job of all databases).
5. **For each database, one after the other:**
   - the file's final name and a temporary `.part` name are recorded in SQLite, then the destination opens the
     `.part` file;
   - the dump tool's output is compressed and streamed straight into it, while its SHA-256 and size are computed
     on the way. Nothing is written to the platform's disk;
   - the dump is **verified** (see below). Verified: the `.part` file is renamed to its backup name (*commit*) and
     the catalog row is written in the same transaction that marks the item stored. Not verified, cancelled or
     interrupted: the `.part` file is removed (*abort*).
6. **Finish.** The run ends as `success` (every database stored), `partial` (some), `failed` (none) or
   `cancelled`. Leftover `.part` files of the run are swept.
7. **Retention**, then **notification**: old backups of the databases that were just stored are deleted according
   to the job's retention, and the mail is queued when the job asks for one.

The rule behind steps 5 and 6: **a file has a backup name only if its dump was verified.** A failed, cancelled or
interrupted dump leaves nothing that looks like a backup.

## How a dump is made

A dump is a small POSIX shell script, built in Go for the engine and the database, and fed to `sh -s` **on standard
input**: locally in the worker's container (direct mode), or through an SSH session on the database host (SSH
mode). Passwords are in that script as exported variables (`MYSQL_PWD`, `PGPASSWORD`), so they never appear in a
process argument; every value placed in the script is single-quoted by one function (`executor.Quote`).

| Engine | Command | File |
|---|---|---|
| MySQL, MariaDB | `mysqldump` or `mariadb-dump` (whichever is there) with `--single-transaction --opt --hex-blob --max-allowed-packet=1G -e -c -R --triggers -B`, piped to `pigz` or `gzip` | `.sql.gz` |
| PostgreSQL, a database | `pg_dump -Fc` (custom format, already compressed) | `.dump` |
| PostgreSQL, globals | `pg_dumpall --globals-only`, piped to `pigz` or `gzip`; tried again with `--no-role-passwords` when the account may not read the password hashes | `.sql.gz` |

`--column-statistics=0` is added to a MySQL dump when the installed client knows the option. Connections give up
after 15 seconds without an answer.

What "verified" means:

| Dump | Checks |
|---|---|
| MySQL, MariaDB | The dump tool's own exit status (sent separately, since a pipeline hides it); the gzip stream ends properly; the text ends with the tool's `-- Dump completed` marker; and, when the database has tables, at least one `CREATE TABLE` is in it (the table count is asked before the dump) |
| PostgreSQL, a database | The exit status of `pg_dump`, and the `PGDMP` signature at the start of the file |
| PostgreSQL, globals | The exit status, the gzip stream, and the `-- PostgreSQL database cluster dump complete` marker |

## Destinations behind one interface

Every destination offers the same four operations to a run: **begin** a `.part` file, **commit** it under its
backup name, **abort** it, and **check** that it can do so.

| Kind | Begin | Commit | Abort |
|---|---|---|---|
| Local directory | a new file created exclusively | `fsync`, rename, `fsync` of the directory | remove |
| S3 | `rclone rcat` (multipart upload) | wait for rclone to finish, then `rclone moveto` | interrupt rclone, `rclone deletefile` |
| rclone provider | `rclone rcat` | the same | the same |

For S3 and rclone the configuration is written to a private file for the length of one call, and the path is given
to rclone in the environment; no credential is on its command line. Details and limits per kind are in
[Destinations](destinations.md).

## Interruptions

| What happens | What the run does |
|---|---|
| A user presses *Cancel* | The flag is stored first; a task still waiting is deleted, a running one is signalled. The dump in progress is aborted; databases already stored keep their files. The run ends `cancelled`, and retention does not run |
| The worker is stopped (`SIGTERM`) | The dump in progress is aborted and the run is handed back to the queue; at the next start it resumes, beginning that database again. Databases already stored are not dumped again |
| The run passes its time limit | It ends `failed`, "timed out after N hours" |
| The worker is killed, or Redis loses the task | Once a minute the worker looks for runs that are queued or running with no task left, and ends them as `failed`: "interrupted: no task was left to execute this run". Their `.part` files are removed |
| A database fails | The run goes on with the next one and ends `partial` |

## Queue and scheduler

| Task | Queue | What |
|---|---|---|
| `backup:run` | `default` | Executes one run; its time limit is the run time limit |
| `job:trigger` | `default` | Fired by the scheduler at a job's cron time; it starts a run, or records a skip |
| `notify:run` | `low` | Sends the mail of a finished run, retried when the mail server fails |

The scheduler lives in the worker: every 30 seconds it reads the enabled jobs and brings its cron entries in line
with them, in the configured time zone. That is why there is exactly **one** worker: two would fire every
schedule twice.

## The database

SQLite in WAL mode, with `synchronous=FULL`, foreign keys on and a 10 second busy timeout; each process uses one
connection and takes write locks at the start of a transaction. The schema is created and updated by the processes
themselves at start, one at a time (a file lock).

| Model (`internal/model`) | Holds |
|---|---|
| `User`, `Session` | Console users (password as a bcrypt hash) and their sessions (only the SHA-256 of the token) |
| `Server` | A database server: engine, address, account, TLS mode, direct or SSH, the recorded SSH host key; credentials sealed |
| `Storage` | A destination: kind, its options; the S3 secret key and the rclone configuration sealed |
| `Job` | Server, destination, scope and lists, schedule, retention, notification |
| `Run`, `RunItem` | One execution of a job and one row per database: status, bytes, the file's name, the error, the run's log |
| `Backup` | The catalog: one row per stored file with its path, size, SHA-256, retention class and status (`stored` or `deleted`) |
| `Event` | The audit trail and the system log |
| `Setting` | The settings saved in the console |

"Sealed" is AES-256-GCM with the key file of the data directory: see [Security](security.md).

## The console

A Vue 3 single-page application, styled with Tailwind CSS and built with Vite+ into `web/dist`, which `go:embed`
compiles into the binary. `serve` answers `/api/…` itself, serves the built files, and sends `index.html` for every
other path so that the console's own routes work on reload. There is no CDN and no inline script: fonts and icons
are bundled, and the Content-Security-Policy allows the site's own origin only.

The console holds no state of its own beyond the theme and the language (in the browser's local storage): every
screen is a view of the API, refreshed by polling (a running job every few seconds).

## Source layout

```
cmd/                 Cobra commands: serve, worker, user, healthcheck, version
internal/config      TOML + environment
internal/database    SQLite (WAL) and schema
internal/model       tables
internal/secret      encryption of stored credentials
internal/executor    runs a script locally or over SSH
internal/engine      MySQL/MariaDB and PostgreSQL: list, dump, verify
internal/storage     local, S3 and rclone destinations
internal/service     business rules: servers, jobs, runs, retention, users, audit
internal/jobs        Asynq queue, scheduler and worker
internal/server      Echo API, roles, TLS, embedded console
frontend/            Vue console (src/themes: one file per theme; src/locales/pt-BR: translation)
web/                 go:embed of the built console
docker/              the image's entry point and supervisord configuration; docker/demo: the demo
openspec/            the specification this was built from
```

Handlers bind, call and reply; the rules are in `internal/service`. Every API route is one line of a table in
`internal/server/routes.go` that names its permission and its audit action. See [Development](development.md).

## Limits

- **One host.** `serve` and `worker` share one SQLite file and one data directory. There is no clustering, no
  second worker, no external database.
- **Databases of one run are dumped one after the other.** Parallelism is between runs (`worker_concurrency`).
- **Logical dumps only.** No physical backups, no WAL or binlog archiving, no point-in-time recovery.
- **No restore from the console.** The files are the tools' own formats: see [Restore](restore.md).
- **"Complete or not at all" is as strong as the destination's rename.** A local directory and S3 give it; on an
  rclone provider it depends on that provider's server-side move or copy.
- **The console polls.** There is no push channel: a change shows after the next refresh, a few seconds later.
