## RENAMED Requirements

- FROM: `### Requirement: Container interface is unchanged`
- TO: `### Requirement: Container interface`

## MODIFIED Requirements

### Requirement: Container interface
The published container image SHALL start with only `ENCRYPTION_KEY`, `JWT_SECRET`, and `JWT_REFRESH_SECRET` set (and optionally `ADMIN_PASSWORD`), SHALL listen on port 8080, and SHALL keep its database at `/root/.WebTOTP/data.db`, so that a directory or volume mounted at `/root/.WebTOTP` holds all stored data.

#### Scenario: Compose file from the repository
- **WHEN** a user starts `docker/docker-compose.yaml` with the three secrets set in `docker/.env`
- **THEN** the web app loads on the mapped port 8080, and the database file `data.db` is created in the named volume mounted at `/root/.WebTOTP`

#### Scenario: Data moved from an earlier release
- **WHEN** a user renames `otp.db` from a v1.2.0 data directory to `data.db`, mounts that directory at `/root/.WebTOTP`, and starts the new image with the same secrets
- **THEN** the user can sign in with their existing account and sees their existing bindings

#### Scenario: Existing Compose file
- **WHEN** a user changes only the image tag in a Compose file written for v1.2.0, which mounts a directory holding `otp.db` at `/root/.otp`, and restarts the service
- **THEN** the server initializes a new database at `/root/.WebTOTP/data.db` and leaves the mounted `otp.db` unchanged

### Requirement: The container process does not keep root privileges
When the server starts as root inside the published image, it SHALL give the database directory and its files to UID and GID 65532, then drop to that user and group with no supplementary groups, before opening the database or listening. Started as another user, it SHALL skip this step and use the directory as it is.

#### Scenario: Upgrade with a root-owned volume
- **WHEN** the image starts as root on a mounted `/root/.WebTOTP` whose `data.db` is owned by root with mode `0644` or `0600`
- **THEN** the server process runs as UID 65532, the database files are owned by 65532, and existing users can sign in

#### Scenario: Started with an explicit user
- **WHEN** the image starts with `--user 1000:1000` on a directory owned by UID 1000
- **THEN** the process runs as UID 1000 and does not change any ownership

#### Scenario: Explicit user without write access
- **WHEN** the image starts with `--user 1000:1000` on a directory it cannot write to
- **THEN** the process exits with a non-zero status and a message naming the database path
