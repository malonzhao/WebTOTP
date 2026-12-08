# data-persistence Specification

## Purpose

Describes where the SQLite database lives, how it is prepared at startup, and which stored formats are kept so that databases move between this system and earlier releases without conversion.

## Requirements

### Requirement: Database location
The system SHALL open the SQLite database file named by `DATABASE_URL`, accepting the `file:<path>` form used by v1.1.0, and SHALL default to `file:${HOME}/.WebTOTP/data.db` when the variable is absent. The system SHALL create missing parent directories, and SHALL exit with a non-zero status when the database cannot be opened or prepared.

#### Scenario: URL form from earlier releases
- **WHEN** the server starts with `DATABASE_URL=file:/root/.WebTOTP/data.db`
- **THEN** it opens the file `/root/.WebTOTP/data.db`

#### Scenario: Variable absent
- **WHEN** the server starts without `DATABASE_URL` and `HOME` is `/root`
- **THEN** it opens the file `/root/.WebTOTP/data.db`

#### Scenario: Database only at the earlier default location
- **WHEN** the server starts without `DATABASE_URL`, `${HOME}/.otp/otp.db` exists, and `${HOME}/.WebTOTP/data.db` does not
- **THEN** it creates and initializes `${HOME}/.WebTOTP/data.db`, and `${HOME}/.otp/otp.db` is neither opened nor changed

#### Scenario: Unwritable location
- **WHEN** the database path is in a location the process cannot write to and no database exists there
- **THEN** the process exits with a non-zero status and a message naming the path

### Requirement: First-run initialization
When the database has no application tables, the system SHALL create the `users`, `platforms`, and `user_platforms` tables as v1.1.0 did plus later migrations' columns, then a user `admin` and the platforms `GitHub`, `Google`, `Microsoft`, and `Facebook`, before accepting requests. The `admin` password SHALL be `ADMIN_PASSWORD` when set, otherwise a generated random password of at least 20 characters logged once.

#### Scenario: Empty data volume
- **WHEN** the server starts with an empty data directory and `ADMIN_PASSWORD` set to a value of at least 12 characters
- **THEN** the database file is created, and a login as `admin` with that value succeeds and lists four platforms

#### Scenario: Empty data volume without an administrator password
- **WHEN** the server starts with an empty data directory and no `ADMIN_PASSWORD`
- **THEN** the log contains exactly one entry with a generated password, a login as `admin` with it succeeds, and a login with `admin123` fails

#### Scenario: Administrator password too short
- **WHEN** the server starts with an empty data directory and `ADMIN_PASSWORD` shorter than 12 characters
- **THEN** the process exits with a non-zero status and a message naming `ADMIN_PASSWORD`, and no application tables are created

#### Scenario: Administrator password on an initialized database
- **WHEN** the server starts on a database that already has application tables and `ADMIN_PASSWORD` is set
- **THEN** no stored password changes, and the log notes that `ADMIN_PASSWORD` was ignored

### Requirement: Existing databases are never reseeded
The system SHALL NOT create the default user or default platforms in a database that already contains the application tables, whatever its current contents.

#### Scenario: Admin was renamed and a default platform deleted
- **WHEN** the server starts on a database in which the `admin` user was renamed and the `Facebook` platform was deleted
- **THEN** no `admin` user and no `Facebook` platform are created

### Requirement: Databases from earlier releases are adopted without conversion
The system SHALL start on a database created by v1.1.0 or v1.2.0 without any manual step, SHALL keep its existing tables, indexes, rows, and v1.1.0's `_prisma_migrations` records, and SHALL serve all of its users, platforms, and bindings. At startup the system SHALL only add columns with defaults and clear stored refresh tokens, so that every user signs in again once.

#### Scenario: In-place upgrade
- **WHEN** the server starts on a database last used by v1.1.0 or v1.2.0
- **THEN** every existing user can sign in with their existing password, every platform and binding is listed, and the code for each binding equals the code that release produces at the same instant

#### Scenario: Startup leaves existing data untouched
- **WHEN** the server starts on a database from v1.2.0 and then stops without receiving requests
- **THEN** every user's stored refresh token is empty, and apart from that and the added columns the rows of `users`, `platforms`, `user_platforms`, and `_prisma_migrations` are identical to before

### Requirement: Stored record formats match earlier releases
The system SHALL write `createdAt` and `updatedAt` as integer Unix milliseconds, SHALL set `updatedAt` on every modification of a record, SHALL write the active flag as integer 0 or 1, and SHALL assign new ids of v1.1.0's shape: `c` followed by 24 lowercase letters and digits. Lists SHALL order by the instant of `createdAt` whatever its storage type; bindings with equal instants SHALL list the most recently inserted first.

#### Scenario: Record created after upgrade
- **WHEN** a platform is created on an upgraded database
- **THEN** its stored `createdAt` and `updatedAt` are integers of the same magnitude as those of older rows, and its id starts with `c` and has 25 characters

#### Scenario: Ordering across old and new records
- **WHEN** a user's bindings include rows with integer `createdAt` values and a row whose `createdAt` is stored as text for an earlier instant, and the user lists them
- **THEN** they appear strictly from newest to oldest by that instant, with the text row in its chronological position

#### Scenario: Timestamp stored as text
- **WHEN** a row carries a `createdAt` stored as text in `YYYY-MM-DD HH:MM:SS` form
- **THEN** the API returns the row with that instant as its `createdAt` instead of failing

#### Scenario: Bindings created in the same millisecond
- **WHEN** two bindings of one user have the same `createdAt`
- **THEN** the one inserted later is listed first

### Requirement: Referential integrity is enforced
The system SHALL enforce the foreign keys between bindings, users, and platforms on every database connection, so that a binding cannot refer to a missing user or platform. Deleting a user SHALL delete the user's bindings. A platform that bindings refer to SHALL NOT be deleted through the system, as described in platform-catalog; the schema keeps its cascade rule for earlier releases.

#### Scenario: No orphaned bindings
- **WHEN** a client asks to delete a platform that has bindings
- **THEN** the platform and its bindings remain, and the `user_platforms` table contains no row referring to a missing platform

### Requirement: Upgraded databases remain usable by the previous release
After this system has read and written a database, the previously published release (v1.2.0) SHALL be able to start on that database and serve all of its data, including records created by this system. The system SHALL keep the database in rollback-journal mode as a single file.

#### Scenario: Rollback after use
- **WHEN** an upgraded deployment creates a platform and a binding, changes the password, and is then switched back to the v1.2.0 image with the same configuration
- **THEN** v1.2.0 starts, the user signs in with the changed password, and the new platform and binding are listed and produce correct codes

#### Scenario: No write-ahead log files
- **WHEN** the server has been running and handling writes
- **THEN** the data directory contains no `-wal` or `-shm` companion files after shutdown

### Requirement: Database files are private to the server
The system SHALL create the database's parent directory with mode `0700` and the database file with mode `0600`. When an existing database file owned by the server's user grants access to group or others, the system SHALL remove that access at startup, and SHALL log a warning when it cannot.

#### Scenario: New data directory
- **WHEN** the server starts with a database path whose directory does not exist
- **THEN** the directory is created with mode `0700` and the database file with mode `0600`

#### Scenario: Existing world-readable database
- **WHEN** the server starts on an existing database file with mode `0644` owned by the server's user
- **THEN** the file's mode is `0600` after startup

### Requirement: Secondary password storage
The system SHALL store a user's secondary password only as a bcrypt hash with cost 12 in a nullable `secondaryPassword` column of `users`, NULL when none is set. At startup it SHALL add that column to a database that lacks it without changing any other value, including stored refresh tokens. Setting, changing, or clearing a secondary password SHALL set the user's `updatedAt`.

#### Scenario: Upgrade from the previous version
- **WHEN** the server starts on a database last used by the previous version of this system and stops without receiving requests
- **THEN** `users` has a `secondaryPassword` column that is NULL for every user, every other value of `users` is unchanged, and existing sessions stay valid

#### Scenario: Stored value is not the plaintext
- **WHEN** a user sets the secondary password `Second-123`
- **THEN** the stored `secondaryPassword` is a bcrypt hash of cost 12 and does not contain `Second-123`

#### Scenario: Rollback after setting a secondary password
- **WHEN** an upgraded deployment sets a secondary password and is then switched back to the v1.2.0 image with the same configuration
- **THEN** v1.2.0 starts, the user signs in with the sign-in password, and all platforms and bindings are listed with correct codes
