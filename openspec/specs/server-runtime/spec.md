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

### Requirement: Container interface is unchanged
The published container image SHALL start with only `ENCRYPTION_KEY`, `JWT_SECRET`, and `JWT_REFRESH_SECRET` set, SHALL listen on port 8080, and SHALL keep its database at `/root/.otp/otp.db`, so that the documented `docker run` and Compose configurations of earlier releases work without edits.

#### Scenario: Existing Compose file
- **WHEN** a user changes only the image tag in a Compose file written for an earlier release and restarts the service
- **THEN** the web app loads on the mapped port 8080 and the user can sign in with their existing account

### Requirement: Required configuration is checked at startup
The system SHALL refuse to start, exiting with a non-zero status and a message naming the variable, when `ENCRYPTION_KEY` is absent or is not exactly 32 bytes in UTF-8, when `JWT_SECRET` is absent, or when `JWT_EXPIRES_IN` is set to a value that is not a valid duration.

#### Scenario: Encryption key of the wrong length
- **WHEN** the server starts with an `ENCRYPTION_KEY` of 31 bytes
- **THEN** the process exits with a non-zero status and a message naming `ENCRYPTION_KEY`, and no port is opened

#### Scenario: Multibyte encryption key
- **WHEN** the server starts with an `ENCRYPTION_KEY` containing multibyte characters whose UTF-8 encoding is exactly 32 bytes
- **THEN** the server starts

#### Scenario: Missing access token secret
- **WHEN** the server starts without `JWT_SECRET`
- **THEN** the process exits with a non-zero status and a message naming `JWT_SECRET`

### Requirement: Missing refresh secret keeps the earlier fallback
The system SHALL start when `JWT_REFRESH_SECRET` is absent, SHALL sign and verify refresh tokens with the same built-in fallback value as earlier releases, and SHALL log a warning at startup that the fallback is in use.

#### Scenario: Upgrade of a deployment without a refresh secret
- **WHEN** a deployment that never set `JWT_REFRESH_SECRET` is upgraded and a client presents a refresh token issued before the upgrade
- **THEN** the server starts, logs a warning about the fallback secret, and accepts the refresh token

### Requirement: Web app delivery with client-side routing fallback
The system SHALL answer `GET` and `HEAD` requests for paths outside `/api` with the matching file of the web bundle, and with the bundle's `index.html` and status 200 when no file matches.

#### Scenario: Bundle file
- **WHEN** a browser requests a script or stylesheet that exists in the web bundle
- **THEN** the response status is 200 with that file and a content type matching its extension

#### Scenario: Deep link
- **WHEN** a browser requests a path outside `/api` that is not a file in the bundle, such as a client-side route
- **THEN** the response status is 200 and the body is `index.html`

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
The system SHALL, on `SIGTERM` or `SIGINT`, stop accepting new connections, let in-flight requests finish within a bounded time, close the database, and exit with status 0.

#### Scenario: Container stop
- **WHEN** the container receives `SIGTERM` while idle
- **THEN** the process exits with status 0 within the container's stop timeout, and the database file opens cleanly afterwards
