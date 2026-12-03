# Development

This page explains how to work on go-webbackup: what you need installed, the `make` targets, running the console
with hot reload, the demo with fictitious data that the screenshots are taken from, the rules a change must follow,
how the specification is kept, and how a release is made. How the parts fit together is in
[Architecture](architecture.md).

## What you need

| To | You need |
|---|---|
| Build the release archives or the image, run it | Docker only (`make dist`, `make docker`, `make run`) |
| Build and test on your machine | Go 1.27 and Node 24 |
| Run the binary you built | A Redis server, and the client tools for direct mode ([Install the binary](install-binary.md#what-you-need)) |

## Make targets

| Target | What it does |
|---|---|
| `make deps` | Downloads the Go modules and installs the console's packages (`npm ci`) |
| `make frontend` | Builds the console into `web/dist`, which the binary embeds |
| `make build` | `bin/go-webbackup` for this machine, with whatever is in `web/dist` |
| `make build-prod` | The release binary: console built and embedded, stripped, reproducible paths |
| `make test` | The Go tests and the console's unit tests |
| `make check` | What a commit must pass: `gofmt`, `go vet`, `vp check` (format, lint, types), and the tests |
| `make dist` | The release archives for Linux amd64 and arm64 and `checksums.txt` in `dist/`, built inside Docker (`Dockerfile.build`) |
| `make archives` | The same archives with the local Go, from an already built `web/dist` |
| `make docker` | The all-in-one image, as `ghcr.io/jniltinho/go-webbackup:latest` (the name the Compose files use) |
| `make run` | `make docker`, then `docker compose up -d`: the image built from this tree, on <http://localhost:8080> |

The version compiled into the binary is `git describe` (or `VERSION=…`).

## The edit loop

Start Redis, then the two processes from the source tree, then the console's development server:

```bash
make deps && make build
```

```bash
bin/go-webbackup serve & bin/go-webbackup worker
```

```bash
cd frontend && npx vp dev
```

The development server listens on port 5173 with hot reload and sends `/api` to `127.0.0.1:8080`, where `serve`
listens by default. Without a configuration file the data directory is `data/` in the current directory (it is in
`.gitignore`), and the first administrator's password is in `data/admin-password.txt`.

## The demo

`docker/demo/compose.yaml` starts the console beside three throwaway database servers (MariaDB, MySQL and
PostgreSQL) and an S3-compatible store, all on your machine, and `scripts/demo-seed.sh` fills them through the
console's own API: sample databases, the servers, two destinations, a few jobs, three more users and one run of
every job. The data is fictitious.

```bash
docker compose -f docker/demo/compose.yaml up -d --build
```

```bash
scripts/demo-seed.sh
```

Then open <http://localhost:8090> and sign in as `admin`; the password is the `GO_WEBBACKUP_ADMIN_PASSWORD` of that
Compose file, a demo value for these containers only. Remove everything with:

```bash
docker compose -f docker/demo/compose.yaml down -v
```

### Retaking the screenshots

The images of [`docs/screenshots/`](screenshots/README.md) are taken from the demo by a script, with the Chrome
installed on the machine:

```bash
cd frontend && node tests/visual/docs-shots.mjs ../docs/screenshots
```

They are 1600 × 900 at twice the density, except `08-new-job.png` (1600 × 1160, the whole form) and
`09-job-running.png` (1920 × 1080).

## Rules of the code base

The full list is [AGENTS.md](../AGENTS.md), at the root. The ones that shape most changes:

**Never**

- Commit `config.toml`, `data/`, `dist/`, `*.key`, `*.pem` or anything else `.gitignore` lists.
- Put a secret in a process argument, a log line, an audit entry, an error message or an API response. Secrets
  reach the dump tools through the script fed to `sh -s` on standard input (`internal/executor`); API views carry
  `has_*` flags, not values.
- Give a file its backup name before the dump is verified: write through `storage.Begin` (a `.part` name per
  attempt), `Commit` only after verification, `Abort` otherwise.
- Delete an old backup outside `Service.retain` and its guards.

**Always**

- English for code, comments, messages, commits and docs. The console is translated: every user-visible string goes
  through `t('…')` and gets its line in `frontend/src/locales/pt-BR/ui.js`.
- A new API route is one `srv.add(method, path, permission, action, handler)` line in
  `internal/server/routes.go`: the permission and the audit come from that table. Add its row to the expectations
  in `server_test.go`.
- Business rules live in `internal/service`; handlers bind, call and reply. Validation errors are
  `service.Invalid(map[field]message)`, so the form can show them under the field.
- Every form in the console is a modal in its own file under `frontend/src/components/dialogs/`; confirmations and
  messages use `dialogs.js` and `toasts.js`, never `alert` or `confirm`.
- Colours are roles of the theme contract, sizes are in `rem`, corners come from the radius role
  ([Themes](themes.md)). No CDN and no inline script: the Content-Security-Policy forbids both.
- Shell text built in Go quotes every value with `executor.Quote`.

## Tests

| Where | What they cover |
|---|---|
| `internal/*/*_test.go` | Configuration, the database schema, encryption of secrets, shell quoting and secrets kept out of arguments, the dump scripts and their verification (with stand-in dump tools), destinations (a real local directory, a stand-in `rclone`), the rclone provider catalog and its refusals, the retention plan, settings, the permission of every route, sessions and cross-site requests, and one whole backup from server to catalog, download and audit |
| `frontend/src/*.test.js` | Every string has its translation (`i18n.test.js`); every theme sets every role and keeps its contrast (`themes.test.js`); formatting helpers (`util.test.js`) |

`make check` runs them all with the formatters and linters, and is what the release workflow runs before it builds.

## The specification

go-webbackup was built from a written specification, kept in [`openspec/`](../openspec/) in the OpenSpec layout:
each change is a folder under `openspec/changes/` with a
`proposal.md` (why and what), a `design.md` (the decisions and their reasons), `specs/` (the requirements) and
`tasks.md`. Read the `design.md` of a change before a structural change in its area.

| Change | What it specified |
|---|---|
| `add-web-backup-platform` | The platform: servers, jobs, runs, the queue, destinations, retention, users, the audit trail, the console |
| `add-rclone-providers` | Destinations picked from the catalog of the installed rclone |

## Releases

A release is a `vX.Y.Z` tag. Pushing it starts two workflows:

| Workflow | What it publishes |
|---|---|
| `.github/workflows/release.yml` | Runs `make check`, builds the archives (`make dist`) and creates the GitHub Release with `go-webbackup_<version>_linux_amd64.tar.gz`, `…_arm64.tar.gz` and `checksums.txt`. A tag with a suffix (`v1.2.0-rc.1`) is a pre-release |
| `.github/workflows/docker.yml` | Builds the image for `linux/amd64` and `linux/arm64` and pushes it to `ghcr.io/jniltinho/go-webbackup` as `X.Y.Z`, and also as `X.Y` and `latest` when the tag is a stable one |

The steps (what to check first, the tag, the release notes and their sections) are in
[`.claude/skills/create-release/SKILL.md`](../.claude/skills/create-release/SKILL.md), and every release gets its
entry in the [changelog](../CHANGELOG.md).

## Limits

- `make check` dumps no real database server: the tests run the real scripts against stand-in dump tools and a
  stand-in `rclone`. The demo is where a whole run against MariaDB, MySQL, PostgreSQL and an S3 store is exercised.
- Linux is the only target the archives and the image are built for.
- The console's development server needs a `serve` process to answer `/api`; it has no mock.
