## Why

A default WebTOTP deployment can be taken over without guessing anything. The Compose file, README, and `.env.example` publish working values for `JWT_SECRET` and `ENCRYPTION_KEY`, the server accepts them, and the first user is always `admin`/`admin123`. When `JWT_REFRESH_SECRET` is unset, refresh tokens are signed with a public constant, and because tokens carry no random part, the current refresh token can be computed from any access token. Sessions also outlive the events that should end them: changing the password or logging out leaves issued tokens valid, and nothing limits password guessing.

The Go rewrite (v1.2.0) kept these behaviors on purpose, for compatibility with the Node release (v1.1.0). v1.2.0 has shipped, and the decision for this change is to stop keeping behavior compatibility where it weakens security, while keeping data compatibility: existing databases, password hashes, and encrypted secrets keep working without conversion.

## What Changes

- **BREAKING**: When a new database is initialized, the server refuses to start if `ENCRYPTION_KEY`, `JWT_SECRET`, or `JWT_REFRESH_SECRET` equals a value published in this repository, if a JWT secret is shorter than 32 bytes, or if both JWT secrets are equal. On a database that already holds data, the server starts and logs a warning for each problem.
- **BREAKING**: The first administrator's password comes from `ADMIN_PASSWORD`. When it is unset, the server generates a random password and logs it once. `admin123` is no longer created.
- **BREAKING**: When `JWT_REFRESH_SECRET` is unset, the refresh key is derived from `JWT_SECRET` instead of using the public fallback constant.
- New `webtotp rotate-key` command that re-encrypts every stored secret under a new `ENCRYPTION_KEY` in one transaction, refusing to run while a server holds the database.
- **BREAKING**: Tokens carry a type, a random id, and a session version. Access and refresh tokens cannot be used for each other's purpose. Tokens issued by v1.2.0 and earlier are rejected, so every user signs in once after the upgrade.
- **BREAKING**: Changing the password or logging out ends every existing session of that user. A password change returns a new token pair to the client that made it.
- Logout only acts on the refresh token currently stored for the user. Stored refresh tokens are kept as hashes.
- **BREAKING**: Login attempts are throttled per client address and per username with `429` and `Retry-After`. A new `TRUSTED_PROXIES` setting decides when `X-Forwarded-For` is honored. Failed logins are logged as structured warnings. Unknown and disabled users cost the same password-hash work as real ones.
- Web pages get the same protective headers as the API, with a CSP that works on plain-HTTP LAN deployments, and framing is refused. The inline theme script in `index.html` moves to a file so the CSP can forbid inline scripts.
- **BREAKING**: `JWT_EXPIRES_IN` must be between 60 seconds and 30 days, and `limit` is capped at 100.
- New password hashes use bcrypt cost 12. Older hashes are upgraded on the next successful login.
- The data directory is created `0700` and the database file `0600`.
- The web server no longer serves dot-files, and a missing file under `/assets/` returns 404 instead of `index.html`.

## Non-goals

- Moving tokens out of `localStorage` or changing the token transport (decided: keep the API contract shape).
- Multi-factor login, user management endpoints, or multiple concurrent sessions per user.
- Container, Compose, and image changes. Those are in `secure-container-deployment`, which documents the variables added here.
- Removing `encryptedSecret` from binding responses. That is in `validate-secrets-and-protect-platforms`.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `user-auth`: typed, revocable tokens; login throttling and failure logging; logout and refresh rules; bcrypt cost; `JWT_EXPIRES_IN` bounds.
- `user-account`: a password change revokes other sessions and returns a new token pair.
- `server-runtime`: weak and published secrets refused for new installations; derived refresh key replaces the public fallback; the `rotate-key` command; trusted proxies; web response headers; dot-files and missing assets.
- `data-persistence`: the first administrator's password; an additive migration that clears stored refresh tokens; rollback to v1.2.0; private file modes.
- `api-conventions`: `limit` upper bound, missing-token handling on refresh and logout, and stricter framing headers.

## Impact

- **Code**: `internal/config`, `internal/auth`, `internal/httpapi` (auth handlers, middleware, pagination), `internal/store` (migration 2, refresh token hashing, session version, file modes), `internal/webui`, `cmd/webtotp` (subcommand, startup checks, file lock). Small web changes: store the tokens a password change returns, show a localized message for `429`, and move the theme script out of `index.html`.
- **Data**: migration 2 adds `users.tokenVersion` (integer, default 0) and clears `users.refreshToken`. v1.2.0 can still start on the migrated database; its users sign in again.
- **Configuration**: new `ADMIN_PASSWORD` and `TRUSTED_PROXIES`. README, `.env.example`, and the startup messages document them.
- **Users**: everyone signs in again once after upgrading. Deployments that still use published secrets see warnings and a documented migration path.
- **Related changes**: `fix-web-session-and-code-refresh` edits the same web auth files; whichever merges second rebases. `secure-container-deployment` depends on this change for its documentation.
