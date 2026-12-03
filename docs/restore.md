# Restore

This page explains how to get a backup back into a database. go-webbackup does not restore from the console: its
files are the plain formats of the databases' own tools, so you restore them with those tools, on any machine, with
or without go-webbackup. The page covers finding and downloading a file, checking it, the restore commands for
MySQL, MariaDB and PostgreSQL, and the one incompatibility between MariaDB versions you may meet.

## 1. Find the file

![The catalog of backups](screenshots/11-backups.png)

The *Backups* page is the catalog of every file that was stored: date, server, database, job, destination, size,
how retention classes it (*Kept as*: daily, monthly or yearly), its SHA-256 and its status. Filter by server,
database and status.

There are two ways to the file:

- **Download** in the catalog (roles Administrator and Operator). The file is streamed from the destination
  through the console to your browser, and the download is written to the audit trail.
- **Take it from the destination yourself**, with the provider's own tools. The path is the one the catalog shows:
  `<server>/<database>/<database>-<YYYYMMDD_HHMM>-<id>.sql.gz` (or `.dump`) under the destination's root. This
  works without go-webbackup, which is the point of plain files: see
  [file names](servers-and-jobs.md#file-names).

For a large file, the second way is the better one: it does not pass through the console.

## 2. Check it

The catalog holds the SHA-256 of every file, computed while it was written; the button beside it copies it.
Compare:

```bash
sha256sum shop-20261203_0305-42.sql.gz
```

A gzip file can also be tested by itself:

```bash
gunzip -t shop-20261203_0305-42.sql.gz
```

## 3. Restore

### MySQL and MariaDB

A `.sql.gz` file is the gzip-compressed output of `mysqldump` (or `mariadb-dump`) for one database, with its
routines and triggers:

```bash
gunzip -c shop-20261203_0305-42.sql.gz | mysql -u root -p
```

(`mariadb` in place of `mysql` on a MariaDB host.)

- The dump names its database: it contains `CREATE DATABASE` (if it does not exist) and `USE`, so it restores into
  a database **of the same name**, and no database is given on the command line.
- It drops and recreates each table it contains. Tables that exist in the target but not in the dump are left as
  they are.
- To restore under another name, restore on another server, or edit the `CREATE DATABASE` and `USE` lines at the
  top of the dump.

**A dump from a recent MariaDB and an older client.** Dumps made by recent MariaDB dump tools (for example
`mariadb-dump` 10.11) begin with the line

```
/*M!999999\- enable the sandbox mode */
```

An older `mariadb` client that does not know it (for example 11.3.2) stops with
`ERROR at line 1: Unknown command '\-'`. Restore with a client at least as new as the dump tool, or drop that first
line:

```bash
zcat file.sql.gz | sed '1{/^\/\*M!999999/d}' | mariadb db
```

### PostgreSQL

A `.dump` file is `pg_dump`'s custom format (already compressed), restored with `pg_restore`:

```bash
pg_restore -U postgres -d shop --clean --if-exists shop-20261203_0305-42.dump
```

- The database (`shop` here) must exist; `--clean --if-exists` drops each object of the dump before recreating it.
  To restore into a new, empty database, create it first (`createdb -U postgres shop`) and leave those two options
  out.
- `pg_restore` must be at least as new as the `pg_dump` that made the file (version 18 in the image, in direct
  mode; the server's own in SSH mode).
- The custom format lets `pg_restore` list the content (`pg_restore -l`), restore one table (`-t`), or run in
  parallel (`-j`).

**Roles and tablespaces** are not in a database dump. A job of *all databases* also stores the cluster's globals,
in `<server>/_globals/`. Restore them **before** the databases, so that the owners exist:

```bash
gunzip -c globals-20261203_0305-40.sql.gz | psql -U postgres
```

When the account of the job could not read the role passwords, the globals were dumped without them: set the
passwords again after the restore.

## A whole server

1. Install the same major version of the database, or a newer one.
2. PostgreSQL: restore the globals.
3. Restore each database from the file of the same run: the files of one run share the date and the run number in
   their names.
4. MySQL and MariaDB: accounts and grants live in the `mysql` database, which an *all databases* job backs up like
   any other. Restoring it onto a different version is not always possible; recreating the accounts is the safe
   path.

## Test your restores

A dump is verified when it is made (the tool's exit status, the end of the compressed stream, the completion
marker, the tables), and its checksum is kept. None of that replaces restoring it: restore a backup into a scratch
server from time to time, and look at the data.

## Limits

- **No restore from the console**, and no scheduled restore test.
- **Logical dumps**: a restore replays SQL (or `pg_restore` does), which takes time in proportion to the data and
  its indexes. There is no point-in-time recovery: you get the database as it was when its dump started.
- **A run is not one instant across databases.** Each database is dumped in its own transaction, one after the
  other: two databases of the same run are consistent each in itself, not with each other.
- **A deleted backup is gone.** The catalog keeps its row (status *deleted*) but the file was removed from the
  destination; go-webbackup has no recycle bin. Versioning on the bucket is the way to have one.
