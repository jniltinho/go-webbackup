# Tasks

## 1. Catalog

- [x] 1.1 `internal/storage/providers.go`: `Providers(ctx)` — run `rclone config providers`, apply the exclusions
      of design decision 1, cache per process, do not cache a failure
- [x] 1.2 Unit test with a small fixture of rclone's JSON: wrappers, `local`, `memory`, `s3`, hidden entries and
      command options are left out; duplicate option names collapse; `OAuth`, `Secret`, `Password`, `Bool` set

## 2. Configuration

- [x] 2.1 `storage.Section(conf)` (first section → name/value pairs) and the builder of the `[dst]` section
- [x] 2.2 `storage.Obscure` / `storage.Reveal` (rclone's scheme, in process); `Section` unquotes what rclone quoted
- [x] 2.3 `Dest.Keep` (`Keeper`): `done()` reads the file back, validates, keeps, calls `Save`; the next call uses
      the kept text
- [x] 2.4 `scrub`: `Dest.Secrets` and the token parts of the current configuration; `done()` before every error text
- [x] 2.5 Unit tests with the fake rclone: a rewritten configuration is kept and saved once; an invalid rewrite is
      ignored; a secret value is scrubbed from an error

## 3. Service and API

- [x] 3.1 `model.Storage.RcloneProvider`
- [x] 3.2 `SaveStorage`: the rules of design decision 3, field errors as `rclone_options.<name>`; provider, path and
      non-secret options frozen while backups are stored or a run is writing; the row written only if it still
      holds the configuration that was read, else the edit is made again
- [x] 3.3 `StorageView`: `rclone_options`, `rclone_secrets`
- [x] 3.4 `dest()`: `Secrets`, and a `Keeper` whose `Save` is the compare-and-swap of design decision 6, failures
      to the system log
- [x] 3.5 `GET /api/storages/providers` in `routes.go` and its row in `server_test.go`
- [x] 3.6 Tests: save / read back / empty secret kept / provider change drops secrets / unknown option / required /
      exclusive / line break / leading quote / frozen with backups (provider, path, option) and credentials free /
      refresh stored twice in a row / refresh loses to an edit / edit made again after a refresh / unknown stored
      option kept / catalog unavailable

## 4. Console

- [x] 4.1 `StorageDialog.vue`: provider select, generated fields, token field, other options, custom configuration
- [x] 4.2 Destinations page shows the provider
- [x] 4.3 pt-BR lines for every new string

## 5. Documentation and validation

- [x] 5.1 README: providers, OAuth token, SFTP host key note, the stream-upload limit, the write-back limit
- [x] 5.2 `make check`
- [x] 5.3 In the running container, against the real rclone: the real catalog parses (provider count, OAuth
      providers have their token field, no command option); SFTP (password) and WebDAV destinations created from
      the form, `rclone reveal` gives the password back, tested, a backup stored, downloaded with a matching
      checksum, deleted
