# Design

## Context

`internal/storage` already drives the `rclone` binary for the kinds `s3` and `rclone`: a configuration file of
mode 0600 is written for each call in a private directory, `rcat` streams the dump to a per-attempt `.part` name,
`moveto` publishes it, and `backend features` refuses a remote without stream upload or server-side move/copy.
For the kind `rclone` the configuration is text typed by the administrator, validated by `ValidateRclone` (a
section, a type, no option that runs a program) and stored encrypted in `Storage.RcloneConfig`. The API never
returns it.

This change puts a form in front of that same mechanism. Nothing about writing, publishing, verifying or deleting
a backup changes.

## Goals / Non-Goals

**Goals**

- Configure a destination on any storage provider the installed rclone supports without writing `rclone.conf`.
- Keep every secret rule of the platform: nothing secret in an argument, a log line, an error or an API response.
- Make OAuth providers usable for longer than one token lifetime.

**Non-Goals**

- Running the OAuth authorization from the console. The token comes from `rclone authorize "<type>"`, run by the
  administrator where there is a browser, and is pasted into the form.
- Destinations that cannot receive a stream (OneDrive, pCloud, Mega, Jottacloud… at the time of writing). They
  would need each dump staged on the platform's disk, which the platform does not do; the test refuses them with
  that reason. Lifting this is a separate decision.
- Layered remotes (crypt, chunker, union, alias…) in the form: they need more than one section and stay in
  *Custom configuration*.
- Translating rclone's own texts (provider descriptions, option help): they are shown as rclone gives them, in
  English. The console's own labels and hints are translated as usual.
- Bundling the rclone Go library, or any new dependency.

## Decisions

### 1. The catalog is read from the installed binary

`rclone config providers` prints, as JSON, every backend with its options (`Name`, `Help`, `Default`, `Required`,
`Advanced`, `IsPassword`, `Sensitive`, `Exclusive`, `Examples`, `Hide`, `Type`). `storage.Providers(ctx)` runs it
once per process, keeps the result in memory and returns:

```go
type Provider struct {
    Name, Description string
    OAuth             bool      // has a "token" option
    Options           []Option  // every usable option, basic first
}
type Option struct {
    Name, Help, Default string  // Help: first paragraph
    Required, Advanced  bool
    Secret              bool    // a credential (see below)
    Password            bool    // IsPassword: stored obscured
    Bool                bool
    Exclusive           bool
    Examples            []Example // {Value, Help}
}
```

A failed read (rclone missing) is not cached and is reported by the route as a failed dependency; the rest of the
form (S3, local, custom configuration) keeps working.

Left out of the catalog:

- hidden backends, and options hidden from the configurator (`Hide` is a set of bits: 1 hides an option from the
  configurator and is left out; 2 hides it only from the command line and is a normal configuration option);
- backends that wrap another remote (an option named `remote` or `upstreams`): alias, crypt, chunker, compress,
  hasher, cache, combine, union, archive;
- `local` (the kind *Local directory* exists and has the directory guard), `memory` (nothing is kept) and `s3`
  (the kind *S3* exists, with the multipart limits this platform computes);
- every option whose name matches what `ValidateRclone` refuses (`*command*`, `*program*`, `ssh`,
  `metadata_mapper`) — the form cannot offer what the validator would reject;
- when a backend describes the same option name more than once (variants per sub-provider) it becomes one
  option: the first description, secret or password if any of them says so, with the example values of all, and
  required only if it is required without a sub-provider condition.

An option is **secret** when it is a credential, and that is told by its name: rclone flags it `IsPassword`
(what it stores obscured), or the name matches `pass`, `secret`, `token`, `private`, `key_pem`, `key`, `*_key`,
`*_keys`, `mnemonic`, `cookies`, `authorization`, `credentials`, `session_id`, `sas_url`, `connection_string`,
`access_grant` — and is not the OAuth endpoints (`token_url`, `auth_url`), a date (`*_expiry`) or a public key. A boolean is never
secret. rclone's `Sensitive` flag is **not** used: it marks what `rclone config redacted` hides, which includes
every host, user name, account and folder id — the address of the destination, which the administrator must see
again and which must not change under stored backups (decision 3). The validation against the real catalog lists
the options each rule catches, so a credential the names miss shows up there.

Alternative considered: a hand-written list of a dozen providers with translated fields. Rejected: it is a table
to maintain against every rclone release, and it would be wrong the day the image's rclone is updated.

### 2. What is stored

`Storage.RcloneProvider` (new, plain): the backend name, or empty for a custom configuration. The options live
only in the encrypted `Storage.RcloneConfig`, as the single section the platform builds:

```ini
[dst]
type = <provider>
<name> = <value>
…
```

One place holds the truth; the view is derived from it (decision 4). The remote is always named `dst`, so the
existing "where it points" comparison of remote names is unaffected by an edit.

### 3. Saving a provider destination

Input: `kind = "rclone"`, `rclone_provider`, `rclone_options: {name: value}`, `path`. With an empty
`rclone_provider` the request is the custom configuration of today, unchanged.

Rules, all in `internal/service` and reported per field as `rclone_options.<name>`:

1. the provider must be in the catalog;
2. every option name must be an option of that provider in the catalog (basic or advanced);
3. no value may contain a line break; leading and trailing blanks are trimmed (rclone would trim them too),
   except in a password, where they are part of it and survive obscuring; a value may not begin with `"` or a
   backtick — rclone's parser reads those as quoted values, and an unclosed one swallows the lines after it;
4. an option with `Exclusive` examples must have one of those values;
5. an empty value is not written — except that a **secret** option with an empty or absent value keeps the value
   stored for it, when the destination already has this provider;
6. a required option must end up with a value (given or kept);
7. a password option (`IsPassword`) with a new value is stored in rclone's obscured form. `storage.Obscure` is
   rclone's own scheme (AES-256-CTR under rclone's fixed public key, random IV, unpadded URL-safe base64) written
   here, so the clear text never leaves the process — not even to a child's standard input. A unit test holds a
   value printed by `rclone obscure`, and the validation in the container reads a form-made password back with
   `rclone reveal`;
8. the built text must pass `ValidateRclone` — the same gate as a custom configuration, so an option that runs a
   program cannot enter through a value either (`remote = :sftp,ssh=…:` is already refused there).

Non-secret options are replaced wholesale by what the form sends. A stored secret is replaced only by a new
value; to remove one, the provider is changed (which drops everything) or the destination recreated. This keeps
the form to one rule the administrator already knows from the other secret fields: empty keeps. A stored option
the catalog no longer describes is kept too (decision 4 treats it as secret).

Values are written as `name = value`, one per line, never quoted. Reading (`storage.Section`) removes one pair of
the quotes rclone itself adds when it rewrites a file (backticks around a value holding `#` or `;`, `"""` around
one holding a backtick), so a value survives a rewrite by rclone and the next edit.

**Where it points.** A destination that holds stored backups, or that a run is writing to, cannot change its
provider, its path, or any option that is not secret; only secret options (credentials) can change, as with S3
today. Which options of seventy providers locate the files cannot be told from the catalog, so every non-secret
one counts. This is a guard against moving a catalog by accident, not a boundary against the administrator: a
credential for another account points elsewhere too, here as with S3 keys. The price — no tuning of a
destination while it holds backups — is accepted; a destination without backups is free.

The two countings (stored backups, runs queued or running on a job of this destination) and the write are **one
transaction** on the database's single connection: a run cannot start, nor finish and leave its backup, between
the check and the change. A run exists as a row before it reads its destination, so one that starts after the
transaction reads what the transaction wrote.

The row is read before that transaction, so the write is conditional on the row still being what was read: the
sealed configuration (decision 6) **and the fields that say where it points** — kind, provider, endpoint,
bucket, prefix, path. If another edit moved the destination meanwhile, nothing is written and the edit is made
again on the row as it is now, where the checks above see the new location and what was stored at it.

**Section names.** `ValidateRclone` also checks every section's name against rclone's rule for a remote's name
(letters, digits, `_ . + @ -` and space, not beginning with `-` or space). The name is what the platform puts
before the `:` of every path, and rclone reads a name beginning with `:` as a backend to make on the spot with
its options written in the name — `ssh=` among them. This holds for custom configurations and for the file
rclone leaves behind alike.

### 4. Reading a destination back

`StorageView` gains `rclone_provider`, `rclone_options` (name → value for the options the catalog does not mark
secret) and `rclone_secrets` (the names of the secret options that have a stored value). They are computed by
decrypting and parsing the stored section against the catalog. An option the catalog does not know (rclone was
downgraded) is treated as secret: named, never returned. A custom configuration returns none of this — only
`has_rclone_config`, as today. When the catalog cannot be read, a provider destination is returned with empty
`rclone_options` and every stored option named in `rclone_secrets`; saving it is refused by rule 1 rather than
silently dropping its options.

A view made while the catalog was unavailable names every option as secret and returns no value. If the catalog
is back when the dialog opens, the form would hold empty fields for options that are stored — advanced ones the
form does not even list among them. The view therefore says so itself (`rclone_withheld`), and the dialog shows a
note and does not save such a destination until the page is reloaded and the view is whole.

### 5. The form

The kind select keeps three entries. With *rclone* chosen, a **Provider** select lists the catalog by description,
sorted, with *Custom configuration (rclone.conf)* last. For a provider:

- its basic options, each a field: checkbox for a boolean, select for exclusive examples, text input with the
  examples as suggestions otherwise, password input for a secret (hint *Leave empty to keep the stored one* when
  `rclone_secrets` names it). Label: the option name; hint: rclone's help;
- for an OAuth provider, a **Token** field with the instruction to run `rclone authorize "<type>"`;
- **Other options**: a text area of `name = value` lines for the advanced options, filled on edit with the stored
  non-secret options that are not fields. A secret advanced option may be typed there; it is not shown again;
- **Path inside the remote**, as today.

The provider list is fetched when the dialog opens with kind *rclone* or the kind is switched to it — not with
the destinations page.

### 6. Keeping a configuration rclone rewrote

rclone saves its configuration file when it refreshes an OAuth token (and for a few backends, when it learns an
identifier). With a file per call, that refresh was lost: every call started from the token first pasted, which
works only until the provider stops accepting the original refresh token.

`storage.Dest` gets `Keep *Keeper`:

```go
type Keeper struct {            // the configuration as rclone last left it
    mu   sync.Mutex
    conf string
    Save func(conf string)     // persist; called outside any rclone call
}
```

Every rclone call already ends in one `done()` that removes the file. `done()` now reads the file first; if its
text differs from what was written and still passes `ValidateRclone`, the keeper takes it and calls `Save`. The
next call made through the same `Dest` (the next database of the same run) starts from the kept text.

The service's `Save` re-encrypts and updates the row **only if the row still holds the configuration this
operation started from** (compare-and-swap on the sealed bytes, then the new sealed bytes become the reference).
An administrator's edit made meanwhile wins; so does another operation's refresh. The failure of a save is
logged to the system log and does not fail the backup.

The edit is checked the same way in the other direction. `SaveStorage` reads the stored configuration to keep
its secrets, and writes the row only if it still holds what was read (`UPDATE … WHERE rclone_config IS <read>`);
when a refresh landed in between, no row changes and the edit is made again from what is stored now (up to three
times, then a conflict the administrator can retry). A secret the form gave wins either way; a secret the form
left empty is the refreshed one, not the one read first.

Limit, stated in the README: two operations overlapping on the same destination each refresh on their own. That
is harmless where a refresh token stays valid after use (Google, Dropbox, Microsoft) and can invalidate one of
them where it is single-use (Box). A worker killed in the middle of an upload loses the refresh it held, with
the same consequence. Serialising every operation on a destination would stop two jobs from writing to it at
once, which costs more than it protects.

### 7. Secrets in error text

rclone works with the clear password and with the parts of a token, so those are what an error of its could
carry. `scrub` removes from rclone's error text:

- `Dest.Secrets`, filled by the service: the stored value of every option the catalog marks secret **or does not
  describe**, and for a password option its clear text as well (`storage.Reveal`);
- from the stored configuration **and from every configuration rclone left during the operation** (the keeper
  accumulates them — a token rclone replaced is still valid for a while), in **every section** (a custom
  configuration may wrap other remotes): the value of each option whose name is a credential's, its clear text
  when it is obscured, and the `access_token`, `refresh_token` and `id_token` inside a token.

Every rclone call takes back its configuration file (`done()`) before its error text is built, so a token
refreshed by the failing call itself is already known. Every non-empty secret is replaced, however short, the
longest first so that a secret beginning with another does not keep its tail. Whether an error means "the file
is not there" is told from rclone's **exit status** (3, directory not found; 4, file not found), never from its
words — "no such host" is a failed connection, and a short secret replaced in the text may be part of any word —
and carried as a typed error to `exists`, `Open` and `Delete`. Any other failure keeps the stored entry: `Delete`
fails and the backup stays in the catalog.

A download (`rclone cat`) ends for its reader only when rclone exits with success: at the end of its output the
process is waited for, its configuration file taken back, and a failure returned as a read error with the same
scrubbed text, so a file cut short is never taken for a whole one.

When the catalog cannot be read, the service cannot tell which options of a provider destination are secret:
every stored option but `type` is then treated as one, and its clear text is tried as well.

### 8. API

| Method | Path | Permission | Audit action |
|---|---|---|---|
| GET | `/api/storages/providers` | manage | `storage.providers` |

One line in `routes.go`, one row in the expectations of `server_test.go`. Only administrators create
destinations, so only they need the catalog. The response carries no secret: it is rclone's public description of
its backends.

## Risks / Trade-offs

- [The catalog is whatever the installed rclone says: an option renamed between releases leaves a stored
  destination with an unknown option] → the stored configuration is still valid for the rclone that wrote it and
  keeps working; the unknown option is treated as secret on read and the form asks for the provider's options
  again on the next edit.
- [Seventy providers listed, a few of which the capability check refuses] → the test says why in one sentence;
  the README names the limit. A hard-coded list of "good" providers was rejected for the same reason as a
  hand-written catalog.
- [rclone's SFTP backend does not verify the server's host key unless `known_hosts_file` is set] → the README
  says so next to the SFTP example; the option can be given under *Other options*.
- [Some options name a file on the platform (`key_file`, `service_account_file`, `known_hosts_file`…), which
  rclone then reads as the platform's unprivileged user] → this is what they are for (a key mounted into the
  container), and it is the boundary the custom configuration already has: administrators only, who also choose
  the local directory backups are written to. rclone reports that it cannot parse such a file, not its content.
  Refusing them would remove key-file authentication from SFTP and service accounts from Google, for no gain
  over the custom configuration that stays available.
- [Option values typed by an administrator end in a configuration file] → line breaks refused, names checked
  against the catalog, the whole text through `ValidateRclone`; administrators only; the process is unprivileged.
- [OAuth write-back races between overlapping operations] → decision 6; documented.
- [rclone's help texts are English only] → non-goal; the console's own strings stay translated.

## Migration

`Storage.RcloneProvider` is added by the automatic migration; rows that existed before it hold NULL, which is
read and compared as the empty provider (the conditional write of decision 3 included). Existing rclone destinations
are custom configurations and keep working unchanged; they gain the write-back of decision 6.
