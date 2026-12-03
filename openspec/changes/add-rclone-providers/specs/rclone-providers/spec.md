## Purpose

Lets an administrator store backups in any storage provider the installed rclone supports by filling a form
instead of writing an rclone configuration, without weakening how secrets are kept or how a backup is written.

## ADDED Requirements

### Requirement: Provider catalog

The system SHALL offer, for an rclone destination, the list of storage providers reported by the rclone binary
installed with the platform, each with its options. The catalog SHALL leave out providers that wrap another
remote, the local-disk, in-memory and S3 providers, hidden providers and options, and every option that makes
rclone run a program. Only administrators SHALL be able to read the catalog.

#### Scenario: Catalog follows the binary

- **WHEN** an administrator asks for the provider catalog
- **THEN** the system returns the providers and options the installed rclone reports, without the excluded ones

#### Scenario: Option that runs a program

- **WHEN** a provider has an option whose name the configuration validator refuses (such as `ssh` or one
  containing `command`)
- **THEN** that option is not in the catalog and is refused if sent

#### Scenario: Section name that carries options

- **WHEN** a configuration has a section whose name is not a plain remote name (such as one beginning with `:`
  and holding `ssh=…`)
- **THEN** the system refuses the configuration

#### Scenario: Not an administrator

- **WHEN** an operator, read-only or report user asks for the provider catalog
- **THEN** the system denies it and records the denial

#### Scenario: rclone is not installed

- **WHEN** the catalog cannot be read from the binary
- **THEN** the system answers with an error saying so, and destinations of the other kinds can still be created

### Requirement: Destination from a provider form

The system SHALL create and edit an rclone destination from a provider name, a set of option values and a path
inside the remote, building the rclone configuration itself. The hand-written configuration SHALL remain
available as a custom configuration.

#### Scenario: New SFTP destination

- **WHEN** an administrator picks the provider SFTP, gives host, user and password and a path, and saves
- **THEN** the destination is stored and its test writes, reads back and deletes a probe file on that server

#### Scenario: Unknown provider or option

- **WHEN** a save names a provider that is not in the catalog, or an option that provider does not have
- **THEN** the system refuses it and names the field

#### Scenario: Required option missing

- **WHEN** a save leaves a required option of the provider without a value and none is stored for it
- **THEN** the system refuses it and names that option

#### Scenario: Value outside an exclusive list

- **WHEN** an option that accepts only listed values is given another value
- **THEN** the system refuses it and names that option

#### Scenario: Line break in a value

- **WHEN** an option value contains a line break
- **THEN** the system refuses it

#### Scenario: Custom configuration unchanged

- **WHEN** an administrator picks *Custom configuration* and pastes a section of `rclone.conf`
- **THEN** the destination behaves as an rclone destination did before this change

#### Scenario: Provider that cannot receive a stream

- **WHEN** a destination is saved for a provider that cannot receive a stream or cannot move or copy on the
  server side, and it is tested or used by a run
- **THEN** the test or the run fails with the reason, and nothing is staged on the platform's disk

### Requirement: Secrets of a provider destination

The system SHALL store a provider destination's configuration encrypted, SHALL obscure password options itself
without the clear text leaving its own process, and SHALL never return the value of a secret option.
An edit that leaves a secret option empty SHALL keep its stored value.

#### Scenario: Reading a destination back

- **WHEN** an administrator opens a provider destination for editing
- **THEN** the form shows the provider, the non-secret option values and which secret options have a stored
  value, and no secret value

#### Scenario: Empty secret keeps the stored one

- **WHEN** an administrator changes the host of an SFTP destination that holds no backups and leaves the
  password empty
- **THEN** the destination keeps its password and uses the new host

#### Scenario: Password obscured by the platform

- **WHEN** a password option is saved
- **THEN** the stored configuration holds it in rclone's obscured form, which the rclone binary reads back as the
  same password, and no rclone process was started to make it

#### Scenario: Secret in an error from rclone

- **WHEN** rclone's error text contains the stored value of a secret option, the clear text of a password
  option, or the access or refresh token of the configuration as rclone last rewrote it
- **THEN** the message shown, logged and audited has that value replaced

#### Scenario: Short secret

- **WHEN** rclone's error text contains a secret of one to three characters
- **THEN** it is replaced like any other

#### Scenario: Catalog unavailable during an operation

- **WHEN** the catalog cannot be read while a provider destination is used
- **THEN** every stored option value of that destination is replaced in rclone's error text

#### Scenario: Token replaced during the operation

- **WHEN** rclone's error text contains a token it replaced earlier in the same operation, or a credential of a
  remote that a custom configuration wraps
- **THEN** the message shown, logged and audited has that value replaced

#### Scenario: Value that rclone would read as quoted

- **WHEN** an option value other than a password begins with a double quote or a backtick
- **THEN** the system refuses it and names that option

#### Scenario: Option the installed rclone no longer describes

- **WHEN** a stored destination has an option that is not in the catalog
- **THEN** the option is kept through an edit, named among the secret options and never returned

#### Scenario: Provider changed

- **WHEN** an administrator changes the provider of a destination that holds no backups
- **THEN** no option or secret of the previous provider is kept

### Requirement: Where a provider destination points

The system SHALL refuse a change of provider, of path or of any option that is not secret on a destination that
holds stored backups or that a run is writing to, and SHALL allow its secret options to change.

#### Scenario: Provider changed with backups stored

- **WHEN** an administrator changes the provider of a destination that holds stored backups
- **THEN** the system refuses it

#### Scenario: Host changed with backups stored

- **WHEN** an administrator changes the host, or any other option that is not secret, of a destination that
  holds stored backups
- **THEN** the system refuses it

#### Scenario: Option changed while a run writes

- **WHEN** an administrator changes an option that is not secret while a run is writing to the destination
- **THEN** the system refuses it

#### Scenario: Two edits at once

- **WHEN** an edit read the destination, another edit then moved it and a backup was stored at the new place,
  and the first edit is written
- **THEN** the first edit is judged against the destination as it is now, and refused if it would move it

#### Scenario: Credentials rotated with backups stored

- **WHEN** an administrator gives a new password for a destination that holds stored backups
- **THEN** the system saves it

### Requirement: OAuth providers

The system SHALL accept, for a provider that authenticates with OAuth, the token produced by `rclone authorize`
and SHALL keep the configuration rclone rewrites when it refreshes that token, for provider destinations and
custom configurations alike.

#### Scenario: Token pasted

- **WHEN** an administrator picks an OAuth provider and pastes the token printed by `rclone authorize`
- **THEN** the destination is stored with that token as a secret option

#### Scenario: Token refreshed during an operation

- **WHEN** rclone rewrites its configuration during a backup, a test, a download or a deletion
- **THEN** the destination stores the rewritten configuration, and the next file of the same run starts from it

#### Scenario: Destination edited meanwhile

- **WHEN** an administrator saved the destination after the operation started and rclone then rewrites its
  configuration
- **THEN** the administrator's version is kept

#### Scenario: Token refreshed while the destination is being edited

- **WHEN** rclone stores a refreshed token after an edit read the destination and before that edit is written,
  and the edit left the token empty
- **THEN** the destination ends with the refreshed token and the edit's other changes

#### Scenario: Rewritten configuration cannot be stored

- **WHEN** storing the rewritten configuration fails
- **THEN** the backup is not failed by it and the system log records the failure
