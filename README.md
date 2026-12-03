# go-webbackup

A web console for backing up **MySQL, MariaDB and PostgreSQL** servers to **S3** (AWS, RustFS, MinIO…), a
**local directory** or any storage provider **rclone** supports — with jobs, schedules, a queue, retention, users with roles and an
audit trail. One binary (the console is embedded), one all-in-one Docker image.

- Go, [Echo](https://echo.labstack.com), [Asynq](https://github.com/hibiken/asynq) (Redis queue), SQLite (WAL,
  through the pure Go [modernc.org/sqlite](https://modernc.org/sqlite)), Cobra CLI
- Vue 3, Tailwind CSS, [Vite+](https://viteplus.dev) (`vp`); English and Português (Brasil); nine themes, each flat
  or with volume
- Dumps are made by the native tools (`mysqldump`/`mariadb-dump`, `pg_dump`, `pg_dumpall`) and **streamed** to the
  destination: a database larger than the platform's disk is fine

## Quick start

```bash
docker compose up -d --build
```

Open <http://localhost:8080> and sign in as `admin`. The first start generates its password into the data volume:

```bash
docker exec go-webbackup cat /data/admin-password.txt
```

(or set `GO_WEBBACKUP_ADMIN_PASSWORD` before the first start). Then, in the console: add a **server**, test it,
add a **destination**, create a **job** and press *Run now*.

The published image is `ghcr.io/jniltinho/go-webbackup` (tags `latest`, `X.Y.Z`, `X.Y`):

```bash
docker run -d --name go-webbackup -p 127.0.0.1:8080:8080 -v webbackup-data:/data ghcr.io/jniltinho/go-webbackup:latest
```

The image runs Redis, the console (`go-webbackup serve`) and the worker (`go-webbackup worker`) under
supervisord, as an unprivileged user, and ships `mariadb-client`, `postgresql-client-18`, `pigz` and `rclone`.
Everything it keeps is in `/data`.

## How a backup is made

| | |
|---|---|
| **Direct** | the platform's own client tools connect to the database port |
| **SSH** | the dump runs on the server with the tools installed there and comes back through the SSH session (key or login and password). Nothing is installed or written on the server. The SSH host key is recorded on the first *Test* and checked ever after |

A job backs up **all databases** of a server (as they are at each run, minus an exclude list) or the **selected**
ones, picked from the server's live list. Every database becomes one file:

```
<server>/<database>/<database>-<YYYYMMDD_HHMM>-<id>.sql.gz     MySQL / MariaDB (gzip; "-r2" after <id> on a retried attempt)
<server>/<database>/<database>-<YYYYMMDD_HHMM>-<id>.dump       PostgreSQL (pg_dump custom format)
<server>/_globals/globals-<YYYYMMDD_HHMM>-<id>.sql.gz          PostgreSQL roles and tablespaces
```

### Destinations

| | |
|---|---|
| **S3** | AWS S3 and compatible services (RustFS, MinIO, …): endpoint, region, bucket, prefix, keys |
| **Local directory** | a directory the platform can write to (in the container, a mounted volume) |
| **Storage provider through rclone** | SFTP, FTP, WebDAV, SMB, Google Drive, Dropbox, Box, Azure Blob, Backblaze B2, Google Cloud Storage, Swift… — every provider of the [rclone](https://rclone.org) that is installed, picked from a list and configured in a form with that provider's own options. *Custom configuration* takes a section of `rclone.conf` written by hand (layered remotes such as crypt, or anything the form does not cover) |

About the rclone providers:

- the form asks what rclone asks: the option names and their help are rclone's, in English; advanced options go
  under *Other options* as `name = value` lines ([rclone's documentation](https://rclone.org/overview/) lists
  them per provider);
- passwords are stored the way rclone stores them, inside the encrypted configuration; no credential is shown
  again — an empty secret field keeps the stored one;
- **OAuth providers** (Google Drive, Dropbox, Box, …): on a computer with a browser run
  `rclone authorize "drive"` (the provider's rclone name) and paste the JSON it prints into *token*. When rclone
  refreshes the token the platform stores the new one. Two operations overlapping on the same destination each
  refresh on their own: harmless for Google, Dropbox and Microsoft, a risk where a refresh token is single-use
  (Box) — give such a destination to one job at a time;
- **SFTP**: rclone checks the server's host key only when `known_hosts_file` is set — put it under *Other
  options* (for example `known_hosts_file = /data/known_hosts`, a file in the data volume);
- a provider must be able to receive a stream and to move or copy on its side: the *Test* button and every run
  check it. OneDrive, pCloud, Mega and a few others cannot receive a stream and are refused with that reason —
  the platform never stages a dump on its own disk. WebDAV depends on the server (`vendor`): Nextcloud, ownCloud
  and rclone do, a plain server does not;
- while a destination holds backups only its credentials can change, not its provider, path or other options.

A dump is verified while it streams (exit status of the tool, end of the gzip stream, completion marker, table
count) and is written under a temporary `.part` name; only a verified dump gets its backup name. A failed,
cancelled or interrupted dump leaves no file that looks like a backup. The SHA-256 of every file is in the catalog.

### Settings in the console

*Settings* (administrators) has one tab per subject:

- **General** — the console's name (header, browser tab, subject of every mail) and the headline of the sign-in page;
- **E-mail (SMTP)** — the mail server of the job notifications, with a test message;
- **Operation** — session lifetime, the time limit of a run, how long the audit trail and the system log are
  kept, and the part size of an S3 upload. These start from `config.toml` (or the `GO_WEBBACKUP_*` variables);
  once saved in the console, the saved value is the one used, by the console and by the worker alike;
- **Platform** — read-only: version, time zone, address, HTTPS mode, data directory, concurrent runs, Redis.
  These are what a process needs before it can read the database, so they stay in `config.toml`.

### Retention

Per job: keep the backups of the last **N days**, the first backup of each month for **M months** and the first
of each year for **Y years**. Old backups of a database are deleted only after a new backup of *that* database
was stored in the same run — never when the run was cancelled, stored nothing, or a database marked *critical*
failed. `N = 0` keeps everything.

### Large databases

- nothing is spooled: memory and disk use on the platform do not grow with the size of the dump;
- S3 uploads are multipart with `s3_chunk_mb` parts (64 MiB → at most 625 GiB per file; raise it for more);
- `pigz` compresses in parallel when present; `--single-transaction` keeps InnoDB tables unlocked;
- a run has a time limit (`run_timeout_hours`, 24 by default);
- add a lifecycle rule to the bucket that removes incomplete multipart uploads and `*.part` objects after a day.

### Restore

```bash
gunzip -c shop-20261203_0305-42.sql.gz | mysql -u root -p                 # MySQL / MariaDB
pg_restore -U postgres -d shop --clean --if-exists shop-20261203_0305-42.dump  # PostgreSQL
gunzip -c globals-20261203_0305-40.sql.gz | psql -U postgres               # roles, before the databases
```

## Encryption

- **Database connection** (per server): client default, disabled, required, or required with the certificate
  verified.
- **Console** (`tls_mode`): `off` (plain HTTP, e.g. behind a reverse proxy — then set `secure_cookie = true`),
  `self-signed` (a certificate is generated once and kept in the data directory) or `cert` (`tls_cert_file` and
  `tls_key_file`, a certificate issued for the console's name).
- Stored passwords and keys are encrypted (AES-256-GCM) with `<data>/webbackup.key`. **Back that file up with
  the database**: without it no stored credential can be read.

## Users and roles

| Role | Can |
|---|---|
| Administrator | everything: servers, destinations, jobs, users, settings, audit |
| Operator | run and cancel jobs, test connections, list databases, download backups |
| Read-only | see servers, destinations, jobs, runs and backups |
| Report | see the dashboard, runs, backups and the audit trail, and export it (CSV) |

Every change, sign-in, denial, download and test is recorded in the audit trail; the platform's own events (runs,
retention, mail) in the system log. Both live in the SQLite database and are pruned after `log_retention_days`.

```bash
docker exec -it go-webbackup go-webbackup user add maria --role operator --name "Maria Silva"
docker exec -it go-webbackup go-webbackup user passwd admin
docker exec go-webbackup go-webbackup user list
```

## Configuration

A TOML file (`--config`, or `GO_WEBBACKUP_CONFIG`) and/or `GO_WEBBACKUP_<KEY>` environment variables; the
environment wins. Every key, with its default, is described in [`config.toml.example`](config.toml.example).

| Variable | Default | |
|---|---|---|
| `GO_WEBBACKUP_ADDR` | `127.0.0.1:8080` (`0.0.0.0:8080` in the image) | listen address |
| `GO_WEBBACKUP_DATA_DIR` | `data` (`/data` in the image) | database, key, certificate |
| `GO_WEBBACKUP_REDIS_ADDR` | `127.0.0.1:6379` | queue |
| `GO_WEBBACKUP_TIMEZONE` | `Local` | schedules and file names |
| `GO_WEBBACKUP_TLS_MODE` | `off` | `off`, `self-signed`, `cert` |
| `GO_WEBBACKUP_WORKER_CONCURRENCY` | `2` | runs in parallel |
| `GO_WEBBACKUP_ADMIN_PASSWORD` | generated | first start only |

## Building

Nothing but Docker is needed:

```bash
make dist      # dist/go-webbackup_<version>_linux_{amd64,arm64}.tar.gz and checksums.txt (Dockerfile.build)
make docker    # the all-in-one image
make run       # docker compose up on http://localhost:8080
```

With Go 1.27 and Node 24 installed:

```bash
make deps && make build-prod      # bin/go-webbackup with the console embedded
make check                        # gofmt, vet, lint, Go and frontend tests
cd frontend && npx vp dev         # console with hot reload, /api proxied to 127.0.0.1:8080
```

Without Docker the binary needs a Redis server and, on the same machine, the client tools for direct mode:

```bash
go-webbackup serve  --config config.toml &
go-webbackup worker --config config.toml
```

Releases: a `vX.Y.Z` tag builds the archives and the GitHub Release (`.github/workflows/release.yml`) and
publishes the image to GitHub Packages (`.github/workflows/docker.yml`). The steps are in
[`.claude/skills/create-release`](.claude/skills/create-release/SKILL.md).

## Layout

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
openspec/            the specification this was built from
```

## Limits

- Logical dumps only: no physical backups, no WAL / binlog archiving, no point-in-time recovery.
- Restore is done with the databases' own tools (above), not from the console.
- The bundled MySQL client is MariaDB's; for a server it cannot talk to, use SSH mode and the server's own tools.
