# Deployment

This page is the reference for running go-webbackup once it is installed: how the configuration is read, every
key with its `GO_WEBBACKUP_*` variable, the settings that live in the console instead, what the data directory
holds, how to back up the console itself, how to upgrade, and what to size for large databases. Installing is in
[Install with Docker](install-docker.md) and [Install the binary](install-binary.md).

## How the configuration is read

1. The defaults.
2. A TOML file, when one is named: `--config FILE` (`-c`), or the variable `GO_WEBBACKUP_CONFIG`. Every key is
   optional. A key the binary does not know is an error that names it, and nothing starts.
3. `GO_WEBBACKUP_<KEY>` environment variables, which win over the file.

`serve`, `worker` and the `user` commands all read it the same way, and `serve` and `worker` must be given the same
values. A change needs a restart of both.

## Configuration keys

| Key | Variable | Default | What |
|---|---|---|---|
| `addr` | `GO_WEBBACKUP_ADDR` | `127.0.0.1:8080` (`0.0.0.0:8080` in the image) | Address the console listens on |
| `data_dir` | `GO_WEBBACKUP_DATA_DIR` | `data` (`/data` in the image) | Where the SQLite database, the secret key, the generated certificate and temporary files live |
| `redis_addr` | `GO_WEBBACKUP_REDIS_ADDR` | `127.0.0.1:6379` | Redis used by the job queue |
| `redis_password` | `GO_WEBBACKUP_REDIS_PASSWORD` | empty | Its password |
| `secret_key_file` | `GO_WEBBACKUP_SECRET_KEY_FILE` | `<data_dir>/webbackup.key` | The key that encrypts stored passwords and keys, created on the first start |
| `timezone` | `GO_WEBBACKUP_TIMEZONE` | `Local` | Time zone of the schedules and of the dates in file names, for example `America/Sao_Paulo`; `Local` follows the system |
| `session_hours` | `GO_WEBBACKUP_SESSION_HOURS` | `12` | A session ends after this many hours without use |
| `worker_concurrency` | `GO_WEBBACKUP_WORKER_CONCURRENCY` | `2` | Runs executed at the same time by the worker |
| `run_timeout_hours` | `GO_WEBBACKUP_RUN_TIMEOUT_HOURS` | `24` | A run that lasts longer is stopped and marked failed |
| `log_retention_days` | `GO_WEBBACKUP_LOG_RETENTION_DAYS` | `180` | Audit and system log entries older than this are removed; `0` keeps them all |
| `s3_chunk_mb` | `GO_WEBBACKUP_S3_CHUNK_MB` | `64` | Part size of an S3 upload, 5 to 5120; one file is at most 10 000 parts |
| `admin_password` | `GO_WEBBACKUP_ADMIN_PASSWORD` | empty | Password of the first administrator, read on the first start only; empty generates one into `<data_dir>/admin-password.txt` |
| `tls_mode` | `GO_WEBBACKUP_TLS_MODE` | `off` | HTTPS for the console: `off`, `self-signed` or `cert` ([Standalone HTTPS](standalone-https.md)) |
| `tls_cert_file` | `GO_WEBBACKUP_TLS_CERT_FILE` | empty | The certificate, for `tls_mode = "cert"` |
| `tls_key_file` | `GO_WEBBACKUP_TLS_KEY_FILE` | empty | Its key |
| `tls_hosts` | `GO_WEBBACKUP_TLS_HOSTS` | empty | Extra names or addresses for the self-signed certificate, comma separated |
| `secure_cookie` | `GO_WEBBACKUP_SECURE_COOKIE` | `false` | Marks the session cookie `Secure` when a proxy ends HTTPS in front of the console ([Behind a reverse proxy](reverse-proxy.md)); always on when `tls_mode` is not `off`. As a variable: `1` or `true` |

`session_hours`, `worker_concurrency` and `run_timeout_hours` must be at least 1. Four of these keys
(`session_hours`, `run_timeout_hours`, `log_retention_days`, `s3_chunk_mb`) are only starting values: once
*Settings → Operation* is saved in the console, the saved value is the one used.

Two more variables are not configuration keys:

| Variable | What |
|---|---|
| `GO_WEBBACKUP_CONFIG` | The configuration file, when `--config` is not given |
| `GO_WEBBACKUP_PASSWORD` | The password for `go-webbackup user add` and `user passwd`, instead of typing it |

rclone reads its own `RCLONE_*` variables from the environment of the worker and the console, so an rclone option
can be set for every destination that way. The platform sets `RCLONE_CONFIG`, `RCLONE_RETRIES`,
`RCLONE_LOW_LEVEL_RETRIES`, `RCLONE_CONTIMEOUT` and `RCLONE_STATS` itself.

## Settings in the console

*Settings* (administrators only) has one tab per subject. They are stored in the database and read where they are
used, so a change reaches the console and the worker without a restart.

| Tab | What it sets |
|---|---|
| **General** | The console's name (header, browser tab, subject of every mail; up to 40 characters) and the headline of the sign-in page (up to 80) |
| **E-mail (SMTP)** | The mail server of the job notifications: server, port, user, password, the address the mail comes from, and a test message |
| **Operation** | Session lifetime (1 to 720 hours), the time limit of a run (1 to 720 hours), how long the audit trail and the system log are kept (0 to 3650 days, 0 keeps everything) and the part size of an S3 upload (5 to 5120 MiB) |
| **Platform** | Read-only: version, time zone, address, HTTPS mode, data directory, concurrent runs, Redis. These are what a process needs before it can read the database, so they stay in `config.toml` |

![Settings, the General tab](screenshots/15-settings.png)

About the mail server: port 465 is spoken with TLS from the first byte; any other port (587 by default) uses
STARTTLS when the server offers it. An empty user is a relay without authentication; an empty server turns the
notifications off. The password is stored encrypted and never shown again: an empty field keeps the stored one. The
test message is sent with the **saved** settings.

![Settings, the mail server](screenshots/16-settings-mail.png)

## The data directory

Everything go-webbackup keeps is in `data_dir` (`/data` in the image). The processes run with a umask that makes
every file they create readable by their own account only.

| Path | What |
|---|---|
| `webbackup.db`, `webbackup.db-wal`, `webbackup.db-shm` | The SQLite database (WAL): servers, destinations, jobs, runs with their logs, the backup catalog, users, sessions, the audit trail, settings |
| `webbackup.key` | The key that encrypts stored credentials (64 hexadecimal characters), unless `secret_key_file` names another place |
| `admin-password.txt` | The generated password of the first administrator, when none was configured |
| `tls-cert.pem`, `tls-key.pem` | The self-signed certificate, when `tls_mode = "self-signed"` |
| `tmp/web`, `tmp/worker` | Short-lived private files (rclone configurations), emptied when each process starts |
| `.lock` | The lock the two processes take while they open the database at start |
| `redis/` | In the all-in-one container only: Redis's append-only file |

The backup files themselves are **not** here: they are in the destinations. The catalog in the database says which
file is where, with its size and SHA-256.

## Backing up the console itself

Two things must be kept together: the **database** and the **secret key**. Without the key no stored credential
can be read, and the console refuses to start on a database that holds secrets when the key is missing.

The simplest consistent copy is the whole data directory while the processes are stopped. With the image:

```bash
docker stop -t 70 go-webbackup
```

```bash
docker run --rm -v webbackup-data:/data -v "$PWD":/out debian:bookworm-slim tar -czf /out/webbackup-data.tar.gz -C /data .
```

```bash
docker start go-webbackup
```

With one of the Compose files the data directory is `./data` beside the file: `docker compose stop`, copy the
directory (as root: it belongs to uid 10001), `docker compose start`.

To restore, extract the archive into an empty volume (or `data_dir`) and start the same or a newer version. Keep
the copy as carefully as the credentials it holds.

Losing the data directory does not lose the backup files: they stay in the destinations, under the names described
in [Servers and jobs](servers-and-jobs.md#file-names), and can be restored with the databases' own tools.

## Upgrading

The database schema is brought up to date by the processes themselves when they start, under a lock, so there is
no migration step.

With the image, back up the volume, then:

```bash
docker pull ghcr.io/jniltinho/go-webbackup:latest
```

```bash
docker stop -t 70 go-webbackup && docker rm go-webbackup
```

```bash
docker run -d --name go-webbackup -p 127.0.0.1:8080:8080 -v webbackup-data:/data ghcr.io/jniltinho/go-webbackup:latest
```

with the same `-e` options as before. With one of the Compose files:

```bash
docker compose pull && docker compose up -d
```

(add `-f docker-compose.services.yaml` to both for the one-container-per-service file). With the binary: stop
`worker` and `serve`, replace the file, start both.

Read the [changelog](../CHANGELOG.md) first: a release that needs something from you says so at its top.

## Health and logs

- `GET /api/health` needs no session. It answers 200 with `"status":"ok"` when the database can be read, Redis
  answers and a worker is connected, and 503 with a `cause` (`database`, `queue`, `redis` or `worker`) otherwise.
  `go-webbackup healthcheck` asks it on the loopback address and exits 0 or 1.
- Both processes log to their standard output. The image sends everything to the container's output.
- What the platform did by itself (a schedule fired or was skipped, a run ended, retention deleted a file, a mail
  failed, a process started) is in the **system log** of the *Audit* page, beside the audit trail of what users
  did. Both are pruned after the log retention.

## Large databases

- Nothing is spooled: a dump is streamed from the dump tool to the destination, so memory and disk use on the
  platform do not grow with the size of the database. A database larger than the platform's disk is fine.
- S3 uploads are multipart, with parts of `s3_chunk_mb` and two parts in flight: 64 MiB parts use about 128 MiB of
  memory per running dump and allow at most 625 GiB per file. Raise the part size for more
  ([Destinations](destinations.md#part-size-and-the-largest-file)).
- `pigz` compresses in parallel when it is present; `--single-transaction` keeps InnoDB tables unlocked during a
  MySQL dump.
- A run has a time limit (`run_timeout_hours`, 24 by default); raise it for a server that takes longer.
- `worker_concurrency` runs execute at once (2 by default); inside a run, the databases are dumped one after the
  other, which keeps the load on a database server predictable.
- Add a lifecycle rule to an S3 bucket that removes incomplete multipart uploads and `*.part` objects after a day:
  a worker that is killed in the middle of an upload can leave one behind.

## Limits

- One `serve` and one `worker` on one data directory. There is no clustering.
- The four numbers of *Settings → Operation* cannot be forced from the environment once they were saved in the
  console: the saved value wins.
- The sign-in throttle is kept in the memory of `serve` and starts again empty after a restart.
