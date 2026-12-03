# Proposal

## Why

A destination today is S3, a local directory, or an "rclone remote" for which the administrator must write a
section of `rclone.conf` by hand. rclone already speaks to some seventy storage services (SFTP, FTP, WebDAV,
SMB, Google Drive, Dropbox, Azure Blob, Backblaze B2, Google Cloud Storage, Swift…), but reaching them from the
console requires knowing rclone's option names, obscuring passwords on a command line elsewhere, and — for OAuth
services — a token that the platform throws away every time rclone refreshes it. Storing backups in another
provider should be a form: pick the provider, fill what it asks, test.

## What Changes

- The destination form's rclone kind gets a **provider list** taken from the rclone binary that is installed
  (`rclone config providers`), so the list always matches what that binary can do. Picking a provider shows a form
  with that provider's own options; the hand-written configuration stays as the last entry, *Custom
  configuration*, for layered remotes and everything the form does not cover.
- The platform builds the rclone configuration from the form, encrypts it like every other stored secret, and
  obscures password options itself, in its own process (rclone's scheme, no `rclone obscure` started).
- Editing shows the non-secret options again; secret options are never returned, only named, and an empty secret
  field keeps what is stored.
- **OAuth providers** (Google Drive, Dropbox, Box…): the form takes the token that `rclone authorize` prints on a
  computer with a browser. When rclone refreshes a token (or rewrites its configuration for any other reason), the
  platform stores the new configuration — for form-built and hand-written configurations alike.
- New API route `GET /api/storages/providers` (administrators) returning the catalog; `POST`/`PUT /api/storages`
  accept `rclone_provider` and `rclone_options`.
- No change to how a backup is written: the same streamed upload under a per-attempt temporary name, the same
  capability check (stream upload and server-side move or copy) at every test and every run. Providers that cannot
  receive a stream are still refused, with the reason.

## Capabilities

### New Capabilities

- `rclone-providers`: the provider catalog, destinations configured from a provider's form, secret handling for
  those options, and keeping a configuration that rclone rewrote.

### Modified Capabilities

None. `backup-storage` (change `add-web-backup-platform`, not archived yet) keeps its requirements: a provider
destination is an rclone remote and inherits them.

## Impact

- `internal/storage`: catalog (`providers.go`), configuration build/parse, password obscuring, write-back of a
  rewritten configuration, scrubbing of the destination's secret values from rclone's error text.
- `internal/model`: `Storage.RcloneProvider` (one new column, added by the automatic migration; existing rows keep
  an empty value, which means *Custom configuration*).
- `internal/service/storages.go`, `internal/server/routes.go` (+ the permission table in `server_test.go`).
- `frontend`: `StorageDialog.vue`, the pt-BR catalog, the destinations page (shows the provider).
- `README.md`: the providers section.
- No new dependency: the `rclone` binary is already in the image.
