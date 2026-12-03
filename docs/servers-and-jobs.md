# Servers and jobs

This page explains the two things you create most in the console: a **server** (a database host to back up, reached
directly or over SSH) and a **job** (which databases of a server go to which destination, when, and for how long
the files are kept). It covers every field of both forms, the schedule, the retention rule exactly as it is
applied, the notification mail, and how to run, follow and cancel a run. Where the files go is in
[Destinations](destinations.md).

![One run: queued, then for each database a .part file, the dump piped through gzip, verification, and commit or abort](images/diagram-backup-run.png)

## Servers

![The list of servers](screenshots/03-servers.png)

*Servers → New server.* A server is one database host and one account on it.

| Field | What |
|---|---|
| **Name** | Letters, digits, dot, dash and underscore (up to 63 characters, starting with a letter or a digit). It names the backup folder, so choose it once |
| **Engine** | *MySQL / MariaDB* or *PostgreSQL* |
| **Host**, **Port** | The database's address; the port defaults to 3306 or 5432 |
| **User**, **Password** | The database account the dumps are made with. The password is stored encrypted and never shown again: an empty field keeps the stored one |
| **Encryption (TLS/SSL)** | Of the database connection: see [below](#tls-to-the-database) |
| **Access** | *Direct* or *SSH*: see [below](#direct-or-ssh) |

![The server form](screenshots/04-new-server.png)

### Direct or SSH

| | Direct | SSH |
|---|---|---|
| Who connects to the database | The platform's own client tools, to the database port | The tools **installed on the server**, started through an SSH session |
| What the network must allow | The database port, from the platform | The SSH port, from the platform |
| Host to give for the database | Its address as the platform sees it | Its address **as seen from the SSH host**: often `127.0.0.1` |
| What the server needs | Nothing | `sh`, `gzip` (or `pigz`) and its own `mysqldump` or `mariadb-dump`, or `pg_dump` (and `pg_dumpall`) |
| What is installed or written on the server | Nothing | Nothing: the dump comes back through the SSH session |

SSH mode is the one to use when the database port is not reachable, and when the server's version needs its own
tools (the image's MySQL client is MariaDB's, and its `pg_dump` is version 18).

SSH fields: **SSH host**, **SSH port** (22), **SSH user**, and the **authentication**: a *private key* (OpenSSH or
PEM, with its passphrase when it has one) or *login and password*. They are stored encrypted like the database
password.

**The SSH host key.** It is recorded when *Test connection* succeeds for the first time, and the console shows its
fingerprint: compare it with the server's before trusting it. From then on every session requires that key. A
server whose key is not recorded yet shows *not tested* in the list and **does not run backups** until it is
tested. Changing the SSH host or port forgets the key; *Forget it* in the form does the same after a reinstall.

### TLS to the database

| Choice | MySQL, MariaDB | PostgreSQL |
|---|---|---|
| **Client default** | Whatever the client tool does by itself | The same |
| **Disabled** | No TLS | `sslmode=disable` |
| **Required** | TLS, the server's certificate not checked | `sslmode=require` |
| **Required, certificate verified** | TLS, the certificate checked against the host name | `sslmode=verify-full`, with the system's certificate authorities |

The MySQL and MariaDB clients name these options differently; the right ones for the installed client are chosen
at each connection.

### Test connection

*Test connection* opens the SSH session when there is one, runs the client, and answers with the server's version,
or with the error: a tool that is missing is named. It gives up after 40 seconds. A server cannot be deleted while
a job uses it.

## Jobs

![Jobs above, runs below](screenshots/07-jobs.png)

*Jobs → New job.* A job belongs to one server and one destination.

![The job form](screenshots/08-new-job.png)

### What to back up

| Choice | What it means |
|---|---|
| **All databases** | Whatever the server has **at each run**: a database created later is included. *Databases to leave out* is a list the job never backs up |
| **Only the ones I pick** | A fixed list, picked from the server's live list. A database created later is not included until it is added; one that no longer exists fails in the run as "database not found on the server" |

What "all databases" lists:

- **MySQL, MariaDB**: every database except `information_schema`, `performance_schema`, `sys` and `test`. The
  `mysql` system database **is** included (it holds the accounts); leave it out in the job if you do not want it.
- **PostgreSQL**: every database that accepts connections and is not a template, plus one more item,
  **`(globals)`**: the roles and tablespaces of the cluster (`pg_dumpall --globals-only`), which a database dump
  does not contain.

**Critical databases** is an optional list: when one of them is not stored in a run, that run deletes **no** old
backup of any database (see [Retention](#retention)).

### When it runs

| Frequency | Runs |
|---|---|
| **Manual only** | Only when someone presses *Run now* |
| **Hourly** | Every 1, 2, 3, 4, 6, 8 or 12 hours, at the minute you give |
| **Daily** | Every day at a time |
| **Weekly** | On a weekday at a time |
| **Monthly** | On a day of the month (up to 28, so every month has it) at a time |
| **Custom cron expression** | Five fields: minute, hour, day, month, weekday, for example `5 3 * * *` |

- Times are in the **server time zone**: the `timezone` key of the configuration, shown on the dashboard and in the
  form. A new job starts as daily at 03:05.
- *Schedule enabled* unchecked pauses the schedule without losing it: the job then runs only when started by hand.
- A job never overlaps itself. When a schedule fires while the previous run of the job is still queued or
  running, that firing is **skipped** and recorded in the system log; it is not run later.
- The worker fires the schedules. With no worker running nothing fires, and the dashboard says so.

### Retention

*Delete old backups* keeps:

- **every backup of the last N days**;
- if wanted, **the first backup of each month for M months**;
- if wanted, **the first of each year for Y years**.

*Keep every backup* (N = 0) never deletes anything: the destination keeps growing. A new job starts with 7 days.

Exactly how it is applied:

1. Retention runs at the end of a run, and only for the databases **that run just stored**. A database that failed
   keeps every old backup it has.
2. Nothing is deleted after a run that was cancelled, that timed out, or that stored nothing.
3. Nothing is deleted, for any database, when a database marked **critical** was not stored in the run.
4. For each database, the stored backups of the job are put in order. The first one of each calendar year is kept
   as **yearly** while it is younger than Y years; the first one of each calendar month is kept as **monthly**
   while it is younger than M months; the others are **daily** and are deleted once they are older than N days. A
   monthly or yearly backup whose time has passed becomes daily, and goes the same way.
5. "First of the month" is the first backup **that was stored** in that month, in the server time zone, whatever
   its day.
6. A file the destination refuses to delete stays in the catalog as stored and is tried again by the next run.
7. PostgreSQL globals have no history of their own: a globals file lasts as long as a database dump of its run,
   and is deleted, by a later run that stored its own globals, once none is left.

The class of each file is the *Kept as* column of the *Backups* page. The history of a database belongs to the job
**and the server's name**: a job pointed at another server starts a new history and does not delete the old one.

Retention is the only thing that deletes backups by itself. A user with the right role can delete one file on the
*Backups* page.

### Who is told

*Send an e-mail*: **never**, **when a run fails or is partial**, or **after every run**, to the addresses you list
(separated by commas). The mail is plain text: the summary, one line per database and the run's log, with the
subject `[<console name>] <STATUS>: <job> (<server>)`. It needs the mail server of *Settings → E-mail (SMTP)*; a
mail that cannot be sent is retried, and a failure is recorded in the system log.

## Running a job

| Action | What happens |
|---|---|
| **Run now** | The run is queued and appears in the list below the jobs. A job that already has a run queued or running answers so instead |
| **Cancel the run** | The dump in progress is stopped and its partial file removed; databases already stored keep their files. Nothing old is deleted |
| **Open the run** | The run's detail: status, trigger (schedule or manual), duration, size, one line per database with its file or its error, and the log |

![A job running: progress, the current database and the bytes so far](screenshots/09-job-running.png)

While a job runs, its line shows how many databases are done, the one being dumped, the bytes written so far and
the time elapsed, refreshed every few seconds; the page tells you when it ends.

![The detail of a run, with its log](screenshots/10-run-detail.png)

| Run status | Meaning |
|---|---|
| `queued` | Waiting for the worker. "Waiting for a worker…" for long means no worker is running |
| `running` | Being executed |
| `success` | Every database was stored |
| `partial` | Some were stored, some failed |
| `failed` | None was stored, or the run timed out or was interrupted |
| `cancelled` | Cancelled by a user |

Each database of a run has its own status and, when it failed, its own error; the others are not affected.

## File names

Every database becomes one file, under the destination's root (its directory, its bucket and prefix, or its path
inside the remote):

```
<server>/<database>/<database>-<YYYYMMDD_HHMM>-<id>.sql.gz     MySQL / MariaDB (gzip)
<server>/<database>/<database>-<YYYYMMDD_HHMM>-<id>.dump       PostgreSQL (pg_dump custom format)
<server>/_globals/globals-<YYYYMMDD_HHMM>-<id>.sql.gz          PostgreSQL roles and tablespaces
```

- `<server>` is the server's name; the date is when the run started, in the server time zone; `<id>` is the run's
  number. A run that was resumed after a worker restart adds `-r2` (and so on) after the id for the databases it
  dumps again.
- A character outside letters, digits, dot, dash and underscore in a database name becomes `_` in the file name;
  the catalog keeps the real name.
- While a dump is being written the file has a temporary name ending in `.part`. It gets its backup name only when
  the dump was verified; otherwise it is removed.
- The SHA-256 and the size of every file are in the catalog (*Backups*).

## Limits

- One server is one account on one host. A job belongs to one server and one destination; to send the same
  databases to two destinations, create two jobs.
- The databases of a run are dumped one after the other.
- A skipped schedule is not run later, and a schedule missed while the worker was stopped is not caught up.
- MySQL dumps use `--single-transaction`: tables of engines without transactions (MyISAM) are not dumped from a
  consistent snapshot.
- PostgreSQL globals contain the role passwords only when the account may read them; otherwise they are dumped
  without (`--no-role-passwords`).
- Tables, databases or schemas cannot be filtered inside a database: a database is dumped whole.
