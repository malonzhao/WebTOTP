# server-runtime Specification

## Purpose

Describes how the server is configured, started, and stopped, and how one process delivers both the API and the web app to browsers.

## Requirements

### Requirement: One process serves the API and the web app
The system SHALL serve the API and the web app from a single process on a single port, without a separate reverse proxy or process supervisor. The port SHALL be the value of `PORT`, defaulting to 8080.

#### Scenario: Default port
- **WHEN** the server starts without `PORT`
- **THEN** both `/` and `/api/auth/login` are reachable on port 8080

#### Scenario: Configured port
- **WHEN** the server starts with `PORT=9000`
- **THEN** both the web app and the API are reachable on port 9000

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

### Requirement: Required configuration is checked at startup
The system SHALL refuse to start, exiting with a non-zero status and a message naming the variable, when `ENCRYPTION_KEY` is absent or is not exactly 32 bytes in UTF-8, when `JWT_SECRET` is absent, when `JWT_EXPIRES_IN` is set to a value that is not a valid duration or is outside 60 seconds to 30 days, or when `TRUSTED_PROXIES` contains an entry that is not an IP address or CIDR range.

#### Scenario: Encryption key of the wrong length
- **WHEN** the server starts with an `ENCRYPTION_KEY` of 31 bytes
- **THEN** the process exits with a non-zero status and a message naming `ENCRYPTION_KEY`, and no port is opened

#### Scenario: Multibyte encryption key
- **WHEN** the server starts with an `ENCRYPTION_KEY` containing multibyte characters whose UTF-8 encoding is exactly 32 bytes
- **THEN** the server starts

#### Scenario: Missing access token secret
- **WHEN** the server starts without `JWT_SECRET`
- **THEN** the process exits with a non-zero status and a message naming `JWT_SECRET`

#### Scenario: Access token lifetime out of range
- **WHEN** the server starts with `JWT_EXPIRES_IN` set to `1800` (read as 1800 milliseconds), `0`, `-1h`, or `31d`
- **THEN** the process exits with a non-zero status and a message naming `JWT_EXPIRES_IN` and the accepted range

#### Scenario: Invalid trusted proxy
- **WHEN** the server starts with `TRUSTED_PROXIES=10.0.0.0/8,proxy.local`
- **THEN** the process exits with a non-zero status and a message naming `TRUSTED_PROXIES` and the entry `proxy.local`

### Requirement: Web app delivery with client-side routing fallback
The system SHALL answer `GET` and `HEAD` requests for paths outside `/api` with the matching file of the web bundle, and with the bundle's `index.html` and status 200 when no file matches, except that a path under `/assets/` that matches no file, and any path with a segment starting with `.`, SHALL be answered with status 404.

#### Scenario: Bundle file
- **WHEN** a browser requests a script or stylesheet that exists in the web bundle
- **THEN** the response status is 200 with that file and a content type matching its extension

#### Scenario: Deep link
- **WHEN** a browser requests a path outside `/api` and `/assets/` that is not a file in the bundle, such as a client-side route
- **THEN** the response status is 200 and the body is `index.html`

#### Scenario: Missing asset
- **WHEN** a browser requests `/assets/missing-abc123.js` and no such file exists
- **THEN** the response status is 404 and the body is not `index.html`

#### Scenario: Dot-file in the web directory
- **WHEN** the web directory given by `WEB_DIR` contains `.env` and a browser requests `/.env`
- **THEN** the response status is 404 and the file content is not returned

### Requirement: Embedded web bundle with directory override
The system SHALL deliver the web bundle built into the executable by default, and SHALL deliver files from a directory instead when one is given by the `--web-dir` option or the `WEB_DIR` variable. The system SHALL refuse to start when the given directory has no `index.html`.

#### Scenario: No override
- **WHEN** the released executable starts without `--web-dir` and `WEB_DIR`, in a location with no web files on disk
- **THEN** the web app loads from the executable alone

#### Scenario: Directory override
- **WHEN** the server starts with `WEB_DIR` pointing at a directory containing a different `index.html`
- **THEN** requests outside `/api` are answered from that directory

#### Scenario: Override without index.html
- **WHEN** the server starts with `--web-dir` pointing at a directory that has no `index.html`
- **THEN** the process exits with a non-zero status and a message naming the directory

### Requirement: API remains available without a web bundle
When the executable was built without a web bundle and no directory override is given, the system SHALL start, SHALL log a warning that no web app is available, SHALL serve the API normally, and SHALL answer requests outside `/api` with status 404.

#### Scenario: Development build without a bundle
- **WHEN** a build that contains no web bundle starts without a directory override
- **THEN** `/api` routes work, `GET /` returns status 404, and a warning is logged at startup

### Requirement: Cache policy for web files
The system SHALL send `Cache-Control: no-cache` with `index.html`, including when it is returned as the routing fallback, and SHALL send a one-year immutable cache policy with content-hashed files under `/assets/`.

#### Scenario: Entry page
- **WHEN** a browser requests `/` or a client-side route
- **THEN** the response carries `Cache-Control: no-cache`

#### Scenario: Hashed asset
- **WHEN** a browser requests an existing file under `/assets/`
- **THEN** the response carries `Cache-Control: public, max-age=31536000, immutable`

### Requirement: Configuration from a local .env file
The system SHALL read variables from a `.env` file in its working directory when the file exists, SHALL expand `${NAME}` references in its values, and SHALL give precedence to variables already set in the process environment.

#### Scenario: Value only in .env
- **WHEN** `JWT_SECRET` is defined in `.env` and not in the process environment
- **THEN** the server uses the value from `.env`

#### Scenario: Value in both places
- **WHEN** `PORT` is defined in `.env` as 3000 and in the process environment as 9000
- **THEN** the server listens on port 9000

### Requirement: Graceful shutdown
The system SHALL, on `SIGTERM` or `SIGINT`, stop accepting new connections, let in-flight requests finish within 8 seconds, close the database, and exit with status 0. When in-flight requests are still running after 8 seconds, the system SHALL close their connections, close the database, log an error, and exit with status 1.

#### Scenario: Container stop
- **WHEN** the container receives `SIGTERM` while idle
- **THEN** the process exits with status 0 within the container's stop timeout, and the database file opens cleanly afterwards

#### Scenario: Request outlasting the shutdown timeout
- **WHEN** the process receives `SIGTERM` while a request is still being processed after 8 seconds
- **THEN** the process logs an error, exits with status 1, and the database file opens cleanly afterwards

### Requirement: Missing refresh secret is derived from the access secret
When `JWT_REFRESH_SECRET` is absent, the system SHALL start, SHALL sign and verify refresh tokens with a key derived one-way from `JWT_SECRET` that differs from it, and SHALL log a warning at startup recommending that `JWT_REFRESH_SECRET` be set.

#### Scenario: Deployment without a refresh secret
- **WHEN** the server starts with `JWT_SECRET` set and `JWT_REFRESH_SECRET` absent
- **THEN** the server starts, logs a warning naming `JWT_REFRESH_SECRET`, and a refresh token it issues is rejected by a server whose refresh key is the earlier public fallback value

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

### Requirement: Encryption key rotation command
The system SHALL provide a `rotate-key` command that reads the current key from `ENCRYPTION_KEY` and the new key from `NEW_ENCRYPTION_KEY`, and re-encrypts every stored secret under the new key in one transaction. It SHALL change nothing and exit non-zero when the new key is invalid or weak, when any stored secret does not decrypt under the current key, or when a server is running on the same database.

#### Scenario: Successful rotation
- **WHEN** the server is stopped and an operator runs `webtotp rotate-key` with the current and a new valid key
- **THEN** the command reports the number of re-encrypted secrets and exits 0, and a server started with the new key produces the same codes as before

#### Scenario: Wrong current key
- **WHEN** `rotate-key` runs with an `ENCRYPTION_KEY` under which a stored secret does not decrypt
- **THEN** the command exits non-zero, names the count of undecryptable bindings, and no stored secret changes

#### Scenario: Server still running
- **WHEN** `rotate-key` runs while a server process has the same database open
- **THEN** the command exits non-zero with a message to stop the server first, and no stored secret changes

#### Scenario: Server start during rotation
- **WHEN** a server is started on a database while `rotate-key` is running on it
- **THEN** the server exits with a non-zero status and a message that the database is in use

### Requirement: Trusted proxies determine the client address
The system SHALL use the TCP peer address as the client address, and SHALL use the right-most `X-Forwarded-For` entry that is not itself a trusted proxy only when the peer address is within a range listed in `TRUSTED_PROXIES`. `TRUSTED_PROXIES` SHALL default to empty, so `X-Forwarded-For` is ignored.

#### Scenario: No trusted proxies configured
- **WHEN** a request arrives from `203.0.113.5` with `X-Forwarded-For: 198.51.100.7` and `TRUSTED_PROXIES` is unset
- **THEN** the client address used for throttling and logging is `203.0.113.5`

#### Scenario: Request through a trusted proxy
- **WHEN** `TRUSTED_PROXIES=172.16.0.0/12` and a request arrives from `172.18.0.2` with `X-Forwarded-For: 198.51.100.7, 172.18.0.3`
- **THEN** the client address is `198.51.100.7`

### Requirement: Web page response headers
The system SHALL send on every web app response the headers `Content-Security-Policy` (restricting scripts to the app's origin with no inline scripts, `frame-ancestors 'none'`, and without `upgrade-insecure-requests`), `X-Frame-Options: DENY`, `X-Content-Type-Options: nosniff`, and `Referrer-Policy: no-referrer`.

#### Scenario: Entry page over plain HTTP
- **WHEN** a browser loads `/` from `http://192.168.1.10:8080`
- **THEN** the page renders and works, the response carries the headers above, and the browser reports no CSP violation

#### Scenario: Framing by another site
- **WHEN** a page on another origin embeds the web app in an `iframe`
- **THEN** the browser refuses to render the web app in the frame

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
