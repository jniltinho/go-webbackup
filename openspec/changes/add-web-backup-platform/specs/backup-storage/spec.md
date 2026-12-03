## Purpose

Defines where backup files are kept — S3-compatible object storage, a local directory or any rclone remote — and
the catalog that tells which backups exist and lets them be downloaded or deleted.

## ADDED Requirements

### Requirement: Storage destinations

The system SHALL keep storage destinations with a unique name and one of three kinds: S3-compatible object storage,
local directory, or rclone remote. S3 SHALL be the kind offered by default.

#### Scenario: New destination form

- **WHEN** an administrator opens the form for a new destination
- **THEN** the kind S3 is preselected

#### Scenario: Duplicate name

- **WHEN** an administrator saves a destination with a name already in use
- **THEN** the system refuses it

### Requirement: S3-compatible destination

The system SHALL store backups in an S3-compatible service given an endpoint, region, bucket, optional path
prefix, access key, secret key and addressing style, working with AWS S3 and with self-hosted services such as
RustFS and MinIO.

#### Scenario: Self-hosted endpoint

- **WHEN** a destination points to a RustFS or MinIO endpoint with path-style addressing
- **THEN** backups are stored in the bucket under the prefix

#### Scenario: Largest file

- **WHEN** a dump is larger than the configured maximum size of one file in S3 (625 GiB by default)
- **THEN** the database is marked failed with a message naming the limit and the setting that raises it

#### Scenario: AWS without an endpoint

- **WHEN** a destination has a region and no endpoint
- **THEN** backups are stored in AWS S3 in that region

### Requirement: Local destination

The system SHALL store backups in a directory of the platform's file system, creating it when missing.

#### Scenario: Missing directory

- **WHEN** the directory of a local destination does not exist
- **THEN** it is created on the first write

#### Scenario: Relative path

- **WHEN** an administrator saves a local destination with a path that is not absolute
- **THEN** the system refuses it

### Requirement: rclone destination

The system SHALL store backups in a remote described by an rclone configuration supplied by an administrator — one
or more sections, the first being the remote used — plus a path inside it, and SHALL refuse a configuration with an
option that makes rclone run an external command.

#### Scenario: SFTP remote

- **WHEN** a destination holds an rclone section of type `sftp` and a path
- **THEN** backups are stored on that SFTP server under the path

#### Scenario: Layered remote

- **WHEN** the configuration has a `crypt` section first and the section it wraps after it
- **THEN** backups are stored through the first section

#### Scenario: Remote that cannot stream or rename

- **WHEN** an administrator tests an rclone destination whose remote cannot receive a stream or cannot move a
  file on the server side
- **THEN** the test fails and says which capability is missing

#### Scenario: Command hidden in a nested remote

- **WHEN** a configuration value embeds a remote with a command-running option, such as
  `remote = :sftp,ssh='…':path`
- **THEN** the system refuses it

#### Scenario: Malformed configuration

- **WHEN** an administrator saves an rclone configuration that has no section or whose first section has no `type`
- **THEN** the system refuses it

#### Scenario: Option that runs a command

- **WHEN** an administrator saves a configuration with an option such as `password_command`, `ssh` or
  `bearer_token_command`
- **THEN** the system refuses it and names the option

### Requirement: Destination test

The system SHALL test a destination on request by writing a small probe file, reading it back and deleting it, and
SHALL report the failure reason.

#### Scenario: Writable destination

- **WHEN** an operator tests a destination with valid settings
- **THEN** the system reports success and leaves no probe file behind

#### Scenario: Wrong credentials

- **WHEN** an operator tests a destination with a wrong secret key
- **THEN** the system reports the service's error without the secret in it

### Requirement: Complete files only

The system SHALL write a backup under a temporary name and give it its backup name only after the dump was
verified, and SHALL remove whatever a failed, cancelled or interrupted upload left behind.

#### Scenario: Upload interrupted

- **WHEN** the connection to the destination drops during an upload
- **THEN** the database is marked failed with the destination's error and no file exists under the backup's name

#### Scenario: Transient error

- **WHEN** a part of an upload fails with a transient error
- **THEN** that part is sent again and the backup completes

#### Scenario: Dump rejected after bytes were sent

- **WHEN** a dump fails its verification after part of it reached the destination
- **THEN** the upload is abandoned and no file exists under the backup's name

#### Scenario: Uploader outlives the worker

- **WHEN** an uploader of a dead worker finishes its truncated upload while or after the run's retry uploads the
  same database
- **THEN** the backup name holds the retry's complete dump, because every attempt has its own temporary name

#### Scenario: Publish of a dead attempt lands late

- **WHEN** the publishing step of an attempt completes at the destination after its worker died and the retry
  already stored the database
- **THEN** the catalogued file is untouched and still matches its checksum, because the retry has its own name

#### Scenario: Worker killed during an upload

- **WHEN** the worker process dies while a dump is being uploaded
- **THEN** no file appears under the backup's name, whatever the upload tool does with the bytes it already has

#### Scenario: Run cancelled just before publishing

- **WHEN** a run is cancelled after a dump was uploaded and before it is given its name
- **THEN** the upload is discarded

#### Scenario: Leftovers

- **WHEN** a run ends with a database that was not stored
- **THEN** the temporary and final files of that database are removed from the destination

### Requirement: Backup catalog

The system SHALL keep a catalog of stored backups with the server, database, job, run, destination, path, size,
checksum, retention class (daily, monthly or yearly) and creation time, searchable by server, database and job.

#### Scenario: Backups of one database

- **WHEN** an operator filters the catalog by server and database
- **THEN** the backups of that database are listed newest first with their size

### Requirement: Download a backup

The system SHALL let a user whose role allows downloads (administrator or operator) download a stored backup
through the console, streamed from its destination.

#### Scenario: Download

- **WHEN** an operator downloads a backup
- **THEN** the browser receives the file under its original name

#### Scenario: File missing in storage

- **WHEN** a user downloads a backup whose file no longer exists in the destination
- **THEN** the system answers with a not-found error

#### Scenario: Large file

- **WHEN** a user downloads a backup of many gigabytes
- **THEN** it is streamed from the destination without being copied to the platform's disk first

### Requirement: Delete a backup

The system SHALL delete a stored backup on request, removing the file from its destination and marking it deleted
in the catalog.

#### Scenario: Manual delete

- **WHEN** an administrator deletes a backup
- **THEN** the file is removed from the destination and the catalog shows it as deleted

#### Scenario: Destination unreachable

- **WHEN** the file cannot be removed
- **THEN** the catalog entry stays as stored and the error is shown

### Requirement: Deleting a destination in use

The system SHALL refuse to delete a destination that a job refers to or that still holds backups in the catalog.

#### Scenario: Destination used by a job

- **WHEN** an administrator deletes a destination that a job uses
- **THEN** the system refuses and names the jobs

### Requirement: Editing a destination that holds backups

The system SHALL refuse to change where a destination points — its kind, endpoint, bucket, prefix, directory or
rclone remote and path — while the catalog has stored backups in it or a run that writes to it is queued or running; its name and
credentials stay editable.

#### Scenario: Bucket changed with backups stored

- **WHEN** an administrator changes the bucket of a destination that holds stored backups
- **THEN** the system refuses and says how many backups it holds

#### Scenario: Edit during a run

- **WHEN** an administrator changes the directory of a destination while a run is writing to it
- **THEN** the system refuses

#### Scenario: Rotated credentials

- **WHEN** an administrator replaces the secret key of a destination that holds stored backups
- **THEN** the change is saved and the existing backups stay downloadable
