# Security

This page explains how go-webbackup handles what must be protected: the credentials it stores and how they reach
the dump tools, sign-in and sessions, what each role may do, what is written to the audit trail, the checks on SSH
host keys and on rclone configurations, and the headers the console sends. It ends with what go-webbackup does
**not** protect, so you can cover it yourself.

## Stored credentials

| | |
|---|---|
| What is encrypted | Database passwords, SSH passwords, SSH private keys and their passphrases, S3 secret keys, whole rclone configurations, the SMTP password |
| How | AES-256-GCM, a fresh nonce per value |
| The key | `<data_dir>/webbackup.key` (or `secret_key_file`): 64 hexadecimal characters, readable by the process's account only, generated on the first start |
| Console passwords | Not encrypted but hashed with bcrypt; 10 to 72 characters |

The key is generated only when the database holds no secret yet. On a database that does, a missing key **stops
the start** with a message instead of creating a new one: a new key would make every stored credential unreadable
for good. A key file that is not the right one is caught at the start when a mail password is stored (it is the
value the start tries to open); otherwise it shows as an error the first time a credential is used. **Back the key
up together with the database** ([Deployment](deployment.md#backing-up-the-console-itself)).

Once saved, a secret is never sent back. The API answers with flags such as `has_db_password` or `has_ssh_key`, the
forms show an empty field, and an empty field on save keeps the stored value. The S3 access key is not treated as
a secret and is shown.

## How secrets reach the tools

- **Never in a process argument.** A dump is a shell script fed to `sh -s` on standard input, locally or through
  the SSH session; the database password is an exported variable inside that script (`MYSQL_PWD`, `PGPASSWORD`).
  `ps` on the platform or on the database server shows `sh -s` and the dump tool's options, not the password.
- **Quoted.** Every value placed in a script (host names, user names, database names, passwords) goes through one
  single-quoting function, so a name with a quote or a `$` in it is data, not shell.
- **rclone** gets its configuration from a private file that exists for one call, named in the environment
  (`RCLONE_CONFIG`), in a directory only the process's account can read.
- **Never in a log.** Error text coming back from a tool is scrubbed of every secret of that server or destination
  before it is stored in the run's log, shown in the console, written to the audit trail or mailed.
- **Files.** Every process runs with umask 077: the database, the key, the generated password and the temporary
  files are readable by the account that runs go-webbackup and nobody else.

## Sign-in and sessions

| | |
|---|---|
| Cookie | `webbackup_session`: `HttpOnly`, `SameSite=Lax`, `Secure` when HTTPS is on or `secure_cookie` is set; it ends with the browser session |
| Token | 32 random bytes; the database keeps only its SHA-256 |
| Lifetime | Idle time: the session ends after the session lifetime without use (12 hours by default, *Settings → Operation*), and every use extends it |
| Failed sign-ins | 5 a minute per user name and 20 a minute per address, then `429`; a wrong user name and a wrong password take the same time and give the same answer |
| Changing your password | Ends your other sessions |
| An administrator changes a user's password or role, or disables the user | Ends that user's sessions |
| The last administrator | Cannot be deleted, disabled or given another role; nobody can delete their own account |

The first start creates the user `admin`, with `admin_password` when it is set, or a generated password written to
`<data_dir>/admin-password.txt`. The log names the file, never the password. The console does not delete that
file: change the password and remove it.

If nobody can sign in any more, `go-webbackup user passwd <username>` on the host (or in the container) sets a new
password from the data directory, and is itself written to the audit trail.

## Roles

![Users and their roles](screenshots/14-users.png)

| | Administrator | Operator | Read-only | Report |
|---|:---:|:---:|:---:|:---:|
| Dashboard, runs and their logs, the backup catalog | ✓ | ✓ | ✓ | ✓ |
| See servers, destinations and jobs | ✓ | ✓ | ✓ | |
| Run and cancel jobs, test a server or a destination, list a server's databases, download a backup | ✓ | ✓ | | |
| Create, change and delete servers, destinations and jobs; delete a backup; reset an SSH host key | ✓ | | | |
| Users and settings | ✓ | | | |
| The audit trail, the system log and their CSV export | ✓ | | | ✓ |
| Change their own password | ✓ | ✓ | ✓ | ✓ |

The role is checked on the server, for every route, from one table (`internal/server/routes.go`); the console only
hides what a role cannot use. A request a role may not make is answered `403` and recorded as a denial.

## The audit trail

![The audit trail](screenshots/12-audit.png)

The *Audit* page has two lists, both kept in the database:

| | What is in it |
|---|---|
| **User actions** | Every request that changes something (create, change, delete, run, cancel, test), every sign-in and failed sign-in, every denial by role, every download of a backup and every CSV export. Each entry has the time, the user and role, the address, the action, the target, the result (`ok`, `denied`, `error`) and a detail |
| **System log** | What the platform did by itself: a process started, a schedule fired or was skipped, a run ended or was found interrupted, retention deleted a file, a notification was sent or failed |

- The detail of a change names **which** secrets were set ("secrets set: …"), never their values.
- Changes made from the shell with `go-webbackup user …` are recorded as `cli:<operating system user>`.
- Filters: user, action, result, text, and a period. *Export CSV* writes what the filter shows (up to 5 000 rows);
  cells that a spreadsheet would read as a formula are neutralised.
- Both lists are pruned after the log retention (180 days by default, 0 keeps everything).
- The audit trail cannot be edited or cleared from the console or the API.

![One audit entry](screenshots/13-audit-entry.png)

## Requests from other sites

- The API has no CORS headers: a page of another origin cannot read its answers.
- Every `POST`, `PUT`, `PATCH` and `DELETE` must carry an `X-Requested-With` header, which a form on another site
  cannot send, and when the browser sends `Origin`, its host must be the request's `Host`. Otherwise the answer is
  `403`.
- The cookie is `SameSite=Lax`.

## Headers

| Header | Value |
|---|---|
| `Content-Security-Policy` | `default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self' data:; frame-ancestors 'none'` |
| `X-Frame-Options` | `DENY` |
| `X-Content-Type-Options` | `nosniff` |
| `Referrer-Policy` | `same-origin` |

The console loads nothing from another host: no CDN, no external font, no analytics, and no inline script.

## SSH host keys

A server in SSH mode is not trusted on first use silently. The host key is recorded when someone presses *Test
connection* and the test succeeds; the console then shows its fingerprint to compare with the server's. From then
on every session (runs included) requires exactly that key:

- a server whose key is not recorded yet does not run: "test the server first";
- a different key stops the session with a host key mismatch, and nothing is sent;
- changing the SSH host or port forgets the key; *Forget it* in the server's form does the same on purpose (after
  a reinstall), and is audited.

## rclone configurations

An rclone configuration can name programs for rclone to run. go-webbackup refuses them, in the provider form and in
a custom configuration alike: any option whose name contains `command` or `program`, the options `ssh` and
`metadata_mapper`, and the same given inline in a value. Section names are limited to letters, digits, spaces and
`_ . + @ -`. The `local` and `memory` backends are not offered as providers.

Credentials typed into a provider form are recognised by the option's name and by rclone's own "password" flag,
stored inside the encrypted configuration (passwords in rclone's obscured form), and never shown again. An option
the installed rclone does not know is treated as a secret.

## Transport

| Connection | Protection |
|---|---|
| Browser to console | HTTPS when `tls_mode` is `self-signed` or `cert`, or when a proxy ends it: [Standalone HTTPS](standalone-https.md), [Behind a reverse proxy](reverse-proxy.md) |
| Worker to a database server, direct mode | Per server: the client's default, disabled, required, or required with the certificate verified ([Servers and jobs](servers-and-jobs.md#tls-to-the-database)) |
| Worker to a database server, SSH mode | The SSH session, with the recorded host key; the database connection is local to the server |
| Worker to a destination | The provider's own: HTTPS for S3 when the endpoint is `https://`, and whatever the rclone backend uses |
| Worker to the mail server | TLS from the start on port 465; STARTTLS on other ports **when the server offers it** |

## What is not protected

- **The dump files are not encrypted by go-webbackup.** They are as private as the destination. For encrypted
  files, use a destination that encrypts: server-side encryption of the bucket, or an rclone `crypt` remote in a
  [custom configuration](destinations.md#custom-configuration).
- **The data directory is the trust boundary.** The key lies beside the database it protects: whoever can read
  both can read every stored credential. Encryption protects a copy of the database that leaks **without** the
  key; protect the directory and its backups accordingly.
- **Plain HTTP by default.** `tls_mode` is `off` until you change it; use that only on the loopback address or
  behind a proxy.
- **No second factor, no single sign-on, no password expiry.** Accounts are local, with a password.
- **Behind a proxy the console sees the proxy's address**: there is no trusted-proxy setting, so the audit trail
  and the per-address sign-in limit work with the proxy's address.
- **The sign-in throttle is in memory** and is forgotten when `serve` restarts.
- **SFTP destinations through rclone** check the server's host key only when `known_hosts_file` is set in the
  destination ([Destinations](destinations.md#sftp)).
- **A mail server that offers no STARTTLS** on a port other than 465 is spoken to in clear text.
- **The account a job uses on a database server** is yours to limit: go-webbackup needs it to read, not to write.
