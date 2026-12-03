# Install the binary

This guide runs go-webbackup from the release archive on a Linux host, without Docker: one binary started twice
(`serve` for the console, `worker` for the queue), a Redis server you provide, and the dump tools and rclone you
install. It covers what the host needs, the download, the configuration, starting the two processes, running them
as services and the command line. For Debian and Ubuntu there is a step-by-step how-to with
systemd: [Install on Debian or Ubuntu](install-debian.md). With Docker all of this is one container: see
[Install with Docker](install-docker.md).

![The release binary on a Linux host: serve and worker with the same configuration file, your Redis, one data directory, the database servers and the destinations outside](images/diagram-deploy-binary.png)

## What you need

| | Needed for |
|---|---|
| Linux, amd64 or arm64 | the binary (statically linked, the console embedded) |
| A Redis server | the job queue; `redis_addr` and `redis_password` point at it |
| `sh` | every dump runs as a small POSIX script |
| `mysql` or `mariadb`, and `mysqldump` or `mariadb-dump` | MySQL and MariaDB servers in **direct** mode |
| `psql`, `pg_dump` and `pg_dumpall` | PostgreSQL servers in **direct** mode (`pg_dumpall` for the roles and tablespaces of an all-databases job) |
| `gzip` or `pigz` | compressing MySQL dumps and PostgreSQL globals; `pigz` is used when it is there |
| `rclone` | **S3** and **rclone** destinations (a local directory needs none) |

The client tools are needed on this host only for servers registered in direct mode. In SSH mode the dump runs on
the database server with the tools installed there: see [Servers and jobs](servers-and-jobs.md#direct-or-ssh).
`pg_dump` refuses a server newer than itself, so install a client at least as new as your newest PostgreSQL
server. The connection test of a server names the tool that is missing.

## 1. Download, verify and extract

Take the archive for your architecture and `checksums.txt` from the
[latest release](https://github.com/jniltinho/go-webbackup/releases/latest), then:

```bash
sha256sum -c checksums.txt --ignore-missing
```

```bash
tar -xzf go-webbackup_<version>_linux_amd64.tar.gz
```

The archive holds three files: `go-webbackup`, `README.md` and `config.toml.example`.

```bash
./go-webbackup version
```

## 2. Write the configuration

```bash
cp config.toml.example config.toml
```

Every key is optional and the example holds the defaults. The two to look at first:

```toml
# where the database, the secret key and temporary files live
data_dir = "/var/lib/go-webbackup"

# your Redis
redis_addr = "127.0.0.1:6379"
redis_password = ""
```

All the keys, and the `GO_WEBBACKUP_*` variable of each, are in
[Deployment](deployment.md#configuration-keys). A key the binary does not know stops the start with its name.

## 3. Start the two processes

```bash
./go-webbackup serve --config config.toml &
```

```bash
./go-webbackup worker --config config.toml
```

Both must use the same configuration and run as the same user: they share the data directory, whose files are
created for that account only. `serve` listens on `addr` (`127.0.0.1:8080` by default); `worker` executes the
runs and fires the schedules. Without a worker, runs stay queued and schedules do not fire, and the dashboard says
so.

## 4. Sign in

Open <http://127.0.0.1:8080> and sign in as `admin`. The first start of `serve` creates that user; unless
`admin_password` is set, its generated password is in a file readable by the account only:

```bash
cat /var/lib/go-webbackup/admin-password.txt
```

The log names the file, never the password. From here on it is the same as with Docker:
[make the first backup](install-docker.md#3-make-the-first-backup).

## Running them as services

The repository has two systemd units in [`deploy/systemd`](../deploy/systemd): `go-webbackup.service` (the console)
and `go-webbackup-worker.service` (the worker, with a minute to stop). They expect the binary, `config.toml` and
the data directory in `/opt/go-webbackup` and an account named `webbackup`;
[Install on Debian or Ubuntu](install-debian.md) sets all of that up step by step. Elsewhere, adapt the paths.

Both processes stop on `SIGTERM`: the console finishes the requests in hand, and the worker stops the dump in
progress and hands the run back to the queue, to resume at the next start.

## The command line

```bash
go-webbackup [--config FILE] <command>
```

`--config` (`-c`) names the TOML file; without it, the variable `GO_WEBBACKUP_CONFIG` does; without either, the
defaults and the `GO_WEBBACKUP_*` variables apply.

| Command | What it does |
|---|---|
| `serve` | Serve the web console and the API |
| `worker` | Run the queue worker and the scheduler |
| `user add <username> [--role admin\|operator\|read\|report] [--name "Full name"]` | Create a user (the role defaults to `admin`) |
| `user passwd <username>` | Set a user's password; ends their sessions |
| `user role <username> <role>` | Change a user's role |
| `user del <username>` | Delete a user |
| `user list` | List the users with role, state and full name |
| `healthcheck` | Exit 0 when the console, the database, Redis and a worker are up |
| `version` | Print the version |

`user add` and `user passwd` ask for the password twice on the terminal, or take it from the variable
`GO_WEBBACKUP_PASSWORD`; it is never a command-line argument, which the process list would show. The `user` commands
work on the data directory directly, so they also recover an installation whose last administrator forgot the
password. Each change they make is written to the audit trail as `cli:<operating system user>`.

## Limits

- Linux only, amd64 and arm64; there are no `.deb` or `.rpm` packages.
- `serve` and `worker` share one SQLite file: run them on the same host. Several worker hosts are not supported.
- Redis is not bundled with the binary, and neither are the dump tools or rclone.
