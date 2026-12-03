# Destinations

This page explains where the backup files go. A **destination** is one of three kinds: an S3 bucket (AWS or a
compatible service), a local directory, or a storage provider reached through rclone (SFTP, WebDAV, Google Drive,
Azure Blob, Backblaze B2 and the rest of rclone's list). It covers the fields of each, what the *Test destination*
button checks, what every destination must be able to do, what can still change once a destination holds backups,
and the limits of each kind.

![The list of destinations](screenshots/05-storage.png)

## What every destination must do

A dump is streamed: it is never written to the platform's disk first. So a destination must be able to

1. **receive a stream** whose size is not known in advance, and
2. **move or copy a file on its own side**, because a dump is written under a temporary `.part` name and gets its
   backup name only once it is verified.

*Test destination* checks both, then writes a small test file, reads it back and removes it (it gives up after 60
seconds). Every run checks the first two again before it dumps anything. A destination that cannot do them is
refused with the reason; go-webbackup never works around it by staging a dump on its own disk.

| Kind | Stream | Rename after verification |
|---|---|---|
| Local directory | yes | atomic rename, with `fsync` of the file and of the directory |
| S3 | multipart upload | a server-side copy and delete |
| rclone provider | depends on the provider | the provider's server-side move or copy |

## S3

For AWS S3 and compatible services (RustFS, MinIO and others).

| Field | What |
|---|---|
| **Endpoint** | Empty for AWS. For another service, its URL, starting with `http://` or `https://`, for example `https://s3.example.com` or `http://rustfs.example.com:9000` |
| **Region** | The bucket's region. A region or an endpoint is required; with an endpoint and no region, `us-east-1` is used |
| **Bucket** | **It must already exist**: go-webbackup does not create buckets |
| **Prefix** | An optional folder inside the bucket, for example `databases/production` |
| **Access key** | Shown again when the destination is edited |
| **Secret key** | Stored encrypted, never shown again: an empty field keeps the stored one |
| **Path-style addresses** | On by default: what RustFS, MinIO and most self-hosted servers need. Turn it off for a service that wants the bucket in the host name |

The account needs to read, write, copy and delete objects in that bucket (under that prefix), multipart uploads
included: a dump is uploaded, copied to its backup name on the service's side, and old ones are deleted.

### Part size and the largest file

An upload is multipart. S3 allows 10 000 parts per object, so the part size decides the largest dump one file can
hold, and how much memory a running dump uses (two parts are in flight):

| Part size | Largest file | Memory per running dump |
|---|---|---|
| 64 MiB (default) | 625 GiB | about 128 MiB |
| 128 MiB | 1 250 GiB | about 256 MiB |
| 256 MiB | 2 500 GiB | about 512 MiB |
| 512 MiB | 5 000 GiB | about 1 GiB |

The part size is `s3_chunk_mb` in the configuration and *Settings → Operation* in the console, from 5 to 5120 MiB;
it applies to every S3 destination. A dump that would pass the limit fails with "the dump is larger than the
maximum size of one file in S3", and its partial upload is removed. The size is of the **compressed** dump. The
service's own limit on the size of one object still applies.

### A lifecycle rule worth adding

Add a rule to the bucket that removes **incomplete multipart uploads** and objects ending in **`.part`** after a
day. go-webbackup removes both itself when a dump fails or is cancelled, but a worker that is killed in the middle
of an upload cannot.

## Local directory

One field: the **directory**, an absolute path as the platform sees it. In the container that is a mounted volume
(for example `/backups`, or `/data/backups` inside the data volume): see
[Install with Docker](install-docker.md#a-local-directory-as-destination). With one container per service, the
console and the worker must both see it: a directory under `/data` already is.

Files are created for the account that runs go-webbackup only. The directory can be a mounted network file system;
the rename is then as atomic as that file system makes it.

## rclone providers

Choose *rclone provider*, then the **provider** from the list. The list, the fields of each provider and their
help texts come from the rclone that is installed (`rclone config providers`), so they are rclone's own names, in
English, and a newer rclone brings its new providers with it.

![A new destination on an rclone provider](screenshots/06-new-destination.png)

| In the form | What |
|---|---|
| **Provider** | SFTP is preselected. *Custom configuration (rclone.conf)* is the last entry |
| The provider's main options | One field each: host, user, account, and so on |
| **Other options** | The provider's advanced options, one per line as `name = value`, with the names [rclone's documentation](https://rclone.org/overview/) gives them |
| **Path inside the remote** | A folder; for object storage, the bucket or container and a folder inside it |

Credentials are recognised by the option's name. They are stored inside the encrypted configuration, passwords in
the form rclone itself uses, and none is shown again: an empty secret field keeps the stored one.

Not in the list, on purpose: S3 and the local directory (they are the two kinds above), rclone's `memory` backend,
and the backends that wrap another remote (`alias`, `crypt`, `chunker`, `compress`, `hasher`, `combine`, `union`
and the like), which need a [custom configuration](#custom-configuration).

### OAuth providers

Google Drive, Dropbox, Box and other providers that sign in through a browser need a token made somewhere a browser
is. On your own computer, with rclone installed:

```bash
rclone authorize "drive"
```

(`drive` is the provider's rclone name; the form shows the command for the provider you picked.) Paste the JSON it
prints into the **token** field.

When rclone refreshes the token during an operation, go-webbackup stores the new one. Two operations that overlap
on the same destination each refresh on their own: harmless for Google, Dropbox and Microsoft, a risk where a
refresh token can be used only once (Box). Give such a destination to one job at a time.

### SFTP

rclone checks the SFTP server's host key **only when `known_hosts_file` is set**. Put it under *Other options*:

```
known_hosts_file = /data/known_hosts
```

with a `known_hosts` file you placed in the data volume. Without it the server's key is not checked. (This is the
SFTP *destination*; a database server reached over SSH has its own host key check, described in
[Servers and jobs](servers-and-jobs.md#direct-or-ssh).)

### Providers that are refused

- A provider that **cannot receive a stream** is refused by the test and by every run, with "this remote cannot
  receive a stream". At the time of writing that is the case of OneDrive, pCloud, Mega and Jottacloud in rclone.
- **WebDAV** depends on the server, which the `vendor` option names: Nextcloud, ownCloud and rclone's own server
  can; a plain WebDAV server cannot.
- **Options that make rclone run a program** are refused in the form and in a custom configuration: an option
  whose name contains `command` or `program`, the options `ssh` and `metadata_mapper`, and the same written inline
  in a value. A destination is configuration, not a way to run commands on the platform.

### Custom configuration

*Custom configuration (rclone.conf)* takes the text of an rclone configuration, for what the form does not cover:
layered remotes above all.

```ini
[backups]
type = crypt
remote = store:db-backups
password = <as written by "rclone obscure">

[store]
type = sftp
host = sftp.example.com
user = backup
key_file = /data/keys/sftp_ed25519
known_hosts_file = /data/known_hosts
```

- **The first section is the destination**; it must have a `type`. Other sections are the remotes it refers to.
- Section names may contain letters, digits, spaces and `_ . + @ -`.
- The whole text is stored encrypted and is not shown again when the destination is edited: an empty field keeps
  the stored one; to change it, paste the whole new configuration.
- Files it names (`key_file`, `known_hosts_file`) are paths as the platform sees them: put them in the data volume.
- A `crypt` remote like the one above is how to get **encrypted backup files**: go-webbackup does not encrypt the
  dumps itself.

## What can change later

| | |
|---|---|
| A destination with no stored backup | Everything can change |
| A destination that holds stored backups, or that a run is writing to | Only its **name and credentials**. Not the kind, provider, endpoint, bucket, prefix, directory, path or other options: the catalog says where each file is, and would point nowhere |
| Deleting a destination | Refused while a job uses it or the catalog has stored backups in it. Deleting it never touches the files |

To move to another place, create a new destination and point the jobs at it; the old backups stay where they are,
in the catalog, until their retention ends or you delete them.

## Environment

rclone reads its own `RCLONE_*` variables from the environment of the console and the worker, so an option set
that way on the container applies to every S3 and rclone destination. go-webbackup sets `RCLONE_CONFIG`,
`RCLONE_RETRIES`, `RCLONE_LOW_LEVEL_RETRIES`, `RCLONE_CONTIMEOUT` and `RCLONE_STATS` itself.

## Limits

- **The dump files are not encrypted by go-webbackup.** Use the bucket's server-side encryption or an rclone
  `crypt` remote.
- **"Complete or not at all" is as strong as the destination's rename.** A local directory gives an atomic
  rename. S3 and most object stores copy and delete on their side, so for a moment both names exist; a file with a
  backup name is always a complete, verified dump.
- **S3 and rclone destinations need the `rclone` binary** on the platform. The image has it; with the release
  binary you install it.
- **The provider list is the installed rclone's.** A provider or option that a newer rclone added is not there
  until rclone is updated (a new image).
- **One destination per job.** For a second copy, create a second job, or replicate at the storage.
- **go-webbackup does not create buckets** and does not manage lifecycle rules, versioning or object locks: those
  are the bucket's.
