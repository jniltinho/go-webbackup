# Design

## Context

Greenfield project. The reference behaviour is `base/backup_mysql.py` (never committed: it holds real credentials),
and the project shape follows the author's `go-cmdb` and `ad-manager`: a Cobra binary with an Echo v5 API, a Vue 3
SPA built by Vite+ (`vp`) into `web/dist` and embedded with `go:embed`, Asynq on Redis for background work, TOML
plus environment configuration, and an all-in-one image under supervisord. See proposal.md for motivation.

Constraints: one binary, no CGO, SQLite (WAL) for application data, everything in English except the pt-BR
catalogue, and databases that may be far larger than the platform's own disk.

## Goals / Non-Goals

**Goals:**

- One execution path for both engines and both access modes, so every safeguard of the base script is written once.
- A file under a backup name is always a complete, verified dump; retention never removes a database's only good
  backups.
- Constant memory and no local copy, whatever the database size.
- The all-in-one image is enough to run everything; nothing else to install.

**Non-Goals:**

- Restore, custom roles, backup encryption, physical backups and WAL archiving (`pgrwl` is the reference for a
  later change), bucket lifecycle rules.
- Pure-Go dump engines (decision 2).
- Several worker hosts: the web process and the worker share one data volume and one SQLite file.
- A custom CA for database TLS (verification uses the trust store of the machine running the client tool).

## Decisions

### 1. Project layout (same as go-cmdb)

```
main.go                      cmd/{root,serve,worker,user,healthcheck,version}.go
internal/config              TOML + GO_WEBBACKUP_* environment, strict keys
internal/database            GORM + modernc.org/sqlite (pure Go), WAL, schema under a file lock
internal/model               User, Session, Server, Storage, Job, Run, RunItem, Backup, Event, Setting
internal/secret              AES-256-GCM with the key file
internal/executor            run a shell script locally or over SSH (one interface, two transports)
internal/engine              MySQL/MariaDB and PostgreSQL: scripts for test / list / dump, and dump verification
internal/storage             streamed upload with commit/abort, download, delete, probe (local files or rclone)
internal/service             business rules, authorization, audit
internal/jobs                Asynq client, handlers, scheduler provider, reconciliation
internal/server              Echo routes, session and audit middleware, SPA fallback
web/                         embed.go + dist/ (build output; a tracked .gitkeep keeps a clean checkout building)
frontend/                    Vue 3 + JavaScript + Tailwind 4, built with `vp build` into ../web/dist
docker/                      supervisord.conf, entrypoint.sh
```

Handlers only bind and render; rules and authorization live in `internal/service`, as in go-cmdb.

### 2. Native dump tools, not a Go dump library

The dump is made by `mysqldump`/`mariadb-dump` and `pg_dump`. The Go dumpers studied (`JamesStewy/go-mysqldump`,
`jarvanstack/mysqldump`, `DevRockstarZ/go-mysqldump`) read rows through `database/sql`: no routines, triggers or
events, no consistent snapshot, type edge cases, and nothing for PostgreSQL. The projects that back up to S3
(`fahrigunadi/go-mysql-backup-s3`, `GeraAnggaraPutra/go-backup`, `orgrim/pg_back`, `lnsp/pgsql-backup-s3`,
`nicobistolfi/go-postgres-s3-backup`) all shell out to the native tools; from them we take the flow, the globals
dump and checksums of `pg_back`, and the daily/monthly/yearly retention — not code.

- MySQL/MariaDB: `--single-transaction --opt` (which implies `--quick`: rows are streamed, never buffered)
  `--hex-blob --max-allowed-packet=1G -e -c -R --triggers -B -- <db>`, plus `--column-statistics=0` when the client
  knows it. The binary is `mysqldump`, falling back to `mariadb-dump`.
- PostgreSQL: `pg_dump -Fc --no-password` with the database in `PGDATABASE` (an argument containing `=` would be
  read as a connection string). Whole-server jobs add `pg_dumpall --globals-only`, retried with
  `--no-role-passwords` for a user that cannot read `pg_authid`.
- TLS setting → `PGSSLMODE` (`require`, or `verify-full` with `PGSSLROOTCERT=system`); for MySQL the flags depend on
  the client found (`--ssl-mode=REQUIRED|VERIFY_IDENTITY` for Oracle's, `--ssl [--ssl-verify-server-cert]` for
  MariaDB's), detected from `--version`.
- Supported and tested (integration matrix): MariaDB 10.6, 10.11 and 11.4; MySQL 8.0 and 8.4; PostgreSQL 13, 16
  and 18. Other versions may work and are not claimed. In direct mode the image's clients are used
  (MariaDB 10.11 client, PostgreSQL 18 client, which dumps every older supported server); in SSH mode the host's.

### 3. One executor: a shell script on stdin

Every external command is a small POSIX script fed to `sh -s` on **stdin** — locally through `os/exec`, remotely
through an SSH session. The script starts with `export MYSQL_PWD=…` / `export PGPASSWORD=…`, so the password is in
no argument list on either machine and needs no `AcceptEnv` on the SSH server.

Untrusted values (database names come from the server): one single-quote escaping function for the shell, `--`
before positional arguments, `PGDATABASE` instead of a `-d` argument, the name as a hex literal in the one SQL
statement that embeds it, and a path component reduced to `[A-Za-z0-9._-]` (never `.` or `..`) for storage paths.
Tests cover leading dashes, `=`, quotes, `$()`, newlines, slashes and `..`.

Cancel: locally the script's process group is killed; over SSH the session is closed, which closes the pipeline's
stdout — a dump tool dies on its next write. A tool blocked without writing (a long lock wait) is bounded by the
database's own timeouts; the run is recorded as cancelled immediately in either case.

Alternative considered: an SSH port-forward and local client tools. Rejected: `pg_dump` refuses servers newer than
itself, and running on the host compresses before the network.

### 4. Dump pipeline and verification — streamed, no spool

```
{ mysqldump …; echo "exit=$?" >&2; } | ${pigz:-gzip} -c     →  stdout: gzip stream, stderr: messages + exit=N
```

The stream goes, in one pass and with fixed-size buffers, to three writers: the destination upload, a SHA-256
hash, and a gunzip that reads only how lines begin (count of `CREATE TABLE`, presence of `-- Dump completed`).
A byte counter updates the item every few seconds for progress.

A MySQL dump is accepted when **all** hold: the script's own status (the compressor's, last in the pipeline) is 0;
the dump tool's status — printed as `exit=N` because POSIX `sh` has no `pipefail`, and read as the last such line
of stderr — is 0; the transport ended cleanly (process exit or SSH exit-status received); the gzip stream is
well-formed to its end; the trailer is present; and, when the database has base tables (counted just before), at
least one `CREATE TABLE` was seen. This is the base script's check without its false failure on an empty database.

PostgreSQL: `pg_dump` is a single process, so its exit status is direct. Completeness rests on that status plus
transport integrity (a local pipe read to EOF, or an SSH channel — MAC-protected — closed with exit-status 0); the
`PGDMP` magic is only a sanity check that the stream is an archive, not the completeness test. `pg_restore --list`
was considered and left out: it reads the table of contents, not the data blocks, and fails falsely on an archive
from a newer remote `pg_dump`.

Only when the dump is accepted is the upload committed (decision 5). Spooling to local disk first was the first
design and was dropped: it needs free space for the largest dumps of every parallel run on the same volume as
SQLite and Redis.

### 5. Storage: streamed upload with commit / abort

`storage.Begin(rel, part)` returns a writer with `Commit` and `Abort`. `part` is `<name>.<random>.part`, new for
every attempt:

| Kind | Write | Commit | Abort |
|------|-------|--------|-------|
| `local` | Go file `part` (created exclusively) | fsync file, rename, fsync directory | remove `part` |
| `s3`, `rclone` | `rclone rcat part` | close stdin, wait for rclone, then `rclone moveto part <name>` | interrupt rclone, `deletefile part` |

The backup name is always given by an explicit second step. End of stream is not a commit: if the worker dies,
rclone sees its stdin close and may well finish uploading what it has — under that attempt's `part`, which is not
a backup name. Because the retry writes and promotes a different `part`, an uploader that outlived the worker can
never put its truncated bytes where the retry's `moveto` reads. On S3 `moveto` is a server-side copy (multipart
above 5 GiB) and a delete: the object appears under its name complete or not at all.

Supported rclone remotes are those that can receive a stream (`PutStream`) and move or copy on the server side;
`rclone backend features` is read in the destination test and again at the start of every run, and the others are
refused — a remote without `PutStream` would make rclone stage the whole file on local disk, one without
server-side move would download and re-upload it. Limit, stated in the README: the "complete or not at all" rule
is a property of object stores (a copied object appears whole) and of file systems with rename; for another kind
of rclone remote it is as strong as that remote's server-side move.

The intended path and every `part` name of an item are written on the run item before the first byte. When a run
ends, every recorded `part` is removed, and so is `<name>` of an item that was not stored (best effort, logged;
the names stay recorded until the delete succeeds) — this covers a crash between publishing and the catalog
transaction followed by a cancel, and a Commit whose outcome was unknown. The cancel flag is read again just
before `moveto`. A file name carries the run-item id (decision 7) and, from the second attempt on, the attempt
number (`…-<item id>-r2.<ext>`): a `moveto` of an earlier attempt that was already in flight when its worker died
targets that attempt's own name, never the file a later attempt verified and catalogued. When the run ends the
final names of the attempts that were not catalogued are removed with their parts. The image stops the worker with its whole process group, so rclone does not normally outlive it; a
`part` written after the cleanup by an uploader that did survive is an orphan with a non-backup name, and the
README gives the bucket lifecycle rule for `*.part` and incomplete multipart uploads.

rclone runs with a per-call configuration file (mode 0600, in a private directory per process, emptied at start)
and options through `RCLONE_*` environment variables, so an operator can still tune it on the container. The `s3`
section is generated (`provider = Other`, or `AWS` when there is a region and no endpoint; `upload_concurrency = 2`
and `chunk_size` from the setting `s3_chunk_mb`, 64 by default). A stream of unknown size has at most 10 000 parts,
so the largest file is `s3_chunk_mb` × 10 000 — 625 GiB by default for 128 MiB of memory per running dump, about
4.9 TiB at 512. A dump that reaches the limit fails with a message naming the setting. Chunk-level retries are rclone's (`low_level_retries = 10`); a stream cannot be re-sent as a whole, so an
upload that fails after its retries fails the database.

An `rclone` configuration may have several sections (layered remotes); the first is the target. Options that make
rclone execute a program (`*_command`, `ssh`, `metadata_mapper`, `*program*`) are refused both as keys and inside
values (an inline connection string such as `remote = :sftp,ssh='…':`), and only administrators may save a
destination. OAuth remotes whose refresh token rotates are not supported (the refreshed token written to
the temporary file is discarded) — the README says to use key or service-account credentials.

Alternatives: the rclone Go library (ad-manager vendors a patched subset) — global configuration state and a very
large build; `minio-go` for S3 — a second upload implementation for no gain.

### 6. Queue model: one task per run, resumable

- **Start** (`StartRun`, shared by the API and the schedule): insert the run as `queued` and commit — a partial
  unique index on `runs(job_id) WHERE status IN ('queued','running')` makes overlap impossible even between two
  processes. Then enqueue `backup:run {run_id}` with `TaskID("run:<id>")`, `MaxRetry(3)`, `Timeout(run_timeout)`;
  `ErrTaskIDConflict` counts as enqueued (an earlier attempt got through). If the enqueue fails outright the run is
  marked failed; if the process dies between commit and enqueue, reconciliation ends the run as failed.
- **Schedule**: Asynq `PeriodicTaskManager`, provider = enabled jobs' cron specs read from SQLite every 30 s,
  location = configured time zone, task `job:trigger {job_id, cron}` with `MaxRetry(0)`. The handler re-reads the
  job (exists, enabled, same cron spec as the trigger carries) and calls `StartRun`; a conflict is logged as a skip
  and acknowledged — never retried, never run later. The scheduler lives in the worker process, so triggers are
  not produced while no worker runs; the few that a crash leaves in Redis are served at restart and are harmless
  (one late run at most, or a no-op).
- **Execute** (`backup:run`): first execution resolves the scope into items; every execution loops over items not
  yet finished, sequentially. Per item: begin upload → dump → verify → commit → one SQLite transaction marks the
  item stored and inserts the catalog row. A database failure is data, not a task error. Then status, retention
  and `notify:run {run_id}` (queue `low`, `TaskID("notify:<id>")`, `MaxRetry(5)`) — all idempotent on redelivery.
  The worker serves both queues (`default`, `low`).
- **Cancel**: the API sets `cancel_requested` in SQLite first, then `DeleteTask` (pending) or `CancelProcessing`
  (active); when no task is left afterwards the API itself marks the run cancelled. The handler checks the flag
  before each item, before publishing a file, and when its context ends: flag set → run `cancelled`,
  task acknowledged; context ended without the flag (worker stopping) → error returned, Asynq redelivers.
- **Terminal handling without a restart**: a handler on its last attempt, or past its deadline, marks the run failed
  itself. A reconciliation loop in the worker (every minute, and at start) marks failed any run `queued`/`running`
  for more than two minutes whose `run:<id>` task is absent, archived or completed.

Sequential databases inside a run (as the base script) keep the load on a database server predictable; parallelism
is between runs (`worker_concurrency`, default 2). A task per database was considered: per-database retry and
parallelism, at the price of a fan-in step to decide retention.

### 7. Naming, catalog and retention

Path: `<server>/<db>/<db>-<YYYYMMDD_HHMM>-<item id>[-r<attempt>].<ext>`, components made path-safe; the item id is unique in the
application, so no two runs or jobs can address the same object, and the catalog keeps the real names. PostgreSQL
globals are the run item `(globals)`: `<server>/_globals/globals-<stamp>-<item id>.sql.gz`, a gzip SQL stream
verified like a MySQL dump (pipeline status, gzip end, the `cluster dump complete` trailer). `pg_dumpall` output is
captured whole before anything is written, so the `--no-role-passwords` retry never mixes with a refused attempt.
The item counts for the run's status. Retention never classifies globals by themselves: the globals of a run are
kept exactly as long as at least one database dump of that same run is stored, and deleted with the last of them —
and only by a run that stored its own globals: while the globals keep failing, every older globals file stays.

Retention is computed from the catalog only, per server, job and database — a job pointed at another server
starts a new history and never deletes the backups of the previous one — after a run that was not cancelled,
stored at least one database and had no failed critical database, and only for the databases stored in that run:

- keep if younger than N days (`daily`);
- keep the first stored backup of each calendar month for M months (`monthly`), of each year for Y years (`yearly`);
  the class is written on the catalog row. No file is copied: a monthly backup is a daily one that is kept longer.
- N = 0 disables deletion altogether.

Files are never discovered by listing the destination (the base script deleted `*.gz` by age in the folder).
Deletion uses the destination recorded on the catalog row; a failed delete leaves the row as stored for the next
run. Because the catalog addresses files by destination, a destination's location fields are frozen while it holds
stored backups or a job using it has a run queued or running (credentials and name stay editable).

### 8. SSH

`golang.org/x/crypto/ssh`, key (optional passphrase) or password, dial and handshake 15 s. The host key is pinned
on the server record: an administrator's **test** of a server without a pin records the key (trust on first use,
fingerprint shown); every other session requires the pin and aborts on mismatch before authentication; changing
the SSH host or port clears it. A keep-alive request every 30 s must be answered within 15 s or the session fails.

### 9. Authentication, roles, audit

- Local users, bcrypt, minimum password length 10. Opaque random session token in an HTTP-only, `SameSite=Lax`
  cookie (`Secure` when `secure_cookie` is set, for deployments behind HTTPS); only its SHA-256 is stored; idle
  expiry.
- CSRF: every unsafe request, sign-in included, must carry `X-Requested-With` and, when it has an `Origin`, that
  origin must be the request's own host. The API sends no CORS headers, so a foreign page gets no credentialed
  access and its preflight for the custom header fails.
- Roles are fixed sets of permissions checked by one middleware per route: `admin` everything; `operator` reads,
  run/cancel, tests, database listing, download; `read` reads only; `report` dashboard, runs, catalog and audit.
- First start with no user: `admin` gets `admin_password` from the configuration, or a generated password written
  to `<data>/admin-password.txt` (0600) — the log names the file only.
- Every route is registered through one table giving its permission and action name; a test walks the table as
  each role. Sign-out and own-password change need only a session.
- Audit: the same middleware writes an `Event` row for every unsafe request, sign-in/out, download, test and
  refusal — time, user, role, client address, action, target and result. CLI user commands write the same rows
  with the actor `cli:<os user>`. The row is written right after the change by the same call, not in its
  transaction: a crash between the two loses that entry (accepted; the change itself is durable). CSV export
  prefixes cells that start with `=`, `+`, `-`, `@`, tab or CR with an apostrophe. System
  events (schedule, run end, retention, reconciliation, notification failures, process start) are written by the
  service with kind `system`. No update or delete route exists; rows older than `log_retention_days` are pruned by
  the worker.
- Secrets are AES-256-GCM blobs in their own columns; DTOs expose `has_…` booleans. Every tool error passes through
  a masker that replaces the secrets of the server or destination in use before it is stored, logged or e-mailed.
- In-memory sign-in throttle per username and per address.

### 10. SQLite with two processes

WAL, `busy_timeout=10000`, `synchronous=FULL` (a catalog row acknowledged before retention deletes its
predecessor survives a power cut), transactions started `IMMEDIATE` (no read-to-write upgrade to
deadlock on), one connection per process. Opening the database — migration and creation of the secret key — runs
under an exclusive `flock` on `<data>/.lock`, so the web process and the worker starting together initialise once.
A test starts two processes on an empty directory and has both write concurrently.

### 11. Frontend

- Vue 3 Composition API in plain JavaScript (as in `ad-manager`), `vue-router`, no state library, icons from `lucide-vue-next`, fonts from
  `@fontsource` — all bundled, nothing from a CDN.
- **Themes** as in ad-manager: `src/style.css` declares the role contract with Tailwind 4 `@theme`;
  `src/themes/<id>.css` sets only those roles under `:root[data-theme='<id>']`; `src/themes.js` is the registry.
  First set: `steel` (light), `graphite` (dark), `tape` (dark, terminal green) and `high-contrast`. The first visit
  takes `steel` or `graphite` from `prefers-color-scheme`. Radius is 0 everywhere.
- **Dialogs, as in go-cmdb**: one base `components/Modal.vue` (focus trap, Escape, `top: 5vh`, max height `90vh`,
  fixed header and footer, scrolling body) and every form in its own file under `components/dialogs/`
  (`ServerDialog`, `StorageDialog`, `JobDialog`, `DatabasePickerDialog`, `RunDetailDialog`, `UserDialog`,
  `ChangePasswordDialog`, `AboutDialog`). `dialogs.js` gives promise-based `confirm`/`alert`, `toasts.js` the toast
  queue; pages never use native dialogs.
- **Screen sizes**: the root font size steps with the viewport width (1920 → 14 px, 2560 → 16 px, 3840 → 22 px) and
  every size in the contract is in `rem`, so the console scales as a whole; content is full width, secondary
  columns hide below 1920.
- i18n: English source strings through `t('…')`, catalogue in `src/locales/pt-BR/*.js`, a unit test that every key
  used has an entry.
- A running run is followed by polling its detail every 2 s; no WebSocket.

### 12. Image

`node` stage (`npm ci && vp build`) → `golang` stage (`CGO_ENABLED=0`) → `debian:bookworm-slim` with
`redis-server`, `supervisor`, `mariadb-client`, `postgresql-client-18` from the PGDG repository, `pigz`, and the
`rclone` binary copied from the official image at a pinned version. The console serves plain HTTP, HTTPS with a
self-signed certificate generated once into `/data` (ECDSA P-256, names from `tls_hosts`), or HTTPS with a supplied
certificate and key (`tls_mode = off | self-signed | cert`); the health check accepts the console's own
certificate on loopback. User `webbackup` (uid 10001), volume `/data`,
Redis bound to 127.0.0.1 with AOF in `/data/redis` so queued runs survive a restart. `.dockerignore` keeps `base/`,
configuration, databases and keys out of the build context. `healthcheck` calls `/api/health` (SQLite, Redis, at
least one Asynq server). Supervisord programs: `redis` (10), `web` (20), `worker` (30), as in go-cmdb.

## Risks / Trade-offs

- [A stream cannot be re-uploaded: an upload that fails after rclone's chunk retries fails that database] → the
  database is dumped again on the next run or a manual run; the alternative needs a local copy of every dump.
- [A killed worker can leave an unfinished multipart upload in a bucket (invisible, but billed)] → rclone is
  interrupted, not killed, on abort; the README recommends a bucket rule that aborts incomplete uploads.
- [`pg_dump -Fc` compresses on one core] → acceptable for a streamed logical dump; parallel directory-format dumps
  and physical backups belong to the later change on very large clusters.
- [A long `--single-transaction` dump keeps an old snapshot open on a busy server] → inherent to consistent logical
  dumps; schedule large jobs off-peak.
- [The image's MariaDB client against MySQL 8.4 may meet incompatibilities] → covered by the integration test; SSH
  mode uses the server's own client.
- [SSH mode needs `sh`, `gzip` and the client tools on the database host] → the connection test checks them and
  names what is missing.
- [An rclone configuration is administrator-supplied] → command-running keys refused, administrators only, process
  unprivileged; an administrator is trusted with every credential in the system anyway.
- [Trust on first use for SSH host keys] → the fingerprint is shown in the server dialog for comparison.
- [Database TLS verification depends on the trust store where the client runs] → documented; SSH mode is the
  recommended path across untrusted networks.
- [In-memory sign-in throttle resets on restart] → acceptable for a single web process.

## Migration Plan

New deployment: start the image with a volume, sign in as `admin`, register a storage and the servers, create jobs
that mirror the crontab lines, run each once manually, then remove the crontab entries. Rollback is re-enabling the
crontab line; the script and its files are untouched by this system.
