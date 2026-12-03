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

## 6. Second review

- [x] 6.1 `ValidateRclone`: section names are plain remote names (regression: `[:sftp,…,ssh='…']`)
- [x] 6.2 `scrub`: every section, every configuration rclone left, options the catalog does not describe
- [x] 6.3 `saveStorage`: the lifecycle counts and the write in one transaction; create and update branch
- [x] 6.4 Test: a refresh inside `SaveStorage`'s own read/write window (query callback)
- [x] 6.5 Dialog: a provider whose form did not load is not sent as a custom configuration; a value of
      *Other options* keeps its blanks

## 7. Third review

- [x] 7.1 `scrub`: every non-empty secret, longest first; test with a failing call that refreshed its token
- [x] 7.2 `dest()`: without the catalog every stored option of a provider destination is a secret
- [x] 7.3 `saveStorage`: the write is conditional on the location fields too; test of an edit racing another
- [x] 7.4 Test: a queued run alone freezes the destination
- [x] 7.5 Dialog: no save while the selected provider's form is not loaded

## 8. Fourth review

- [x] 8.1 The conditional write reads a NULL provider (a row older than the column) as the empty one; test
- [x] 8.2 Section names: `.`, `+`, `@` and letters of any script may begin a remote name, as in rclone; tests
- [x] 8.3 Tests of `dest()`: secrets of an unknown option (stored and revealed) and of every option without the catalog
- [x] 8.4 Dialog: a destination listed without the catalog is not saved until reloaded

## 9. Fifth review

- [x] 9.1 `StorageView.RcloneWithheld`: the view says when it was made without the catalog; the dialog relies on
      that flag instead of guessing from the option names (advanced options are not in the form's metadata)

## 10. Sixth review

- [x] 10.1 A missing file is recognised from rclone's text before secrets are replaced (`absentError`); test with a
      one-letter secret
- [x] 10.2 A line break at either end of an option value is refused (the trim keeps it); test

## 11. Seventh review

- [x] 11.1 Absence is told from rclone's exit status (3 or 4), not from its words: a name that does not resolve
      ("no such host") fails `Open` and `Delete` and keeps the stored entry; test
- [x] 11.2 `rclone cat` failing after its first bytes is a read error (scrubbed), not the end of the file; test
