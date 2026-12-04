# Spec Delta

## MODIFIED Requirements

### Requirement: Container interface is unchanged
The published container image SHALL start with only `ENCRYPTION_KEY`, `JWT_SECRET`, and `JWT_REFRESH_SECRET` set (and optionally `ADMIN_PASSWORD`), SHALL listen on port 8080, and SHALL keep its database at `/root/.otp/otp.db`, so that `docker run` commands that mount a directory at `/root/.otp` keep working without edits.

#### Scenario: Existing Compose file
- **WHEN** a user changes only the image tag in a Compose file written for v1.2.0, which bind-mounts a directory with root-owned files at `/root/.otp`, and restarts the service
- **THEN** the web app loads on the mapped port 8080 and the user can sign in with their existing account

### Requirement: Weak or published secrets block a new installation
The system SHALL treat as weak an `ENCRYPTION_KEY`, `JWT_SECRET`, or `JWT_REFRESH_SECRET` equal to a value published in this repository's examples, a JWT secret shorter than 32 bytes, and equal JWT secrets. When the database holds no application tables yet, the system SHALL refuse to start with weak secrets, naming each variable, before creating tables. Otherwise it SHALL start and log one warning per weakness.

#### Scenario: New installation with the example Compose values
- **WHEN** the server starts on an empty data directory with the `ENCRYPTION_KEY` and `JWT_SECRET` from `docker/.env.example`
- **THEN** the process exits with a non-zero status, the message names both variables, and no application tables are created

#### Scenario: Compose setup from a fresh clone
- **WHEN** a user starts the documented Compose setup from a fresh clone with an unedited copy of `docker/.env.example`
- **THEN** the server refuses to start on the new, empty volume, and no account exists that anyone can sign in with

#### Scenario: Existing installation with an example encryption key
- **WHEN** the server starts on a database that already has users and bindings, with the example `ENCRYPTION_KEY`
- **THEN** the server starts, serves existing codes, and logs a warning that names `ENCRYPTION_KEY` and the `rotate-key` command

#### Scenario: Equal JWT secrets on a new installation
- **WHEN** the server starts on an empty data directory with `JWT_SECRET` equal to `JWT_REFRESH_SECRET`
- **THEN** the process exits with a non-zero status and a message naming both variables

## ADDED Requirements

### Requirement: The container process does not keep root privileges
When the server starts as root inside the published image, it SHALL give the database directory and its files to UID and GID 65532, then drop to that user and group with no supplementary groups, before opening the database or listening. Started as another user, it SHALL skip this step and use the directory as it is.

#### Scenario: Upgrade with a root-owned volume
- **WHEN** the image starts as root on a mounted `/root/.otp` whose files are owned by root with mode `0644` or `0600`
- **THEN** the server process runs as UID 65532, the database files are owned by 65532, and existing users can sign in

#### Scenario: Started with an explicit user
- **WHEN** the image starts with `--user 1000:1000` on a directory owned by UID 1000
- **THEN** the process runs as UID 1000 and does not change any ownership

#### Scenario: Explicit user without write access
- **WHEN** the image starts with `--user 1000:1000` on a directory it cannot write to
- **THEN** the process exits with a non-zero status and a message naming the database path

### Requirement: Health check command
The system SHALL provide a `healthcheck` command that exits 0 when a server on the configured `PORT` of the local host answers an HTTP request to its API within 3 seconds, and exits non-zero otherwise. The published image SHALL use it as its health check.

#### Scenario: Healthy container
- **WHEN** the container has started and is serving requests
- **THEN** `docker inspect` reports the container's health as `healthy` within the configured start period

#### Scenario: Server not listening
- **WHEN** `webtotp healthcheck` runs while nothing listens on the configured port
- **THEN** it exits with a non-zero status within 3 seconds

### Requirement: Version is reported
The executable SHALL report the product version from the root `VERSION` file it was built from: `webtotp --version` SHALL print it and exit 0, and the startup log entry SHALL include it. A build without version information SHALL report `dev`.

#### Scenario: Released image
- **WHEN** the image built for `v1.3.0` starts
- **THEN** the startup log entry contains `version=1.3.0`, and running the image with `--version` prints `1.3.0`

#### Scenario: Local build without version information
- **WHEN** `go run ./cmd/webtotp --version` runs
- **THEN** it prints `dev` and exits 0
