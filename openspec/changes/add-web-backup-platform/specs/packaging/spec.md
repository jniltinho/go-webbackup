## Purpose

Defines how the application is run and shipped: its command line, its configuration and the all-in-one container
image.

## ADDED Requirements

### Requirement: Command line

The system SHALL be a single executable with the commands `serve` (web console and API), `worker` (queue worker and
scheduler), `user` (user management), `healthcheck` and `version`.

#### Scenario: Help

- **WHEN** the executable runs with `--help`
- **THEN** it lists the commands with a one-line description each

#### Scenario: Version

- **WHEN** the executable runs `version`
- **THEN** it prints the version built into the binary

### Requirement: Configuration

The system SHALL read its configuration from a TOML file and from environment variables, the environment taking
precedence, and SHALL start with working defaults when neither is given.

#### Scenario: Environment overrides the file

- **WHEN** the listen address is set both in the file and in the environment
- **THEN** the environment value is used

#### Scenario: Invalid configuration

- **WHEN** the configuration file has an unknown key or an invalid value
- **THEN** the command exits with an error naming the key

### Requirement: Application data in SQLite

The system SHALL keep its own data in a single SQLite file inside the data directory and SHALL create or upgrade
the schema automatically on start.

#### Scenario: First start

- **WHEN** `serve` starts with an empty data directory
- **THEN** the database file is created with the schema and the console is usable

#### Scenario: Web and worker together

- **WHEN** the web process and the worker write to the database at the same time
- **THEN** neither fails with a locked-database error

#### Scenario: Web and worker start together

- **WHEN** the web process and the worker start at the same instant on an empty data directory
- **THEN** the schema and the secret key are created once and both processes start

### Requirement: Secret key

The system SHALL take the key that encrypts secrets from a key file, generating it with owner-only permissions on
first start, and SHALL refuse to start when the database holds secrets and the key is missing or different.

#### Scenario: First start

- **WHEN** no key file exists and the database holds no secret
- **THEN** a key file is created readable by its owner only

#### Scenario: Key lost

- **WHEN** the database holds secrets and the key file is missing
- **THEN** the command exits with an error instead of generating a new key

### Requirement: All-in-one container image

The system SHALL be shipped as a container image that runs Redis, the web console and the worker under a process
supervisor, with the MySQL/MariaDB and PostgreSQL client tools and rclone installed, running as a non-root user.

#### Scenario: One command start

- **WHEN** the image is started with a volume on `/data` and its port published
- **THEN** the console answers on that port and a queued run is executed, with no other container

#### Scenario: A process dies

- **WHEN** the worker process exits unexpectedly
- **THEN** the supervisor starts it again

#### Scenario: Redis not exposed

- **WHEN** the container is running
- **THEN** Redis accepts connections from inside the container only

#### Scenario: Data survives the container

- **WHEN** the container is removed and started again on the same volume
- **THEN** users, servers, jobs, history and the secret key are intact

### Requirement: Health check

The system SHALL report itself healthy only when the web console answers, the database is readable, Redis is
reachable and a worker is connected to the queue.

#### Scenario: Worker down

- **WHEN** no worker is connected
- **THEN** the health check fails and names the worker as the cause

#### Scenario: Container health

- **WHEN** the container is inspected after start-up
- **THEN** its health status is healthy

### Requirement: Graceful stop

The system SHALL stop accepting work on a termination signal, give running dumps a grace period, and leave an
unfinished run to be resumed on the next start.

#### Scenario: Container stop during a run

- **WHEN** the container is stopped while a run is in progress and started again
- **THEN** the run is resumed or resolved, never left as running forever

### Requirement: Reference script is never published

The system's repository SHALL NOT contain the `base/` directory, credentials, the configuration file, databases or
keys.

#### Scenario: Repository content

- **WHEN** the tracked files of the repository are listed before the first push
- **THEN** none is under `base/` and none is a configuration file with secrets, a database or a key

#### Scenario: Image build context

- **WHEN** the container image is built
- **THEN** `base/`, local configuration, databases and keys are excluded from the build context

### Requirement: HTTPS for the console

The system SHALL serve the console and API in one of three configured modes: plain HTTP, HTTPS with a self-signed
certificate it generates and keeps, or HTTPS with a certificate and key supplied by the operator.

#### Scenario: Plain HTTP

- **WHEN** the mode is off
- **THEN** the console answers over HTTP, for use on a trusted network or behind a reverse proxy

#### Scenario: Self-signed certificate

- **WHEN** the mode is self-signed and no certificate exists yet
- **THEN** a certificate and key are generated for the configured names, stored readable by the service account
  only, and reused on every later start

#### Scenario: Supplied certificate

- **WHEN** the mode is a supplied certificate
- **THEN** the console answers over HTTPS with that certificate, and the start fails with a clear error when the
  certificate or key cannot be read or do not match

#### Scenario: Cookie over HTTPS

- **WHEN** the console serves HTTPS in either mode
- **THEN** the session cookie is marked secure

#### Scenario: Health check with a self-signed certificate

- **WHEN** the container serves HTTPS with its self-signed certificate
- **THEN** its own health check still reports healthy
