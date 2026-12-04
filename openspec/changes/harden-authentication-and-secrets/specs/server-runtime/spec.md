# Spec Delta

## MODIFIED Requirements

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

## REMOVED Requirements

### Requirement: Missing refresh secret keeps the earlier fallback
**Reason**: The fallback is a constant published in the source code, so anyone could sign refresh tokens for deployments that relied on it.
**Migration**: Set `JWT_REFRESH_SECRET`. Deployments that leave it unset keep starting; the refresh key is then derived from `JWT_SECRET` (see "Missing refresh secret is derived from the access secret"), and users sign in again once.

## ADDED Requirements

### Requirement: Missing refresh secret is derived from the access secret
When `JWT_REFRESH_SECRET` is absent, the system SHALL start, SHALL sign and verify refresh tokens with a key derived one-way from `JWT_SECRET` that differs from it, and SHALL log a warning at startup recommending that `JWT_REFRESH_SECRET` be set.

#### Scenario: Deployment without a refresh secret
- **WHEN** the server starts with `JWT_SECRET` set and `JWT_REFRESH_SECRET` absent
- **THEN** the server starts, logs a warning naming `JWT_REFRESH_SECRET`, and a refresh token it issues is rejected by a server whose refresh key is the earlier public fallback value

### Requirement: Weak or published secrets block a new installation
The system SHALL treat as weak an `ENCRYPTION_KEY`, `JWT_SECRET`, or `JWT_REFRESH_SECRET` equal to a value published in this repository's examples, a JWT secret shorter than 32 bytes, and equal JWT secrets. When the database holds no application tables yet, the system SHALL refuse to start with weak secrets, naming each variable, before creating tables. Otherwise it SHALL start and log one warning per weakness.

#### Scenario: New installation with the example Compose values
- **WHEN** the server starts on an empty data directory with the `ENCRYPTION_KEY` and `JWT_SECRET` from the published Compose example
- **THEN** the process exits with a non-zero status, the message names both variables, and no application tables are created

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
