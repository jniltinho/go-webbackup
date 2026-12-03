# go-webbackup — rules for whoever changes this code

Web console for MySQL/MariaDB/PostgreSQL backups: Go (Echo, Asynq, GORM + SQLite, Cobra) with an embedded Vue
console. The specification is in `openspec/`; read the change's `design.md` before a structural change.

## Never

- Never commit `base/` (a reference script with real credentials), `config.toml`, `data/`, `dist/`, `*.key`,
  `*.pem` or anything else `.gitignore` lists. Never copy a value from `base/` into code, tests or docs.
- Never put a secret in a process argument, a log line, an audit entry, an error message or an API response.
  Secrets reach the dump tools through the script fed to `sh -s` on stdin (`internal/executor`); API views carry
  `has_*` flags, not values.
- Never give a file its backup name before the dump is verified: write through `storage.Begin` (a `.part` name
  per attempt), `Commit` only after verification, `Abort` otherwise.
- Never delete an old backup outside `Service.retain` and its guards.

## Always

- English for code, comments, messages, commits and docs. The console is translated: every user-visible string
  goes through `t('…')` and gets its line in `frontend/src/locales/pt-BR/ui.js`; fixed API messages in
  `server.js` (`i18n.test.js` checks the first).
- A new API route is one `srv.add(method, path, permission, action, handler)` line in
  `internal/server/routes.go`: the permission and the audit come from that table; add its row to the hand-written
  expectations in `server_test.go`.
- Business rules live in `internal/service`; handlers bind, call and reply. Validation errors are
  `service.Invalid(map[field]message)` so the form can show them under the field.
- Every form in the console is a modal in its own file under `frontend/src/components/dialogs/`, built on
  `components/Modal.vue`; confirmations and messages use `dialogs.js` and `toasts.js`, never `alert`/`confirm`.
- Colours are roles of `frontend/src/themes/contract.css`; a theme is one file that sets every role
  (`themes.test.js`). Sizes are in `rem`. Corners come from the contract's radius role
  (zero in every theme but `windows-xp`, `macos` and `macos-dark`): never a hard-coded radius. No CDN, no inline script (the CSP forbids both).
- Shell text built in Go quotes every value with `executor.Quote`.

## Commands

```bash
make check        # gofmt, go vet, vp check, go test, vp test — must pass before a commit
make build-prod   # bin/go-webbackup with the console embedded
make dist         # release archives (Linux amd64 + arm64) built inside Docker
make run          # the all-in-one container on http://localhost:8080
```

Releases follow `.claude/skills/create-release/SKILL.md`.
