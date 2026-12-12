# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.1.1] — 2026-12-12

### Added
- systemd units for the console and the worker (`deploy/systemd`) and a how-to for Debian and Ubuntu that installs
  the release binary in `/opt/go-webbackup` with them ([docs/install-debian.md](docs/install-debian.md)).

### Changed
- Echo v5.4.7 → v5.5.0 (fixes a stack overflow when a response is flushed from a `Before` callback, `Stream` and
  `JSONP` errors that reached the client as an empty success, and binding, router and middleware bugs) and Go
  1.27.4 → 1.27.5. No change to the API, the data or the configuration.
- The Compose files keep the data in directories beside the file (`./data`, and `./redis` in
  `docker-compose.services.yaml`) instead of named volumes; a one-shot `init` service gives `./data` to the
  console's user. They no longer build the image: `make docker` (or `make run`) does. Coming from the named volume: stop the container and copy the volume's content into `./data`
  before the first start.

## [0.1.0] — 2026-12-03

**First public release: a web console that backs up MySQL, MariaDB and PostgreSQL servers to S3, a local directory
or any rclone provider, with jobs, schedules, retention, roles and an audit trail.**

### Added
- Servers: MySQL, MariaDB and PostgreSQL hosts, reached directly or over SSH (key or login and password), with the
  TLS mode of the database connection per server, a connection test that names a missing tool, and the live list
  of databases. In SSH mode the dump runs with the server's own tools and nothing is installed or written there;
  the SSH host key is recorded on the first successful test and required ever after.
- Dumps made by the databases' own tools (`mysqldump` or `mariadb-dump`, `pg_dump -Fc`, `pg_dumpall
  --globals-only`), compressed with `pigz` or `gzip` and streamed to the destination: nothing is spooled on the
  platform's disk.
- Verification of every dump while it streams (the tool's exit status, the end of the gzip stream, the completion
  marker, the tables) under a temporary `.part` name: only a verified dump gets its backup name, and a failed,
  cancelled or interrupted one leaves no file that looks like a backup. The SHA-256 of every file is in the
  catalog.
- Destinations: S3 and compatible services (multipart upload with a configurable part size), a local directory,
  and any storage provider of the installed rclone, picked from a list and configured in a form with that
  provider's own options, or written as a custom `rclone.conf` section. Options that would make rclone run a
  program are refused; a destination that holds backups can only change its name and credentials.
- Jobs: all databases of a server (minus an exclude list) or a chosen list, critical databases, a schedule
  (hourly, daily, weekly, monthly or a cron expression, in the configured time zone) that never overlaps itself,
  and e-mail notification on failure or after every run.
- Retention per job: every backup of the last N days, the first of each month for M months and the first of each
  year for Y years, applied only to the databases a run just stored, and never after a cancelled run or when a
  critical database failed.
- Runs: a Redis queue (Asynq) with a worker and a scheduler; run now and cancel from the console; the live
  progress of a running job (databases done, the current one, bytes, elapsed time) with its log; a run handed back
  to the queue when the worker stops, and ended as failed when it is left without a task.
- The catalog of backups, with size, SHA-256 and retention class, download through the console and deletion.
- Users with four roles (Administrator, Operator, Read-only, Report), sessions with an idle lifetime, a throttle
  on failed sign-ins, and the `go-webbackup user` commands to manage accounts from the shell.
- The audit trail of every change, sign-in, denial, download and test, the system log of what the platform did by
  itself, filters and CSV export.
- Stored credentials encrypted with AES-256-GCM under a key file in the data directory; secrets passed to the dump
  tools through a script on standard input, never as process arguments, and scrubbed from stored errors.
- Settings in the console, in tabs: the console's name and sign-in headline, the mail server with a test message,
  session lifetime, the time limit of a run, log retention and the S3 part size.
- The console: Vue 3 embedded in the binary, a dashboard, jobs and runs on one screen, nine themes each flat or
  with volume, English and Português (Brasil), no CDN, and a Content-Security-Policy limited to its own origin.
- HTTPS served by the console itself, with a generated self-signed certificate or your own, or plain HTTP behind
  a reverse proxy with the `secure_cookie` setting.
- Configuration by a TOML file and `GO_WEBBACKUP_*` environment variables; a health endpoint and a `healthcheck`
  command.
- The all-in-one Docker image (`ghcr.io/jniltinho/go-webbackup`, linux/amd64 and linux/arm64) with Redis, the
  console, the worker, `mariadb-client`, `postgresql-client-18`, `pigz` and `rclone`; `docker-compose.yaml` for
  it, and `docker-compose.services.yaml` with Redis, the console and the worker each in its own container.
- Release archives for Linux amd64 and arm64 with checksums, built by a tag.
- A demo with fictitious data (`docker/demo/compose.yaml` and `scripts/demo-seed.sh`).
- Documentation in [`docs/`](docs/README.md), with diagrams and screenshots.

[0.1.1]: https://github.com/jniltinho/go-webbackup/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/jniltinho/go-webbackup/releases/tag/v0.1.0
