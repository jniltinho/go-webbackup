<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="images/logo-dark.svg">
    <img src="images/logo-light.svg" alt="go-webbackup" width="320">
  </picture>
</p>

# go-webbackup documentation

**go-webbackup** is a web console that backs up MySQL, MariaDB and PostgreSQL servers. You register the database
servers, say where the files go (an S3 bucket, a local directory or any storage provider rclone supports), and
create jobs that say which databases are dumped, when, and for how long the files are kept. The dumps are made by
the databases' own tools, directly or over SSH, streamed to the destination and verified before they get a backup
name. It is one Go binary with the console inside (Echo, Asynq on Redis, GORM on SQLite, Cobra; Vue 3 and Tailwind
for the console), published as release archives and as an all-in-one Docker image.

## Where to start

| I want to… | Read |
|---|---|
| **Try it in one container** | [Install with Docker](install-docker.md) |
| Install on a Debian or Ubuntu machine, as systemd services in `/opt/go-webbackup` | [Install on Debian or Ubuntu](install-debian.md) |
| Run the release binary on a Linux host, with my own Redis | [Install the binary](install-binary.md) |
| Set the configuration keys, know what is in the data directory, back up the console itself, upgrade | [Deployment](deployment.md) |
| Serve HTTPS from go-webbackup itself, self-signed or with my certificate | [Standalone HTTPS](standalone-https.md) |
| Put it behind nginx or Caddy | [Behind a reverse proxy](reverse-proxy.md) |
| Register a server, create a job, schedule it, set the retention and follow a run | [Servers and jobs](servers-and-jobs.md) |
| Choose where the files go: S3, a local directory or an rclone provider | [Destinations](destinations.md) |
| Get a backup out and restore it | [Restore](restore.md) |
| Understand how it works inside | [Architecture](architecture.md) |
| Know how secrets, sessions and roles are handled, and what is audited | [Security](security.md) |
| Change the look, or add a theme | [Themes](themes.md) |
| Build, test and release it | [Development](development.md) |
| See the screens | [Screenshots](screenshots/README.md) |
| See what each release brings | [Changelog](../CHANGELOG.md) |

## Run it your way

| | For | What runs |
|---|---|---|
| **All-in-one image** | One host with Docker, a first look, production on one machine | Redis, `go-webbackup serve` and `go-webbackup worker` under supervisord, with `mariadb-client`, `postgresql-client-18`, `pigz` and `rclone`; state in `/data` |
| **Compose, all in one** | The same container, described in a file | [`docker-compose.yaml`](../docker-compose.yaml): `docker compose up -d` pulls the published image and keeps the data in `./data` beside the file |
| **Compose, one container per service** | Separate logs, restarts and limits for each process, and a Redis of its own | [`docker-compose.services.yaml`](../docker-compose.services.yaml): `redis`, `web` (`go-webbackup serve`) and `worker` (`go-webbackup worker`) on the same image and the same data volume |
| **Release binary** | A Linux host without Docker | `go-webbackup serve` and `go-webbackup worker`, a Redis server you provide, and the client tools you install |

Every release publishes on [GitHub](https://github.com/jniltinho/go-webbackup/releases):

| File | What it holds |
|---|---|
| `go-webbackup_<version>_linux_amd64.tar.gz` | The binary (console embedded), `README.md` and `config.toml.example` |
| `go-webbackup_<version>_linux_arm64.tar.gz` | The same, for arm64 |
| `checksums.txt` | The SHA-256 of both archives |

and the image for `linux/amd64` and `linux/arm64` as `ghcr.io/jniltinho/go-webbackup:<version>`, `:<major>.<minor>`
and `:latest` (a pre-release tag moves neither `:<major>.<minor>` nor `:latest`). It is Linux only.

![The pieces of go-webbackup: the browser reaches serve; serve puts runs on Redis; the worker dumps the database servers and writes to the destinations](images/diagram-overview.png)

## Components

| Component | What it is | Where it runs |
|---|---|---|
| `go-webbackup serve` | The web console and its JSON API (`/api`), sessions, roles and the audit trail | the container, or your host |
| `go-webbackup worker` | The queue worker: it executes the runs, fires the schedules, applies the retention, sends the notifications | beside `serve`, on the same data directory |
| `go-webbackup user` | Console users from the shell: `add`, `passwd`, `role`, `del`, `list` | anywhere the data directory is |
| `go-webbackup healthcheck` | Exits 0 when the console, the database, Redis and a worker are up | the image's health check |
| `go-webbackup version` | Prints the version | |
| Redis | The job queue (Asynq) | in the image; yours with the binary |
| SQLite (WAL) | Servers, destinations, jobs, runs, the backup catalog, users, the audit trail, settings | one file in the data directory |
| Client tools | `mysqldump` or `mariadb-dump`, `pg_dump`, `pg_dumpall`, `gzip` or `pigz` | in the image for direct mode; on the database server for SSH mode |
| rclone | Writes to S3 and to every rclone destination | in the image; yours with the binary |

## What you can do

| Area | In the console |
|---|---|
| **Servers** | Register MySQL, MariaDB and PostgreSQL servers, reached directly or over SSH; test them; list their databases |
| **Destinations** | S3 and compatible services, a local directory, or a provider picked from the catalog of the installed rclone; test them |
| **Jobs** | All databases or a chosen list, a schedule, retention by days, months and years, critical databases, e-mail notification |
| **Runs** | Run now, cancel, follow the progress and the log while it runs |
| **Backups** | The catalog of every stored file with its size and SHA-256; download; delete |
| **Users** | Four roles: Administrator, Operator, Read-only, Report |
| **Audit** | Every change, sign-in, denial, download and test, and the platform's own events; export to CSV |
| **Settings** | The console's name, the mail server, session and run limits, log retention, S3 part size |
| **Look** | Nine themes, each flat or with volume; English and Português (Brasil) |

## Two layers of configuration

- **`config.toml` and `GO_WEBBACKUP_*` variables**: what a process needs before it can read the database (listen
  address, data directory, Redis, time zone, HTTPS mode, concurrent runs). Every key is in
  [Deployment](deployment.md#configuration-keys) and in [`config.toml.example`](../config.toml.example).
- **Settings, in the console** (administrators): the console's name, the mail server, session lifetime, the time
  limit of a run, how long the logs are kept and the S3 part size. They are stored in the database and used by the
  console and the worker alike. See [Deployment](deployment.md#settings-in-the-console).

## Screens

| Dashboard | Jobs and runs |
|---|---|
| ![Dashboard](screenshots/02-dashboard.png) | ![Jobs and runs](screenshots/07-jobs.png) |

| New job | A run, with its log |
|---|---|
| ![New job](screenshots/08-new-job.png) | ![Run detail](screenshots/10-run-detail.png) |

All of them: [screenshots/README.md](screenshots/README.md).

## Diagrams

| | |
|---|---|
| [The pieces](images/diagram-overview.png) | [One run, from the queue to the catalog](images/diagram-backup-run.png) |
| [The all-in-one image](images/diagram-deploy-docker.png) | [The release binary on a host](images/diagram-deploy-binary.png) |
| [Behind a reverse proxy](images/diagram-deploy-reverse-proxy.png) | [Standalone HTTPS](images/diagram-deploy-standalone-https.png) |

Each has its SVG source beside it in [`images/`](images/); the logos are `images/logo.svg` (the mark),
`images/logo-light.svg` and `images/logo-dark.svg`.

## Where it stands

This documentation describes what the code does. What go-webbackup does not do, so you can plan around it:

- **Logical dumps only**: no physical backups, no WAL or binlog archiving, no point-in-time recovery.
- **Restore is done with the databases' own tools**, not from the console: see [Restore](restore.md).
- **The dump files are not encrypted by go-webbackup**. Stored credentials are; for encrypted files use a
  destination that encrypts, such as an rclone crypt remote in a [custom configuration](destinations.md#custom-configuration).
- **One data directory**: `serve` and `worker` share one SQLite file, so they run on the same host (or the same
  container). Several worker hosts are not supported.
- **The bundled MySQL client is MariaDB's**. For a server it cannot talk to, use SSH mode and the server's own
  tools.
- **Linux only**, amd64 and arm64.

## For developers

Go at the repository root (`cmd/`, `internal/`), the Vue console in `frontend/`, built into `web/dist` and embedded
in the binary. `make check` runs everything a commit must pass. The rules of the code base are in
[AGENTS.md](../AGENTS.md), the specification in [`openspec/`](../openspec/), and the rest in
[Development](development.md).
