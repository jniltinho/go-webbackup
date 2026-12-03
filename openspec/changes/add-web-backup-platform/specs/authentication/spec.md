## Purpose

Controls who may use the console and its API, and guarantees that stored credentials are never readable again
through the application.

## ADDED Requirements

### Requirement: Sign-in with a local account

The system SHALL require a signed-in session for every API route except sign-in and the health check, and SHALL
authenticate users with a username and password kept as a salted hash.

#### Scenario: Valid credentials

- **WHEN** a user submits a correct username and password
- **THEN** the system starts a session held in an HTTP-only, same-site cookie and returns the user's name and role

#### Scenario: Console behind HTTPS

- **WHEN** the console is configured as served over HTTPS
- **THEN** the session cookie is marked secure

#### Scenario: Disabled user

- **WHEN** a disabled user submits a correct password
- **THEN** the system answers 401 and starts no session

#### Scenario: Invalid credentials

- **WHEN** a user submits a wrong password or an unknown username
- **THEN** the system answers 401 with the same message in both cases and starts no session

#### Scenario: Request without a session

- **WHEN** a request reaches a protected API route without a valid session
- **THEN** the system answers 401 and performs no action

### Requirement: Sign-out and session expiry

The system SHALL end a session on sign-out and SHALL expire a session that has been idle longer than the
configured lifetime.

#### Scenario: Sign-out

- **WHEN** a signed-in user signs out
- **THEN** the session cookie stops being accepted

#### Scenario: Expired session

- **WHEN** a request carries a session that has not been used for longer than the configured lifetime
- **THEN** the system answers 401

### Requirement: Sign-in throttling

The system SHALL slow down repeated failed sign-ins for the same username or client address.

#### Scenario: Repeated failures

- **WHEN** five sign-ins fail for the same username within one minute
- **THEN** further attempts for that username are refused with 429 until the window ends

### Requirement: Protection against cross-site requests

The system SHALL reject state-changing API requests that do not originate from the console itself.

#### Scenario: Cross-site form post

- **WHEN** a state-changing request, sign-in included, arrives without the header the console adds to its own
  requests
- **THEN** the system answers 403 and changes nothing

#### Scenario: Request from another origin

- **WHEN** a state-changing request carries an `Origin` that is not the console's own address
- **THEN** the system answers 403 and changes nothing

#### Scenario: No cross-origin access

- **WHEN** a page of another site asks the browser for permission to call the API with credentials
- **THEN** the API grants none

### Requirement: Roles

The system SHALL give every user exactly one role and SHALL enforce, in the API and whatever the console shows,
this single permission matrix: administrator — everything; operator — read everything except users, settings and
audit, plus run and cancel jobs, test servers and destinations, list databases and download backups; read-only —
the same reads as the operator and nothing else; report — read the dashboard, runs, backup catalog and audit log.

#### Scenario: Every user

- **WHEN** any signed-in user signs out or changes their own password
- **THEN** the role allows it

#### Scenario: Administrator

- **WHEN** an administrator calls any API route
- **THEN** the role allows it

#### Scenario: Operator

- **WHEN** an operator starts or cancels a run, tests a server or a destination, lists databases or downloads a
  backup
- **THEN** the role allows it
- **AND** creating, editing or deleting a server, destination, job, backup, user or setting is refused with 403

#### Scenario: Read-only

- **WHEN** a read-only user reads servers, destinations, jobs, runs, backups or the dashboard
- **THEN** the role allows it
- **AND** every other request except sign-out and own password change is refused with 403

#### Scenario: Report

- **WHEN** a report user reads the dashboard, runs, the backup catalog or the audit log
- **THEN** the role allows it
- **AND** reading servers, destinations, jobs, users or settings, and every other request except sign-out and own
  password change, is refused with 403

#### Scenario: Every route has one rule

- **WHEN** each API route is called as each role
- **THEN** the answer matches the matrix, and no route exists without a rule

#### Scenario: Console follows the role

- **WHEN** a user signs in
- **THEN** the console shows only the pages and actions the role allows

### Requirement: User management in the console

The system SHALL let an administrator create, edit and delete users in the console: username, full name, role,
password and an enabled flag.

#### Scenario: Create a user

- **WHEN** an administrator saves a new user with a username, a role and a password
- **THEN** that user can sign in with that role

#### Scenario: Role changed or user disabled

- **WHEN** an administrator changes a user's role, disables the user or resets the password
- **THEN** the user's open sessions end

#### Scenario: Last administrator

- **WHEN** an administrator tries to delete, disable or demote the last enabled administrator
- **THEN** the system refuses

#### Scenario: Deleting oneself

- **WHEN** an administrator tries to delete their own account
- **THEN** the system refuses

#### Scenario: Duplicate username

- **WHEN** an administrator saves a user with a username already in use
- **THEN** the system refuses it

#### Scenario: Weak password

- **WHEN** a password shorter than the minimum length is submitted
- **THEN** the system refuses it

### Requirement: User management through the CLI

The system SHALL let an operator with shell access create users, set roles, reset passwords and delete users from
the command line, and SHALL create a first administrator when the console starts with no user.

#### Scenario: First start

- **WHEN** the console starts and no user exists
- **THEN** it creates the administrator `admin` with the configured initial password, or with a generated one
  written to a file readable by the service account only, the log naming the file and never the password

#### Scenario: Password reset

- **WHEN** an operator runs the password command for an existing user
- **THEN** the new password takes effect and the user's open sessions end

### Requirement: Own password change

The system SHALL let a signed-in user change their own password after confirming the current one.

#### Scenario: Wrong current password

- **WHEN** a user submits a password change with a wrong current password
- **THEN** the system refuses the change

### Requirement: Secrets are encrypted and write-only

The system SHALL encrypt every stored secret (database passwords, SSH passwords and private keys, storage keys,
rclone configurations, the SMTP password) at rest and SHALL never return a secret in an API response or write it
to a log.

#### Scenario: Reading a record that has a secret

- **WHEN** a client reads a server, storage or settings record
- **THEN** the response carries only a flag telling whether each secret is set

#### Scenario: Saving without retyping the secret

- **WHEN** a client updates a record and sends an empty secret field
- **THEN** the stored secret is kept unchanged

#### Scenario: Secret echoed by a tool

- **WHEN** a database, SSH or storage tool prints a stored secret in an error message
- **THEN** the message is shown, logged and e-mailed with the secret masked

#### Scenario: Database file read on its own

- **WHEN** the application database is opened without the secret key
- **THEN** no stored secret can be read in clear text
