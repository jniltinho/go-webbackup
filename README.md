<p align="center">
  <img src="docs/images/cover.jpg" alt="go-webbackup: MySQL, MariaDB and PostgreSQL backups in your browser" width="100%">
</p>

<p align="center">
  <a href="https://github.com/jniltinho/go-webbackup/releases/latest"><img alt="Release" src="https://img.shields.io/github/v/release/jniltinho/go-webbackup?sort=semver&color=blue&label=release"></a>
  <a href="https://github.com/jniltinho/go-webbackup/releases"><img alt="Downloads" src="https://img.shields.io/github/downloads/jniltinho/go-webbackup/total?label=downloads&color=blue"></a>
  <a href="https://github.com/jniltinho/go-webbackup/pkgs/container/go-webbackup"><img alt="Container image" src="https://img.shields.io/badge/ghcr.io-go--webbackup-blue?logo=docker&logoColor=white"></a>
  <a href="LICENSE"><img alt="License: MIT" src="https://img.shields.io/badge/license-MIT-green"></a>
  <a href="https://github.com/jniltinho/go-webbackup/stargazers"><img alt="Stars" src="https://img.shields.io/github/stars/jniltinho/go-webbackup?style=social"></a>
</p>

<p align="center">
  <a href="#-quick-start">Quick start</a> ·
  <a href="#-what-you-get">Features</a> ·
  <a href="#-screenshots">Screenshots</a> ·
  <a href="docs/README.md">Documentation</a> ·
  <a href="https://github.com/jniltinho/go-webbackup/releases/latest">Download</a>
</p>

# go-webbackup

**A web console that backs up your MySQL, MariaDB and PostgreSQL servers on a schedule, for the people who are
tired of maintaining backup scripts in cron.**

Self-hosted in one container, with nothing to install on the database servers. Register a server, say where the
files go, create a job: the dumps are made by the databases' own tools, verified, and kept for as long as you say.
Open source under the MIT license.

<p align="center">
  <img src="docs/images/diagram-simple.svg" alt="Database servers → go-webbackup → S3, a local directory or an rclone provider" width="900">
</p>

## ✨ Why go-webbackup

- 🧰 **No more cron scripts** — jobs with a schedule, a queue and a worker; run one now, follow it live, cancel it.
- ✅ **A backup you can trust** — every dump is verified while it streams and gets its backup name only then. A
  failed or interrupted dump leaves no file that looks like a backup, and each file has its SHA-256 in the catalog.
- 📦 **Bigger than your disk is fine** — dumps are streamed straight to the destination; nothing is spooled.
- ☁️ **Your storage, any storage** — S3 and compatible services, a local directory, or any provider rclone
  supports (SFTP, WebDAV, Google Drive, Azure Blob, Backblaze B2…).
- 🗓️ **Retention that thinks in calendars** — the last N days, one per month, one per year; old backups go only
  after a new one of the same database is safely stored.
- 🔐 **Built for a team** — four roles, an audit trail of every action, stored credentials encrypted, and secrets
  never placed in a process argument or a log.
- 🔓 **Plain files, no lock-in** — `.sql.gz` and `pg_dump` files you restore with `mysql` and `pg_restore`, with
  or without go-webbackup.

## 🚀 Quick start

```bash
docker run -d --name go-webbackup -p 127.0.0.1:8080:8080 -v webbackup-data:/data ghcr.io/jniltinho/go-webbackup:latest
docker exec go-webbackup cat /data/admin-password.txt     # the generated password of "admin"
```

Open <http://localhost:8080>, sign in as `admin`, then: add a **server** and test it, add a **destination**,
create a **job** and press *Run now*.

Prefer Compose? Take [`docker-compose.yaml`](docker-compose.yaml) and run `docker compose up -d` (the same
all-in-one container), or [`docker-compose.services.yaml`](docker-compose.services.yaml) for Redis, the console and
the worker each in its own container. Without Docker, the [release archive](https://github.com/jniltinho/go-webbackup/releases/latest)
holds one binary: [Install on Debian or Ubuntu](docs/install-debian.md) sets it up in `/opt/go-webbackup` with systemd services.

## 📸 Screenshots

<p align="center">
  <img src="docs/screenshots/02-dashboard.png" alt="The dashboard: counts, the latest runs, the last 24 hours and the next scheduled runs" width="100%">
</p>

| Jobs and runs on one screen | A job: what, when, for how long |
|---|---|
| ![Jobs and runs](docs/screenshots/07-jobs.png) | ![The job form](docs/screenshots/08-new-job.png) |
| **A run, with its log** | **The catalog of backups** |
| ![The detail of a run](docs/screenshots/10-run-detail.png) | ![The catalog of backups](docs/screenshots/11-backups.png) |

All the screens, themes included: [docs/screenshots](docs/screenshots/README.md).

## 🧩 What you get

| | |
|---|---|
| **Databases** | MySQL, MariaDB and PostgreSQL, dumped with `mysqldump` / `mariadb-dump`, `pg_dump` and `pg_dumpall` (roles and tablespaces). Reached directly, or over SSH with the tools already on the server |
| **Destinations** | S3 (AWS, RustFS, MinIO…) with multipart upload, a local directory, or a provider picked from the installed rclone's list and configured in a form |
| **Schedule and retention** | All databases or a chosen list; hourly, daily, weekly, monthly or cron, in your time zone; days, months and years of retention; critical databases that hold deletion back when they fail |
| **Runs** | A Redis queue, live progress and log, cancel, e-mail on failure or always; a run interrupted by a restart resumes |
| **Security** | Administrator, Operator, Read-only and Report roles; audit trail with CSV export; credentials encrypted with AES-256-GCM; SSH host keys recorded and checked; HTTPS built in or behind a proxy |
| **Console** | Vue 3 embedded in one Go binary; nine themes, flat or with volume; English and Português (Brasil); no CDN |

What it does not do: physical backups, point-in-time recovery, or restore from the console. The
[documentation](docs/README.md#where-it-stands) says so plainly.

## 📚 Documentation

| | |
|---|---|
| [Install with Docker](docs/install-docker.md) | The image, the two Compose files, the first backup |
| [Install on Debian or Ubuntu](docs/install-debian.md) | Step by step on a real machine: `/opt/go-webbackup` and two systemd services |
| [Install the binary](docs/install-binary.md) | A Linux host with your own Redis; the command line |
| [Deployment](docs/deployment.md) | Every configuration key, the data directory, backing up the console, upgrading |
| [Standalone HTTPS](docs/standalone-https.md) · [Behind a reverse proxy](docs/reverse-proxy.md) | HTTPS from go-webbackup itself, or nginx / Caddy in front |
| [Servers and jobs](docs/servers-and-jobs.md) | Direct or SSH, schedules, retention as it is applied, file names |
| [Destinations](docs/destinations.md) | S3, a local directory, rclone providers, the largest file |
| [Restore](docs/restore.md) | Getting a backup back with the databases' own tools |
| [Security](docs/security.md) · [Architecture](docs/architecture.md) | Secrets, roles, the audit trail; how a run works inside |
| [Themes](docs/themes.md) · [Development](docs/development.md) | The look and its contract; building, testing, releasing |

Everything starts at [docs/README.md](docs/README.md); changes per release are in the [changelog](CHANGELOG.md).

## 🛠 Build from source

```bash
make dist                         # release archives for Linux amd64 and arm64, built inside Docker
make deps && make build-prod      # bin/go-webbackup with the console embedded (Go 1.27, Node 24)
make check                        # gofmt, vet, lint and the tests
```

More in [Development](docs/development.md).

## License

[MIT](LICENSE) © 2026 jniltinho
