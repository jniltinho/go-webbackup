## Purpose

Keeps the list of database servers the platform backs up, how each one is reached and with which credentials, and
lets an administrator or operator check the access and see the databases before creating a job.

## ADDED Requirements

### Requirement: Registered servers

The system SHALL keep database servers with a unique name made of letters, digits, dot, dash and underscore, an
engine (MySQL/MariaDB or PostgreSQL), the database host, port, user and password, a TLS setting and an access
mode.

#### Scenario: Create a server

- **WHEN** an administrator saves a server with a name, engine, host, port and database user
- **THEN** the server appears in the list with its engine and access mode

#### Scenario: Duplicate name

- **WHEN** an administrator saves a server with a name already in use
- **THEN** the system refuses it and tells which field is in conflict

#### Scenario: Name with other characters

- **WHEN** an administrator saves a server named `db 01/prod`
- **THEN** the system refuses it

#### Scenario: Default port

- **WHEN** an administrator picks an engine and leaves the port empty
- **THEN** the server is saved with 3306 for MySQL/MariaDB or 5432 for PostgreSQL

### Requirement: Direct access mode

The system SHALL reach a server in direct mode by connecting from the platform to the database host and port.

#### Scenario: Direct server

- **WHEN** a backup runs for a server in direct mode
- **THEN** the dump is produced by the platform's own client tools connected to the database port

### Requirement: SSH access mode

The system SHALL reach a server in SSH mode by opening an SSH session to a host and running the database client
tools installed there, where the database host and port are resolved from that host.

#### Scenario: SSH server with a database bound to loopback

- **WHEN** a backup runs for an SSH-mode server whose database host is `127.0.0.1`
- **THEN** the dump is produced on the SSH host and streamed back through the SSH session

#### Scenario: Client tool missing on the SSH host

- **WHEN** the dump tool for the server's engine is not installed on the SSH host
- **THEN** the operation fails with a message naming the missing tool

### Requirement: SSH authentication by key or by password

The system SHALL authenticate an SSH session with either a private key (optionally protected by a passphrase) or
a login and password, as configured for the server.

#### Scenario: Private key

- **WHEN** a server is configured with an SSH user and a private key
- **THEN** the session is authenticated with that key

#### Scenario: Login and password

- **WHEN** a server is configured with an SSH user and password
- **THEN** the session is authenticated with that password

#### Scenario: Invalid private key

- **WHEN** an administrator saves a private key that cannot be parsed, or whose passphrase is wrong
- **THEN** the system refuses the server and says the key is invalid

### Requirement: SSH host key verification

The system SHALL record the SSH host key when an administrator tests a server that has none recorded, SHALL show
its fingerprint, and SHALL refuse every other SSH session to a server whose key is not recorded or differs from the
recorded one, before any credential is sent.

#### Scenario: First test

- **WHEN** an administrator tests an SSH server that has no recorded host key
- **THEN** the key the host presents is recorded and its fingerprint is shown for comparison

#### Scenario: Backup before any test

- **WHEN** a run starts for an SSH server that has no recorded host key
- **THEN** the run fails asking for the server to be tested first

#### Scenario: Host key changed

- **WHEN** an SSH session meets a host key different from the recorded one
- **THEN** the operation fails with a host-key-mismatch error and no credential is sent

#### Scenario: SSH host or port edited

- **WHEN** an administrator changes the SSH host or port of a server
- **THEN** the recorded host key is cleared and the server must be tested again

#### Scenario: Accepting a new key

- **WHEN** an administrator resets the recorded host key and tests the server again
- **THEN** the new key is recorded and later sessions succeed

#### Scenario: Link goes silent

- **WHEN** an SSH host stops answering during a session
- **THEN** the session fails within a bounded time instead of waiting for the run's time limit

### Requirement: Connection test

The system SHALL test a server on request by reaching it through its access mode and running a trivial query with
its credentials, and SHALL report the server version or the failure reason.

#### Scenario: Successful test

- **WHEN** an operator tests a reachable server with valid credentials
- **THEN** the system reports success with the database server version

#### Scenario: Wrong database password

- **WHEN** an operator tests a server with a wrong database password
- **THEN** the system reports the database's access-denied message without the password in it

#### Scenario: Unreachable host

- **WHEN** the host does not answer within the timeout
- **THEN** the system reports a timeout instead of hanging

### Requirement: Database listing

The system SHALL list the databases of a server on request, leaving out the engine's system databases.

#### Scenario: MySQL or MariaDB listing

- **WHEN** an operator lists the databases of a MySQL/MariaDB server
- **THEN** the list omits `information_schema`, `performance_schema`, `sys` and `test`

#### Scenario: PostgreSQL listing

- **WHEN** an operator lists the databases of a PostgreSQL server
- **THEN** the list omits template databases and databases that do not accept connections

#### Scenario: Listing fails

- **WHEN** the listing cannot be obtained
- **THEN** the system reports the reason and returns no partial list

### Requirement: Deleting a server in use

The system SHALL refuse to delete a server that a job refers to.

#### Scenario: Server used by a job

- **WHEN** an administrator deletes a server that has at least one job
- **THEN** the system refuses and names the jobs that use it
