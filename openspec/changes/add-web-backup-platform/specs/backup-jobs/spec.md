## Purpose

Defines backup jobs — which databases of a server are backed up, when, to where and for how long — and how their
runs are queued, executed, reported and cleaned up.

## ADDED Requirements

### Requirement: Job definition

The system SHALL keep jobs with a unique name, one server, one storage destination, a database scope, an optional
schedule, a retention policy, an enabled flag and a notification setting.

#### Scenario: Create a job

- **WHEN** an administrator saves a job with a name, a server, a storage and a scope
- **THEN** the job is listed with its server, schedule and the result of its last run

#### Scenario: Missing server or storage

- **WHEN** an administrator saves a job without a server or without a storage
- **THEN** the system refuses it and tells which field is missing

### Requirement: Whole-server scope

The system SHALL back up, for a job with the scope "all databases", every database the server lists when the run
starts, except the system databases and the databases in the job's exclude list.

#### Scenario: Database created after the job

- **WHEN** a database is created on the server after the job was saved
- **THEN** the next run backs it up without any change to the job

#### Scenario: Excluded database

- **WHEN** a job with the scope "all databases" excludes `mysql`
- **THEN** a run backs up every listed database except `mysql`

### Requirement: Selected-databases scope

The system SHALL back up, for a job with the scope "selected databases", exactly the databases chosen for the job,
and SHALL offer the server's live database list for choosing them.

#### Scenario: Selection

- **WHEN** a job selects `shop` and `crm`
- **THEN** a run backs up only those two databases

#### Scenario: Empty selection

- **WHEN** an administrator saves a job with the scope "selected databases" and no database
- **THEN** the system refuses it

#### Scenario: Selected database no longer exists

- **WHEN** a selected database is missing from the server at run time
- **THEN** that database is recorded as failed and the other databases are still backed up

### Requirement: Schedule

The system SHALL run an enabled job automatically according to its five-field cron expression, evaluated in the
configured time zone, and SHALL reject an invalid expression when the job is saved.

#### Scenario: Scheduled run

- **WHEN** the time matches the cron expression of an enabled job
- **THEN** a run of that job is queued with the trigger "schedule"

#### Scenario: Disabled job

- **WHEN** a job is disabled
- **THEN** its schedule queues no run, and a manual run is still possible

#### Scenario: Schedule changed

- **WHEN** an administrator changes the schedule of a job
- **THEN** the new schedule takes effect within one minute without restarting anything

#### Scenario: Trigger of a job changed meanwhile

- **WHEN** a scheduled trigger was queued and the job is disabled, deleted or given another schedule before a
  worker takes it
- **THEN** no run is created

#### Scenario: Invalid cron expression

- **WHEN** an administrator saves a job with a malformed cron expression
- **THEN** the system refuses it

### Requirement: Manual run

The system SHALL queue a run of a job on request and return immediately with the run's identifier.

#### Scenario: Run now

- **WHEN** an operator starts a job manually
- **THEN** a run is queued with the trigger "manual" and its status can be followed

### Requirement: Queued execution

The system SHALL execute runs as background tasks taken from a queue by a worker, independent of the web process,
with a configurable number of runs in parallel.

#### Scenario: Web process restarted during a run

- **WHEN** the web process restarts while a run is in progress
- **THEN** the run continues and its result is recorded

#### Scenario: Worker stopped

- **WHEN** no worker is running
- **THEN** a started run stays queued and is executed when a worker comes back

### Requirement: No overlapping runs of a job

The system SHALL never have two runs of the same job queued or running at the same time.

#### Scenario: Manual start while running

- **WHEN** an operator starts a job that already has a queued or running run
- **THEN** the system refuses with a conflict and queues nothing

#### Scenario: Schedule fires while running

- **WHEN** the schedule of a job fires while its previous run is still running
- **THEN** no second run is queued, the skip is logged, and the skipped occurrence is not run later

#### Scenario: Two starts at the same instant

- **WHEN** two requests start the same job at the same instant
- **THEN** exactly one run is created

### Requirement: Run status

The system SHALL give every run one status — queued, running, success, partial, failed or cancelled — derived from
the results of its databases.

#### Scenario: Every database succeeded

- **WHEN** all databases of a run are stored
- **THEN** the run ends as success

#### Scenario: Some databases failed

- **WHEN** at least one database is stored and at least one fails
- **THEN** the run ends as partial

#### Scenario: Nothing stored

- **WHEN** no database is stored, or the database listing fails
- **THEN** the run ends as failed with the reason

#### Scenario: One failure does not stop the run

- **WHEN** a database fails in the middle of a run
- **THEN** the remaining databases are still backed up

### Requirement: Run history and log

The system SHALL keep the history of runs with their trigger, start and end time, counts of stored and failed
databases, total size and a timestamped log, and SHALL show a run's progress while it is running.

#### Scenario: Following a run

- **WHEN** an operator opens a running run
- **THEN** the per-database results and the log are updated without reloading the page

#### Scenario: History filter

- **WHEN** an operator filters the history by job or by status
- **THEN** only the matching runs are listed, newest first

### Requirement: Cancel a run

The system SHALL cancel a queued or running run on request.

#### Scenario: Cancel a queued run

- **WHEN** an operator cancels a run that has not started
- **THEN** the run ends as cancelled and never executes

#### Scenario: Cancel a running run

- **WHEN** an operator cancels a running run
- **THEN** the current dump stops, databases already stored keep their files, and the run ends as cancelled

### Requirement: Interrupted runs are resolved

The system SHALL resume a run interrupted by a worker crash or stop from its first unfinished database, and SHALL
end as failed, within minutes and without a restart, any run left queued or running with no task that will ever
execute it.

#### Scenario: Worker killed during a run

- **WHEN** the worker is killed while a run is in progress and then starts again
- **THEN** the run finishes, without dumping again the databases it had already stored

#### Scenario: Run that can no longer execute

- **WHEN** a run is marked queued or running and its task is gone or has used all its attempts
- **THEN** the run is marked failed as interrupted, and its job can run again

#### Scenario: Run that exceeds the time limit

- **WHEN** a run lasts longer than the configured limit
- **THEN** the current dump stops and the run ends as failed with the reason "timed out"

### Requirement: Retention policy

The system SHALL keep, for each database of a job, the backups of the last N days (daily), the first backup of each
month for M months (monthly) and the first backup of each year for Y years (yearly), and SHALL delete the others
after a run. N equal to zero keeps every backup; M or Y equal to zero keeps no monthly or yearly backup beyond the
daily period.

#### Scenario: Daily period

- **WHEN** a job keeps 7 days and a database has a backup 8 days old that is not a monthly or yearly one
- **THEN** that backup is deleted from storage and marked deleted in the catalog

#### Scenario: Monthly backup kept

- **WHEN** a job keeps 7 days and 12 months, and a backup 40 days old is the first of its month for that database
- **THEN** it is kept and shown as a monthly backup

#### Scenario: Yearly backup kept

- **WHEN** a job keeps 3 years and a backup 400 days old is the first of its year for that database
- **THEN** it is kept and shown as a yearly backup

#### Scenario: Keep everything

- **WHEN** the daily period of a job is zero
- **THEN** no backup of that job is ever deleted by retention

#### Scenario: Backups of other jobs

- **WHEN** retention runs for one job
- **THEN** backups created by other jobs are untouched, even in the same destination

#### Scenario: Job pointed at another server

- **WHEN** a job is changed to another server that has databases with the same names
- **THEN** its runs never delete the backups taken from the previous server

#### Scenario: PostgreSQL globals

- **WHEN** retention keeps a database backup of a run as monthly or yearly
- **THEN** the globals stored by that same run are kept with it, and are deleted only when no database backup of
  that run remains

### Requirement: Retention never removes the only good backups

The system SHALL delete old backups of a database only after that database was stored successfully in the same
run, and SHALL delete nothing at all when the run was cancelled, stored no database, or had a failed database
marked critical.

#### Scenario: Database failing for days

- **WHEN** a database fails in a run where other databases succeed
- **THEN** the old backups of the failing database are kept, however old, and those of the stored databases are
  cleaned

#### Scenario: Failed run keeps old backups

- **WHEN** a run stores no database
- **THEN** no backup is deleted and the log says the cleanup was skipped

#### Scenario: Critical database failed

- **WHEN** a database marked critical fails in a run where other databases succeed
- **THEN** no backup of any database is deleted and the log names the critical database

#### Scenario: Cancelled run

- **WHEN** a run is cancelled after storing some databases
- **THEN** no backup is deleted

#### Scenario: File cannot be deleted

- **WHEN** an old backup cannot be removed from its destination
- **THEN** it stays in the catalog as stored, the error is logged, and the next run tries again

### Requirement: E-mail notification

The system SHALL send an e-mail with the run's summary and log to the job's recipients when the run ends, according
to the job's setting: never, on failure only, or always.

#### Scenario: Failure-only job that succeeds

- **WHEN** a run of a job set to notify on failure ends as success
- **THEN** no e-mail is sent

#### Scenario: Partial run

- **WHEN** a run of a job set to notify on failure ends as partial or failed
- **THEN** an e-mail goes to the job's recipients with the failed databases and their errors

#### Scenario: Mail server unavailable

- **WHEN** the e-mail cannot be delivered
- **THEN** the run's status is unchanged, the delivery is retried, and the failure is logged

### Requirement: Deleting a job

The system SHALL delete a job on request only when it has no queued or running run, keeping its stored backups and
its history.

#### Scenario: Job with a running run

- **WHEN** an administrator deletes a job that has a running run
- **THEN** the system refuses

#### Scenario: Job deleted

- **WHEN** an administrator deletes an idle job
- **THEN** the job no longer runs, and its past runs and backups remain listed
