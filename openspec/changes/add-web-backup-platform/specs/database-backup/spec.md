## Purpose

Defines how a single database is dumped, checked and published as a backup file, so that a file present in storage
is always a complete, restorable dump.

## ADDED Requirements

### Requirement: Logical dump of a whole database

The system SHALL back up a database as one logical dump holding its structure and data, including stored routines
and triggers, produced by the engine's native dump tool.

#### Scenario: MySQL or MariaDB database

- **WHEN** a MySQL/MariaDB database is backed up
- **THEN** the result is a gzip-compressed SQL file that recreates the database, its tables, data, routines and
  triggers

#### Scenario: PostgreSQL database

- **WHEN** a PostgreSQL database is backed up
- **THEN** the result is a compressed custom-format archive restorable with `pg_restore`

### Requirement: Consistent dump without blocking writers

The system SHALL take the dump of transactional tables from a single consistent snapshot without holding locks
that block writes for the duration of the dump.

#### Scenario: Writes during a dump

- **WHEN** rows are inserted into an InnoDB table while its database is being dumped
- **THEN** the inserts are not blocked and the dump reflects one point in time

### Requirement: Credentials never on a command line

The system SHALL pass database credentials to the dump tools in a way that does not expose them in a process
argument list, on the platform or on an SSH host.

#### Scenario: Process list during a dump

- **WHEN** the process list is read on the machine running the dump tool while a dump is in progress
- **THEN** the database password does not appear in any argument

### Requirement: Client and server compatibility

The system SHALL detect whether the MySQL dump client supports `--column-statistics` and disable it when it does,
so that a MySQL 8 client can dump a MariaDB server.

#### Scenario: MySQL 8 client against MariaDB

- **WHEN** the dump client knows the `column-statistics` option
- **THEN** the dump runs with that option turned off

#### Scenario: Client without the option

- **WHEN** the dump client does not know the option
- **THEN** the dump runs without passing it

### Requirement: Verification before publishing

The system SHALL publish a backup file only when the dump tool reported success, the whole stream reached the
destination and the content passed the engine's completeness check; any other dump SHALL be discarded and never
appear under a backup name or in the catalog.

#### Scenario: Dump tool fails halfway

- **WHEN** the dump tool exits with an error after writing part of the output
- **THEN** the database is marked failed with the tool's error message and no file is published

#### Scenario: Truncated MySQL dump

- **WHEN** a MySQL/MariaDB dump ends without the tool's completion marker
- **THEN** the database is marked failed as incomplete and no file is published

#### Scenario: Dump without the tables it should have

- **WHEN** a MySQL/MariaDB database has tables but its dump contains no table definition
- **THEN** the database is marked failed as incomplete and no file is published

#### Scenario: Database with no tables

- **WHEN** a database has no tables and its dump completes
- **THEN** the backup is accepted

#### Scenario: PostgreSQL dump tool reports an error

- **WHEN** `pg_dump` exits with an error, or its output is not a PostgreSQL archive
- **THEN** the database is marked failed and no file is published

#### Scenario: Connection lost during a dump

- **WHEN** the connection to the database host or the SSH session drops before the dump tool reports its status
- **THEN** the database is marked failed and no file is published

### Requirement: Backup file naming

The system SHALL store each backup under a name unique to that database of that run, built from the server, the
database, the start time of the run and the run's identifiers, and SHALL never overwrite a file of another run.

#### Scenario: File name

- **WHEN** database `shop` of server `db01` is backed up in a run started on 2026-12-03 at 03:05
- **THEN** the file is stored as `db01/shop/shop-20261203_0305-<id>.sql.gz` (or `.dump` for PostgreSQL) under the
  destination's path, where `<id>` is unique to that database of that run

#### Scenario: Two runs in the same minute

- **WHEN** two runs back up the same database in the same minute, from the same job or from two jobs
- **THEN** two distinct files exist and neither replaces the other

#### Scenario: Unsafe characters in a database name

- **WHEN** a database is named `../etc` or `a/b`
- **THEN** its file is stored inside the server's directory, with the unsafe characters replaced, and the catalog
  keeps the real database name

### Requirement: Recorded result of each database

The system SHALL record, for each database of a run, its status, start and end time, the stored file, its size in
bytes and its SHA-256 checksum, or the error that made it fail.

#### Scenario: Successful database

- **WHEN** a database is backed up and stored
- **THEN** its record shows success, the duration, the file path, the size and the checksum of the stored file

#### Scenario: Failed database

- **WHEN** a database fails
- **THEN** its record shows failure and the error text, with no file

#### Scenario: Secret in a tool message

- **WHEN** a tool's error message contains the database or SSH password
- **THEN** the recorded error shows it masked

### Requirement: Cancellable dump

The system SHALL stop a running dump when its run is cancelled and SHALL leave no partial file behind.

#### Scenario: Cancel during a dump

- **WHEN** a run is cancelled while a database is being dumped
- **THEN** the dump tool is terminated, the partial file is removed and nothing is stored for that database

### Requirement: Large databases

The system SHALL stream a dump from the database to the destination as it is produced, using an amount of memory
and of the platform's disk that does not grow with the size of the database, and SHALL show the bytes written so far
while a dump is running.

#### Scenario: Database larger than the platform's disk

- **WHEN** a database whose compressed dump is larger than the free disk of the platform is backed up to a
  supported destination
- **THEN** the backup completes, because no copy of the dump is kept on the platform

#### Scenario: Progress

- **WHEN** an operator opens a run while a large database is being dumped
- **THEN** the database shows the bytes written so far, growing as the dump advances

#### Scenario: Parallel compression

- **WHEN** a parallel gzip tool is installed where a MySQL/MariaDB dump runs
- **THEN** the dump is compressed with it, and the file is still a standard gzip file

#### Scenario: Rows are not buffered

- **WHEN** a table with hundreds of millions of rows is dumped
- **THEN** the dump tool reads the rows as a stream instead of loading the table in memory

### Requirement: PostgreSQL global objects

The system SHALL store, in every run of a PostgreSQL job with the scope "all databases", one additional item named
"globals": a gzip-compressed SQL file with the server's roles and tablespaces, including role passwords when the
database user is allowed to read them. The item is verified, counted, listed and retained as a database is.

#### Scenario: Whole-server PostgreSQL run

- **WHEN** a PostgreSQL job with the scope "all databases" runs
- **THEN** the run has an item "globals" stored next to the databases

#### Scenario: User without access to password hashes

- **WHEN** the database user cannot read role passwords
- **THEN** one globals file is stored, with the roles and without their passwords, and nothing of the refused
  attempt is in it

#### Scenario: Globals fail

- **WHEN** the globals cannot be dumped or the file lacks its completion marker
- **THEN** the item is failed, the run ends as partial, and every old globals file is kept, whatever retention
  does to the database backups of the runs they came from

#### Scenario: Retention of globals

- **WHEN** retention keeps the first backup of a month for the databases of a job
- **THEN** the globals file of that same run is kept as well

### Requirement: Encrypted database connections

The system SHALL connect to a database according to the server's TLS setting: the client's default, encryption
disabled, encryption required, or encryption required with verification of the server's certificate.

#### Scenario: Server without TLS

- **WHEN** a server is set to disabled and the database does not offer TLS
- **THEN** the test and every dump connect in clear, even with a client that requires encryption by default

#### Scenario: Encryption required and not offered

- **WHEN** a server is set to require encryption and the database does not offer TLS
- **THEN** the test and every dump fail, and no credential is sent in clear

#### Scenario: Certificate verification fails

- **WHEN** a server is set to verify the certificate and the database presents one that is not trusted or is for
  another host
- **THEN** the test and every dump fail with a certificate error
