# Install with Docker

This guide runs go-webbackup as one container: the published all-in-one image holds Redis, the console and the
worker, with the dump tools and rclone, and keeps everything in one volume. It takes you from `docker run` to the
first backup, then covers what is in the image, the ports, the command line inside the container, the two Compose
files, building the image yourself and stopping it. Configuration keys, the data directory and upgrades are in
[Deployment](deployment.md).

![The all-in-one image: Redis, serve and worker under supervisord in one container, a volume on /data, the database servers and the destinations outside](images/diagram-deploy-docker.png)

## What you need

- A host with Docker, `linux/amd64` or `linux/arm64`.
- A network path from the container to each database server (its database port, or its SSH port) and to the
  destinations.

## 1. Start the container

```bash
docker run -d --name go-webbackup -p 127.0.0.1:8080:8080 -v webbackup-data:/data ghcr.io/jniltinho/go-webbackup:latest
```

The image is `ghcr.io/jniltinho/go-webbackup`, with the tags `latest`, `X.Y.Z` and `X.Y`. `-p 127.0.0.1:8080:8080`
publishes the console on the host's loopback address only; see [Ports](#ports) before opening it to a network.

## 2. Sign in

Open <http://localhost:8080> and sign in as `admin`. The first start generates its password into the data volume,
in a file only the container's user can read:

```bash
docker exec go-webbackup cat /data/admin-password.txt
```

To choose the password yourself, set `GO_WEBBACKUP_ADMIN_PASSWORD` (at least 10 characters) before the **first**
start: `-e GO_WEBBACKUP_ADMIN_PASSWORD=…`. It is read only when no user exists yet. Change the password in the
account menu (*Change password*) after signing in; the console never deletes `admin-password.txt`, so remove it
yourself once it is no longer needed.

![The sign-in page](screenshots/01-login.png)

## 3. Make the first backup

In the console:

1. **Servers → New server**: the engine, the address and the credentials of a database server, then *Test
   connection*.
2. **Storage → New destination**: an S3 bucket, a local directory or an rclone provider, then *Test destination*.
3. **Jobs → New job**: the server, the destination, the databases, the schedule and the retention.
4. Press *Run now* on the job and follow it on the same screen.

[Servers and jobs](servers-and-jobs.md) and [Destinations](destinations.md) explain every field.

## What is in the image

| | |
|---|---|
| Base | `debian:bookworm-slim` |
| Processes | `redis-server`, `go-webbackup serve` and `go-webbackup worker`, started in that order by supervisord |
| Dump tools | `mariadb-client` (dumps MySQL and MariaDB), `postgresql-client-18` from the PGDG repository, `pigz` |
| rclone | The `rclone` binary of the official `rclone/rclone` image |
| User | `webbackup`, uid 10001, unprivileged; home and working directory `/data` |
| Volume | `/data` |
| Port | 8080 |
| Health check | `go-webbackup healthcheck`, every 30 seconds |

The image sets three variables, which differ from the binary's defaults: `GO_WEBBACKUP_ADDR=0.0.0.0:8080`,
`GO_WEBBACKUP_DATA_DIR=/data` and `GO_WEBBACKUP_REDIS_ADDR=127.0.0.1:6379`. Every other
[configuration key](deployment.md#configuration-keys) is given the same way, with `-e GO_WEBBACKUP_<KEY>=…`.

Redis listens on the loopback address of the container only, and keeps an append-only file in `/data/redis`: runs
that were queued survive a restart.

Everything logs to the container's output:

```bash
docker logs go-webbackup
```

## Ports

The container listens on port 8080 and speaks plain HTTP unless `GO_WEBBACKUP_TLS_MODE` says otherwise. For
anything but a browser on the same machine, use HTTPS, one of two ways:

- the console serves HTTPS itself: [Standalone HTTPS](standalone-https.md);
- a reverse proxy does: [Behind a reverse proxy](reverse-proxy.md), with the port published on the loopback
  address as above.

## A local directory as destination

A *Local directory* destination is a path inside the container. Mount a volume or a host directory there and make
it writable by uid 10001:

```bash
docker run -d --name go-webbackup -p 127.0.0.1:8080:8080 -v webbackup-data:/data -v /srv/backups:/backups ghcr.io/jniltinho/go-webbackup:latest
```

and give the destination the directory `/backups`. A directory under `/data` (for example `/data/backups`) works
without a second mount, and puts the backups in the same volume as the console's own data.

## The command line in the container

When the container is given a command, the entry point runs it instead of starting the services, in the same
environment. Console users are managed that way:

```bash
docker exec -it go-webbackup go-webbackup user add alice --role operator --name "Alice Example"
```

```bash
docker exec -it go-webbackup go-webbackup user passwd admin
```

```bash
docker exec go-webbackup go-webbackup user list
```

`user add` and `user passwd` ask for the password on the terminal (hence `-it`), or read it from the variable
`GO_WEBBACKUP_PASSWORD`; it is never an argument. The commands are listed in
[Install the binary](install-binary.md#the-command-line).

## Health

```bash
docker inspect --format '{{.State.Health.Status}}' go-webbackup
```

`go-webbackup healthcheck` asks the console's own `/api/health` on the loopback address. It is healthy only when the
database can be read, Redis answers and a worker is connected; otherwise the answer is 503 and names the cause
(`database`, `queue`, `redis` or `worker`).

## With Docker Compose

The repository has two Compose files at its root. Both use the published image, keep the data in directories beside
the Compose file (`./data`, and `./redis` in the one-container-per-service file) and publish the console on the
host's loopback address.

| File | What runs | Choose it when |
|---|---|---|
| [`docker-compose.yaml`](../docker-compose.yaml) | One container, `go-webbackup`: Redis, the console and the worker (the all-in-one image as it is) | You want the simplest thing that works |
| [`docker-compose.services.yaml`](../docker-compose.services.yaml) | Three containers: `redis` (`redis:8-alpine`, append-only, its data in `./redis`, not published), `web` (`go-webbackup serve`) and `worker` (`go-webbackup worker`) | You want separate logs, restarts and resource limits for each process, and a Redis of its own |

All in one:

```bash
docker compose up -d
```

```bash
docker compose exec webbackup cat /data/admin-password.txt
```

One container per service:

```bash
docker compose -f docker-compose.services.yaml up -d
```

```bash
docker compose -f docker-compose.services.yaml exec web cat /data/admin-password.txt
```

Both read these variables from your shell or from a `.env` file beside them:

| Variable | Default | What |
|---|---|---|
| `GO_WEBBACKUP_PORT` | `8080` | The port published on `127.0.0.1` |
| `GO_WEBBACKUP_TIMEZONE` | `UTC` | The time zone of the schedules and of the dates in file names |
| `GO_WEBBACKUP_TLS_MODE` | `off` | `off`, `self-signed` or `cert` ([Standalone HTTPS](standalone-https.md)) |
| `GO_WEBBACKUP_ADMIN_PASSWORD` | empty | The first administrator's password, first start only; empty generates one |

Where the data is: `./data` beside the Compose file holds everything the console keeps (the database, the secret
key, the generated password and certificate, local-directory destinations under `/data`). Docker makes the
directory as root, and the console runs as an unprivileged user (uid 10001), so both files start with a one-shot
`init` service that gives `./data` to that user and exits. To back the console up, stop it and copy `./data`
([Deployment](deployment.md)); to move it to another host, move the Compose file and the directory together.

Things to know about the one-container-per-service file:

- The console and the worker are the same image started with a different command; they share `./data` (the
  database, the secret key and any local-directory destination under it) and reach Redis at `redis:6379`.
- **One worker only**: the worker is also the scheduler. Do not scale it.
- The worker container has no health check of its own; the console's `/api/health`, and so the health of the `web`
  container, already says whether a worker is connected.
- It uses the **same `./data` directory** as the all-in-one file. Stop one before starting the other; the servers, the
  jobs and the backup catalog are still there. Each file has its own Redis, so a run that was still queued when
  you switched is not carried over: the worker ends it as failed, and you start it again.

## Build the image yourself

The Compose files only name the published image; they do not build. From a checkout of the repository, with
nothing but Docker, build the image under that same name and start it:

```bash
make docker
```

```bash
docker compose up -d
```

`make run` is the two together. Compose uses the image it finds on the machine, so the one you built is the one
that runs (`docker compose pull` goes back to the published one).

## Stopping and restarting

```bash
docker stop -t 70 go-webbackup
```

Supervisord gives the worker up to 60 seconds to stop: it stops the dump in progress and hands the run back to the
queue, and the run resumes at the next start, beginning again the database that was interrupted. Docker's own
default is 10 seconds, hence `-t 70`. A run that is left without a task (the container was killed) is ended as
failed by the worker's reconciliation, never left as running.

```bash
docker start go-webbackup
```

## Upgrading

Pull the new image and create the container again on the same volume: see
[Deployment: upgrading](deployment.md#upgrading). Back up the volume first:
[Deployment: backing up the console](deployment.md#backing-up-the-console-itself).

## Limits

- One container is one console and one worker. `GO_WEBBACKUP_WORKER_CONCURRENCY` (2 by default) says how many runs
  it executes at the same time; the databases of one run are always dumped one after the other.
- The image's MySQL client is MariaDB's. For a server it cannot talk to, register the server in SSH mode, which
  uses the tools installed on the server.
- `pg_dump` in the image is version 18; SSH mode uses the server's own `pg_dump`.
