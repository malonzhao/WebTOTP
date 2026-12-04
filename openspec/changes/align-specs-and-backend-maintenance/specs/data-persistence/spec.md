# Spec Delta

## MODIFIED Requirements

### Requirement: Database location
The system SHALL open the SQLite database file named by `DATABASE_URL`, accepting the `file:<path>` form used by v1.1.0, and SHALL default to `file:${HOME}/.otp/otp.db` when the variable is absent. The system SHALL create missing parent directories, and SHALL exit with a non-zero status when the database cannot be opened or prepared.

#### Scenario: URL form from earlier releases
- **WHEN** the server starts with `DATABASE_URL=file:/root/.otp/otp.db`
- **THEN** it opens the file `/root/.otp/otp.db`

#### Scenario: Variable absent
- **WHEN** the server starts without `DATABASE_URL` and `HOME` is `/root`
- **THEN** it opens the file `/root/.otp/otp.db`

#### Scenario: Unwritable location
- **WHEN** the database path is in a location the process cannot write to and no database exists there
- **THEN** the process exits with a non-zero status and a message naming the path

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
