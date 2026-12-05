## MODIFIED Requirements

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
