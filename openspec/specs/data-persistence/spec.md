# data-persistence Specification

## Purpose

Describes where the SQLite database lives, how it is prepared at startup, and which stored formats are kept so that databases move between this system and earlier releases without conversion.

## Requirements

### Requirement: Database location
The system SHALL open the SQLite database file named by `DATABASE_URL`, accepting the `file:<path>` form used by earlier releases, and SHALL default to `file:${HOME}/.otp/otp.db` when the variable is absent. The system SHALL create missing parent directories, and SHALL exit with a non-zero status when the database cannot be opened or prepared.

#### Scenario: URL form from earlier releases
- **WHEN** the server starts with `DATABASE_URL=file:/root/.otp/otp.db`
- **THEN** it opens the file `/root/.otp/otp.db`

#### Scenario: Variable absent
- **WHEN** the server starts without `DATABASE_URL` and `HOME` is `/root`
- **THEN** it opens the file `/root/.otp/otp.db`

#### Scenario: Unwritable location
- **WHEN** the database path is in a location the process cannot write to and no database exists there
- **THEN** the process exits with a non-zero status and a message naming the path

### Requirement: First-run initialization
When the database file is absent or contains no application tables, the system SHALL create the `users`, `platforms`, and `user_platforms` tables with the same columns, constraints, and indexes as earlier releases, and SHALL then create a user `admin` with password `admin123` and the platforms `GitHub`, `Google`, `Microsoft`, and `Facebook`, before accepting requests.

#### Scenario: Empty data volume
- **WHEN** the server starts with an empty data directory
- **THEN** the database file is created, and a login as `admin` with `admin123` succeeds and lists four platforms

### Requirement: Existing databases are never reseeded
The system SHALL NOT create the default user or default platforms in a database that already contains the application tables, whatever its current contents.

#### Scenario: Admin was renamed and a default platform deleted
- **WHEN** the server starts on a database in which the `admin` user was renamed and the `Facebook` platform was deleted
- **THEN** no `admin` user and no `Facebook` platform are created

### Requirement: Databases from earlier releases are adopted without conversion
The system SHALL start on a database created by earlier releases without any manual step, SHALL leave its existing tables, columns, indexes, rows, and the earlier release's migration records unchanged at startup, and SHALL serve all of its users, platforms, and bindings.

#### Scenario: In-place upgrade
- **WHEN** the server starts on a database last used by an earlier release
- **THEN** every existing user can sign in, every platform and binding is listed, and the code for each binding equals the code the earlier release produces at the same instant

#### Scenario: Startup leaves existing data untouched
- **WHEN** the server starts on a database from an earlier release and then stops without receiving requests
- **THEN** the rows of `users`, `platforms`, `user_platforms`, and the earlier release's migration table are identical to before

### Requirement: Stored record formats match earlier releases
The system SHALL write `createdAt` and `updatedAt` as integer Unix milliseconds, SHALL set `updatedAt` to the current time on every modification of a record, SHALL write the active flag as integer 0 or 1, and SHALL assign new record ids as unique strings of the same shape as earlier releases: the letter `c` followed by 24 lowercase letters and digits.

#### Scenario: Record created after upgrade
- **WHEN** a platform is created on an upgraded database
- **THEN** its stored `createdAt` and `updatedAt` are integers of the same magnitude as those of older rows, and its id starts with `c` and has 25 characters

#### Scenario: Ordering across old and new records
- **WHEN** bindings created before and after the upgrade are listed
- **THEN** they appear strictly from newest to oldest by creation time

#### Scenario: Timestamp stored as text
- **WHEN** a row carries a `createdAt` stored as text in `YYYY-MM-DD HH:MM:SS` form
- **THEN** the API returns the row with that instant as its `createdAt` instead of failing

### Requirement: Referential integrity is enforced
The system SHALL enforce the foreign keys between bindings, users, and platforms on every database connection, so that deleting a user or platform deletes its bindings and a binding cannot refer to a missing user or platform.

#### Scenario: No orphaned bindings
- **WHEN** a platform that has bindings is deleted
- **THEN** the `user_platforms` table contains no row referring to that platform

### Requirement: Upgraded databases remain usable by the previous release
After this system has read and written a database that was created by an earlier release, the previous release's image SHALL be able to start on that database and serve all of its data, including records created by this system. The system SHALL keep the database in rollback-journal mode as a single file.

#### Scenario: Rollback after use
- **WHEN** an upgraded deployment creates a platform and a binding, changes the password, and is then switched back to the previous release's image with the same configuration
- **THEN** the previous release starts, the user signs in with the changed password, and the new platform and binding are listed and produce correct codes

#### Scenario: No write-ahead log files
- **WHEN** the server has been running and handling writes
- **THEN** the data directory contains no `-wal` or `-shm` companion files after shutdown
