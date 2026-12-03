# Tasks

## 1. Project skeleton

- [x] 1.1 Create the Go module `go-webbackup`, `main.go`, `cmd/root.go`, `cmd/version.go` and `web/embed.go` with a tracked `web/dist/.gitkeep`; `go build` succeeds on a clean checkout and `go-webbackup version` prints the version
- [x] 1.2 Add `.gitignore` and `.dockerignore` (`base/`, `config.toml`, `data/`, `*.db`, `*.db-wal`, `*.db-shm`, `*.key`, `admin-password.txt`, `web/dist/*` except `.gitkeep`, `node_modules`, `bin/`); `git status` and `docker build` context never include `base/`
- [x] 1.3 Add `internal/config` (TOML + `GO_WEBBACKUP_*`, strict keys, defaults) with tests for precedence and unknown keys, and `config.toml.example`
- [x] 1.4 Add `Makefile` (`build`, `frontend`, `test`, `check`, `docker`, `run`) and `AGENTS.md` with the project rules; `make check` runs

## 2. Data and secrets

- [ ] 2.1 Add `internal/model` and `internal/database` (WAL, busy timeout, immediate transactions, schema and partial unique index on active runs under a file lock); tests cover an empty directory, two processes starting together and concurrent writers — _implemented; the two-process and concurrent-writer tests are not written_
- [x] 2.2 Add `internal/secret` (AES-256-GCM, key file created 0600 only when no secret exists); tests cover round-trip, wrong key and missing key with existing secrets

## 3. Authentication, roles and audit

- [ ] 3.1 Add users, sessions, sign-in/sign-out/me routes, idle expiry, the `X-Requested-With` and `Origin` checks and the secure-cookie option; handler tests cover 401, 403, a foreign origin, a disabled user and the cookie flags — _implemented and tested, except idle expiry_
- [x] 3.2 Add the role permission middleware and the route table (action name and permission per route); a table test calls every route as each role and checks allow/deny
- [ ] 3.3 Add the audit middleware and system events (`Event`), the read/filter/CSV routes (formula-safe cells) and pruning; tests cover a change, a denial, a failed sign-in, a download, a CLI change, a formula-like username in the CSV and that no secret reaches an entry — _implemented; tested for a change, a failed sign-in, a download, the CSV and secrets — not for pruning or a CLI change_
- [ ] 3.4 Add user CRUD (last-administrator and self-delete guards, sessions ended on change), own-password change and the sign-in throttle; tests cover each guard and the 429 window — _implemented; guards and throttle tested through the API_
- [ ] 3.5 Add `cmd/user.go` (`add`, `passwd`, `role`, `del`, `list`) and the first-start `admin` bootstrap with the password file; a test checks the file mode and that the log has no password — _implemented; the password-file test is not written_

## 4. Executor and engines

- [x] 4.1 Add the shell quoting function and the local executor (`sh -s`, process group kill on cancel); tests cover quotes, newlines and `$()` in values, that no secret is in argv, and that a cancelled pipeline dies
- [ ] 4.2 Add the SSH executor (key, passphrase, password, required host-key pin, answered keep-alive); tests run against an in-process SSH server for auth, missing pin, mismatch, cancellation and a silent link — _implemented and exercised against a real SSH server with a password; the in-process SSH tests are not written_
- [x] 4.3 Add the MySQL/MariaDB engine (version, list, table count, dump script, `column-statistics` and TLS flag detection, `pigz`); tests with fake tools cover both client kinds and hostile database names
- [x] 4.4 Add the PostgreSQL engine (version, list, dump with `PGDATABASE`, globals with the `--no-role-passwords` fallback, `PGSSLMODE`); tests with fake tools
- [ ] 4.5 Add the streamed verification (script status, `exit=N`, gzip end, trailer, table count, `PGDMP`); tests cover truncated, failed, empty-database, megabyte-long lines and valid dumps — _implemented; tested for failed, long-line and valid dumps, not for every case listed_
- [x] 4.6 Add the path-safe naming and the secret masker; tests cover `..`, slashes, leading dashes and a tool echoing a password

## 5. Storage

- [ ] 5.1 Add `internal/storage` (Begin to a `.part` name, Commit by rename/`moveto`, Abort, Open, Delete, Probe with the stream and server-side-move capability check) for `local`, `s3` and `rclone`; tests cover the local backend and a fake `rclone` (config mode 0600 and removal, abort leaves nothing, end of stream without Commit publishes nothing, failed upload reports the reason without the secret, not-found) — _implemented and tested with the local backend and a fake rclone_
- [x] 5.2 Add rclone configuration validation (sections, `type`, command-running options refused as keys and inside values); tests for each refusal
- [ ] 5.3 Add storage CRUD, validation, test route, write-only secrets, delete-in-use refusal and frozen location fields while backups are stored; handler tests — _implemented; tested through the backup flow only_
- [ ] 5.4 Add the catalog routes (list with filters, streamed download, delete); tests cover the missing-file and unreachable-destination cases — _implemented; missing-file case tested, unreachable destination not_

## 6. Servers

- [ ] 6.1 Add server CRUD with validation (name charset, default ports, TLS setting), write-only secrets, private-key parsing, pin cleared on SSH endpoint change and delete-in-use refusal; handler tests — _implemented; tested through the backup flow only_
- [ ] 6.2 Add the test-connection route (tool presence, pin recording, fingerprint), host-key reset and list-databases routes; tests with fake tools — _implemented; tested with fake tools except the host-key reset_

## 7. Jobs and runs

- [ ] 7.1 Add job CRUD (scope, exclude list, critical list, cron validation, daily/monthly/yearly retention, notification); handler tests — _implemented; validation tested for scope and cron only_
- [ ] 7.2 Add `StartRun` (commit first, unique-index overlap guard, enqueue with task id, conflict as success) and the manual-run and cancel routes; tests cover two simultaneous starts, the 409 and both cancel paths with an in-memory Redis — _implemented; tested with an in-memory queue, not an in-memory Redis_
- [ ] 7.3 Add the `backup:run` handler (scope resolution, PostgreSQL globals, streamed dump → verify → commit, item and catalog row in one transaction, progress bytes, SHA-256, resume, last-attempt and deadline handling, status rules); tests with fake tools cover success, partial, failed, cancelled, timed-out and redelivery — _implemented; success, partial and cancelled tested — timed-out and redelivery are not_
- [x] 7.4 Add the retention function (pure: catalog rows in, deletions and classes out) and its guards (stored-in-this-run only, cancelled, nothing stored, critical failed, failed delete kept); table tests cover each scenario of the spec
- [ ] 7.5 Add the scheduler provider, the `job:trigger` handler (revalidation, skip without retry) and the reconciliation loop in `cmd/worker.go`; tests cover a changed schedule, a stale trigger and an orphan run resolved without a restart — _implemented; no test_
- [ ] 7.6 Add SMTP settings, mail sending and the `notify:run` task on queue `low`; tests against an in-process SMTP server cover never, on-failure and always, and a masked secret in the body — _implemented; no test against an SMTP server_
- [ ] 7.7 Add the run history and run detail routes and the dashboard summary route; handler tests — _implemented; tested through the backup flow only_

## 8. Web server

- [ ] 8.1 Add `cmd/serve.go`, the Echo server with the three TLS modes (self-signed certificate generated once), `/api/health`, `cmd/healthcheck.go` and graceful stop; tests check that health names a missing worker and that the self-signed certificate is reused — _implemented; the two tests are not written_
- [ ] 8.2 Serve the embedded SPA with the fallback for deep links; a test requests `/jobs` and `/api/unknown` — _implemented; the unknown API route is tested, the deep link was checked by hand_

## 9. Frontend

- [x] 9.1 Scaffold `frontend/` (Vue 3, JavaScript, Tailwind 4, `vite-plus`, router, bundled fonts) building into `../web/dist`; `npm run build` and `npm run check` pass
- [x] 9.2 Add `style.css` (role contract, square controls, table frame, rem scale for 1920/2560/3840), `themes.js` and the four theme files; a unit test checks that each theme file sets only contract roles, and that the first-visit theme follows `prefers-color-scheme`
- [ ] 9.3 Add `api.js`, `i18n.js` with the pt-BR catalogue and its coverage test, `toasts.js`, `dialogs.js`, `Toasts.vue`, `Modal.vue` (5vh top, focus trap, Escape) and `PanelDialogs.vue`; a component test checks the modal position and focus return — _implemented with the catalogue test; the modal component test is not written_
- [x] 9.4 Add the shell (`App.vue`: header, role-filtered side navigation, theme and language pickers, account menu) and the sign-in page
- [x] 9.5 Add the Servers page with `dialogs/ServerDialog.vue` (engine, TLS, direct/SSH, key or password, test, host-key fingerprint)
- [x] 9.6 Add the Storage page with `dialogs/StorageDialog.vue` (S3 default, local, rclone, test)
- [x] 9.7 Add the Jobs page with `dialogs/JobDialog.vue` and `dialogs/DatabasePickerDialog.vue` (live listing, select, exclude, critical, schedule, daily/monthly/yearly retention, notification), run now
- [x] 9.8 Add the Runs page with `dialogs/RunDetailDialog.vue` (per-database results, progress, log, polling, cancel) and the Backups page (filters, class, checksum, download, delete)
- [x] 9.9 Add the Users page with `dialogs/UserDialog.vue`, the Audit page (audit and system tabs, filters, CSV), the Dashboard and the Settings page (SMTP with test mail, `dialogs/ChangePasswordDialog.vue`, about)

## 10. Image and documentation

- [x] 10.1 Add `Dockerfile`, `docker/supervisord.conf`, `docker/entrypoint.sh` and `compose.yaml`; `docker build` succeeds and the container becomes healthy
- [x] 10.2 Write `README.md` (quick start, configuration table, supported versions, roles, SSH-mode requirements, large databases, storage examples for S3/RustFS/local/rclone, bucket rule for incomplete uploads, restore commands, migration from the crontab script); every command in it runs as written

## 11. Integration check

- [ ] 11.1 In the running container, back up the matrix (MariaDB 10.6, 10.11, 11.4; MySQL 8.0, 8.4; PostgreSQL 13, 16, 18) in direct mode to a local destination and to an S3-compatible one (RustFS); the files restore into empty servers and the checksums match — _done for MariaDB 11.4, MySQL 8.4 and PostgreSQL 18, local and RustFS, with restore — the other versions were not run_
- [ ] 11.2 Back up through SSH with a key and with a password; kill the worker during an upload and verify no file appears under a backup name and the run resumes; verify retention classes and the failure e-mail — _done for SSH with a password and with a key, and for a worker killed during an S3 upload (no partial object, run resumed, checksum matches); retention classes and the e-mail were not run against real servers_
- [ ] 11.3 Back up a multi-gigabyte database with the data volume smaller than the dump and verify constant memory and disk on the platform
- [ ] 11.4 Open the console at 1920, 2560 and 3840 pixels wide in each theme and verify the layout, the modal position and keyboard access; sign in as each role and verify the pages and actions shown
- [ ] 11.5 List the tracked files and verify none is under `base/` or holds a secret; only then create the GitHub repository with `gh` and push

## Workflow follow-up

- Archive the change after the project's review requirements are satisfied.
