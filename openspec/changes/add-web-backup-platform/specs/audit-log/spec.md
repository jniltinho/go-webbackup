## Purpose

Keeps, in the application's own database, a trail of every action taken in the platform and a log of what the
system did by itself, so that any change, access or failure can be traced afterwards.

## ADDED Requirements

### Requirement: Audit of every action

The system SHALL record in its database every sign-in, failed sign-in, sign-out, state-changing request, connection
or destination test, backup download and refused request, with the time, the user, their role, the client address,
the action, the record it concerned and the result.

#### Scenario: Record changed

- **WHEN** a user creates, edits or deletes a server, destination, job, backup, user or setting
- **THEN** an audit entry names the user, the action, the record and the result

#### Scenario: Refused request

- **WHEN** a request is refused for lack of permission
- **THEN** an audit entry records the user, the action and the result "denied"

#### Scenario: Failed sign-in

- **WHEN** a sign-in fails
- **THEN** an audit entry records the username that was tried and the client address

#### Scenario: Backup downloaded

- **WHEN** a user downloads a backup
- **THEN** an audit entry names the user and the backup file

#### Scenario: Change made from the command line

- **WHEN** a user is created, changed or deleted with the CLI
- **THEN** an audit entry records the action with the operating-system account as the actor

#### Scenario: Action that fails

- **WHEN** a state-changing request ends in an error
- **THEN** an audit entry records the action with the result "error" and the reason

### Requirement: System log

The system SHALL record in its database what it does without a user: scheduled runs started or skipped, runs
finished with their status, retention deletions, interrupted runs resolved, notification failures and start-up of
the web process and the worker.

#### Scenario: Scheduled run

- **WHEN** the schedule queues a run
- **THEN** a system entry names the job and the run

#### Scenario: Retention

- **WHEN** retention deletes backups
- **THEN** a system entry gives the job and each deleted file

#### Scenario: Background failure

- **WHEN** a background task fails
- **THEN** a system entry with the level "error" gives the reason

### Requirement: No secret in the log

The system SHALL never write a password, key, token or storage secret to an audit or system entry.

#### Scenario: Server saved with a password

- **WHEN** a server is saved with a database password and an SSH key
- **THEN** the audit entry names the server and the changed fields without any secret value

### Requirement: Entries cannot be changed

The system SHALL offer no way to edit or delete individual audit or system entries.

#### Scenario: API

- **WHEN** any user, including an administrator, looks for a way to alter an entry
- **THEN** the API offers only reading

### Requirement: Browsing the log

The system SHALL let administrators and report users browse the audit trail and the system log in the console,
newest first, filtered by period, user, action, result and text, and export the filtered entries as CSV.

#### Scenario: Filter by user

- **WHEN** an administrator filters the audit trail by a username
- **THEN** only that user's entries are listed

#### Scenario: Export

- **WHEN** a user exports the filtered entries
- **THEN** a CSV file with the same entries and columns is downloaded

#### Scenario: Text that looks like a formula

- **WHEN** an exported entry holds a username or message starting with `=`, `+`, `-` or `@`
- **THEN** the CSV cell is written so that a spreadsheet shows it as text and does not evaluate it

#### Scenario: Role without access

- **WHEN** an operator or a read-only user requests the audit trail
- **THEN** the system answers 403

### Requirement: Log retention

The system SHALL delete audit and system entries older than the configured number of days, and SHALL keep them all
when that number is zero.

#### Scenario: Old entries

- **WHEN** the retention is 180 days
- **THEN** entries older than 180 days are removed and newer ones are kept
