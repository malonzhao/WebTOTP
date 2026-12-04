# Design

## Context

See `proposal.md` for the motivation and the specs in this change for the required behavior. Facts that shape the approach:

- `internal/config/config.go` validates `ENCRYPTION_KEY` length and the presence of `JWT_SECRET`, and falls back to `DefaultRefreshSecret` (`"default-refresh-secret"`) when `JWT_REFRESH_SECRET` is unset. `cmd/webtotp/run.go` loads the configuration before it opens the database, so today the configuration check cannot know whether the database is new.
- `internal/auth/token.go` signs tokens with a hand-written payload encoder that reproduces `JSON.stringify` key order (`sub`, `username`, `iat`, `exp`). There is no `jti` or type claim, so tokens issued in the same second are byte-identical, and the refresh token is fully determined by the access token's claims.
- `internal/httpapi/middleware.go` `authenticate` already loads the user from the database on every protected request, so a per-user session version costs no extra query.
- `users.refreshToken` stores the plaintext refresh token. `ReplaceRefreshToken` uses a conditional `UPDATE ... WHERE refreshToken = ?` to make rotation single-use.
- `internal/store/migrate.go` runs numbered migrations recorded in `schema_migrations`; only version 1 (baseline adoption) exists. v1.2.0 applies the versions it knows and ignores rows it does not know, and it reads `users` through an explicit column list, so an added column and an added migration row do not stop v1.2.0 from starting.
- Security headers (helmet's set, including `frame-ancestors 'self'`, `X-Frame-Options: SAMEORIGIN`, and `upgrade-insecure-requests`) are applied only to `/api` responses. `internal/webui` sends none. `web/index.html` contains an inline theme script.
- The store opens the database through one connection with a busy timeout; `open.go` creates the parent directory with `0o755`.
- bcrypt cost is fixed at 10 in `internal/auth/password.go`.

## Goals / Non-Goals

**Goals:**

- A fresh installation cannot run with secrets anyone can read in this repository, and cannot be entered with a fixed password.
- Every token is single-purpose, unique, and ends when the user logs out or changes the password.
- Password guessing is slowed down and visible in logs without a reverse proxy.
- Existing deployments keep starting after the upgrade; data written by v1.1.0 and v1.2.0 stays readable without conversion, and v1.2.0 can still run on an upgraded database.

**Non-Goals:**

- Moving tokens to cookies, or supporting several concurrent sessions per user. The API stays at one stored refresh token per user.
- Persisting throttling state across restarts or sharing it between processes. The server is a single process.
- A user-facing "force password change" flow. The generated or configured initial password replaces it.

## Decisions

### 1. Secret weaknesses are collected by the configuration and judged after the database is opened

`config.Load` keeps its hard failures (missing or wrong-length values, invalid `JWT_EXPIRES_IN`, invalid `TRUSTED_PROXIES`) and additionally returns a list of weaknesses: a value that appears in `config.PublishedSecrets`, a JWT secret shorter than 32 bytes, or equal JWT secrets. `run` opens the database, asks the store whether the `users` table exists, and then either exits before `Prepare` (new database with weaknesses) or logs one warning per weakness and continues.

`PublishedSecrets` lists every secret value that has ever appeared in a tracked example: the current and historical values in `docker/docker-compose.yaml`, `.env.example`, `web/.env.example`, both READMEs, and `default-refresh-secret`. A unit test scans the tracked example files and fails when one of them contains a secret-looking assignment whose value is not in the list, so a future example cannot reintroduce a working published value.

This change also replaces the example values in `docker/docker-compose.yaml`, `.env.example`, and the READMEs with placeholders such as `CHANGE_ME_32_BYTES_ENCRYPTION_KEY_` that are themselves in the list, and documents how to generate real values (`openssl rand -hex 16` for the 32-character `ENCRYPTION_KEY`, `openssl rand -hex 32` for the JWT secrets). The rest of the Compose and Docker documentation is restructured in `secure-container-deployment`.

Alternatives considered:
- **Refuse weak secrets on every start**: safest, but an automatically upgraded deployment that used the example `ENCRYPTION_KEY` would stop and could not simply change the key without losing its secrets. Rejected (decided with the user); the rotation command gives those deployments a path.
- **Warn only**: leaves new installations exploitable by default. Rejected.

### 2. The refresh key is derived from `JWT_SECRET` when unset

The refresh key becomes `HMAC-SHA256(JWT_SECRET, "webtotp/refresh-token-key/v1")`, hex-encoded. It is deterministic, so restarts keep sessions; it is one-way, so an access token cannot be re-signed as a refresh token; and it never equals `JWT_SECRET`. Making the variable mandatory was rejected because it would break deployments that never set it, and keeping the public constant was rejected for the reason in the proposal.

### 3. Tokens carry `typ`, `jti`, and `sv`

Claims become `sub`, `username`, `typ`, `jti`, `sv`, `iat`, `exp`. `jti` is 16 random bytes, base64url-encoded. `sv` is the user's `tokenVersion`. The hand-written encoder that reproduced `JSON.stringify` order is no longer needed for compatibility; the claims are encoded with `encoding/json` from a struct, and the existing `golang-jwt` dependency verifies them. Verification requires `alg` HS256, the expected `typ`, a present `jti`, and an integer `sv`. Tokens without these claims, which is every token from v1.2.0 and earlier, fail verification, so all users sign in once after the upgrade.

`authenticate` compares the token's `sv` with the loaded user's `tokenVersion`. Refresh compares both `sv` and the stored hash.

Alternative: a server-side session table with one row per token. Rejected; the API keeps one refresh token per user, so one integer per user is enough to revoke everything at once.

### 4. Migration 2: `tokenVersion` column and hashed refresh tokens

Migration 2 runs `ALTER TABLE "users" ADD COLUMN "tokenVersion" INTEGER NOT NULL DEFAULT 0` and `UPDATE "users" SET "refreshToken" = NULL`. From then on `refreshToken` stores `sha256:` followed by the lowercase hex SHA-256 of the token. Single-use rotation keeps its conditional update, now on the hash.

Password change, in one transaction: store the new hash, increment `tokenVersion`, issue a new pair with the new version, and store the new refresh hash. Logout, when the posted refresh token's hash equals the stored one: clear it and increment `tokenVersion`. Both operations change `updatedAt`, as the record-format requirement demands.

Rollback to v1.2.0: v1.2.0 compares the posted plaintext with the stored hash, fails, and answers 401; users sign in with their password, and v1.2.0 stores a plaintext token. After upgrading again, the stored plaintext never equals a hash, so users sign in once more. No data is lost in either direction. The extra column is ignored by v1.2.0 and by v1.1.0's Prisma client.

### 5. Login throttling is in memory, keyed by address and username

A `loginLimiter` in `internal/httpapi` keeps two bounded maps (at most 10,000 entries each; the oldest entry is evicted first):

- by client address: failures within a sliding 15-minute window; threshold 10;
- by exact username: consecutive failures; threshold 5. The key is the SHA-256 of the submitted username, so an entry's size does not depend on how long the name is.

When a key reaches its threshold, it gets `lockedUntil = now + min(30s × 2^(failures − threshold), 15m)`. A request whose address or username is locked gets 429 with `Retry-After` (whole seconds, rounded up) before any password work, and the attempt is logged with reason `throttled` but does not extend the lock. Otherwise the same locked step counts the attempt as a failure before the password is compared, so concurrent guesses cannot run more comparisons than the thresholds allow; a password that verifies deletes both keys, as a successful login does. The limiter takes the clock from the server's injectable `now`, so tests drive time directly.

Login order: validate the body, check and reserve in the limiter, load the user, then always run one bcrypt comparison — against the user's hash, or against a dummy cost-12 hash generated at startup when the user is unknown or disabled. This makes the response time independent of account existence.

The failed-login log entry records the username cut at a UTF-8 character boundary to at most 128 bytes, with `username_truncated=true` when it was shortened, so a long submitted name cannot inflate the log.

Alternatives considered:
- **Per-username lockout only**: simpler, but one attacker could keep `admin` locked. The address dimension limits a single source; the username dimension still caps distributed guessing. The username lock is capped at 15 minutes to bound the denial-of-service window.
- **Leave throttling to a reverse proxy or fail2ban**: many self-hosted deployments have neither. The structured log entry still allows fail2ban on top.

### 6. Client address and `TRUSTED_PROXIES`

`TRUSTED_PROXIES` is a comma-separated list of IP addresses and CIDR ranges parsed with `net/netip`. The client address is the TCP peer address unless the peer is trusted; then the server walks `X-Forwarded-For` from right to left and takes the first entry that is not trusted. An unparsable entry in the header ends the walk and the last trusted hop is used. The default is empty, so a deployment that exposes the port directly cannot be fooled by a forged header. README recommends listing the proxy's own address or a proxy container's fixed address, and a network range only when the server's port is not published, because direct connections to a published port can arrive from a bridge gateway inside that range.

### 7. Web responses get their own header set

A new header set is applied by `internal/webui` to every response, including errors:

`Content-Security-Policy: default-src 'self'; base-uri 'self'; connect-src 'self'; font-src 'self' data:; form-action 'self'; frame-ancestors 'none'; img-src 'self' data:; object-src 'none'; script-src 'self'; script-src-attr 'none'; style-src 'self' 'unsafe-inline'`, plus `X-Frame-Options: DENY`, `X-Content-Type-Options: nosniff`, and `Referrer-Policy: no-referrer`.

`upgrade-insecure-requests` is omitted because a LAN deployment served over plain HTTP would have every script request upgraded to HTTPS and fail to load. `style-src 'unsafe-inline'` remains because React and Headless UI set inline `style` attributes. The inline theme script in `web/index.html` moves to `web/public/theme-init.js`, loaded synchronously from `<head>` so the page still avoids a theme flash.

The API keeps helmet's set except that `frame-ancestors` becomes `'none'` and `X-Frame-Options` becomes `DENY`; the API has no reason to be framed either.

### 8. Web delivery: dot-files and missing assets

`assetName` rejects any path segment starting with `.` (answering 404), and the handler answers 404 instead of `index.html` when the cleaned path starts with `/assets/` and no file matches. A stale browser tab that asks for an old hashed chunk after an upgrade then gets a clear failure instead of HTML parsed as JavaScript.

### 9. Smaller limits

- `JWT_EXPIRES_IN` must parse and lie within [60 s, 30 d]. The unit-less millisecond form stays accepted for compatibility with the documented `ms` syntax, but values such as `1800` now fail with a message that suggests `1800s`.
- `limit` above 100 is rejected with 400. The web app requests 10 or 20 items per page today.
- bcrypt cost 12 for new hashes. `VerifyPassword` reports the stored cost; login rehashes when it is below 12. v1.1.0 and v1.2.0 verify cost-12 hashes.

### 10. File modes

`open.go` creates the parent directory with `0o700`. After opening, on Unix, the store reads the database file's owner and mode; when the owner is the current user and the mode grants group or other access, it changes the mode to `0o600`, and logs a warning when that fails. SQLite creates the rollback journal with the database file's permissions.

### 11. `rotate-key` and the database lock

`webtotp rotate-key` loads the configuration like the server (process environment and `.env`), reads `NEW_ENCRYPTION_KEY`, and refuses a new key that is invalid, weak, or equal to the current one. It takes an exclusive, non-blocking `flock` on `<database path>.lock`, opens the database, decrypts every binding with the current key (aborting with the count of failures if any), re-encrypts each with a fresh nonce under the new key in one transaction, verifies that each new value decrypts back to the same secret, and commits.

The server takes the same exclusive lock at startup and holds it until exit, so `rotate-key` cannot run beside a server (including one in another container sharing the volume), and a server cannot start during a rotation. Keys are read from the environment, not from arguments, so they do not appear in process listings. The lock uses `syscall.Flock`; no new dependency is needed. Release builds target Linux only; a non-Unix build compiles a no-op lock. The lock file holds no data: a new one is set to mode `0o644` regardless of the umask (a failure to set the mode is only logged), and the file is opened read-write, falling back to read-only when the process may not write it, so on a local file system a lock file left by another user (for example after `sudo webtotp rotate-key`) does not stop the server. NFS emulates `flock` with locks that need a writable descriptor, so there the lock works only when the process can open the lock file read-write.

### 12. Initial administrator password

During first-run initialization, the seed uses `ADMIN_PASSWORD` when set; it must be at least 12 characters, and the check happens before any table is created. Otherwise the seed generates 20 characters from an alphanumeric alphabet with `crypto/rand` and logs one warning entry: `initial administrator password generated` with `username=admin` and `password=<value>`, and a hint to change it after signing in. On an initialized database, a set `ADMIN_PASSWORD` is ignored and noted at info level.

### 13. Web changes in this change

Only what the API changes require:
- `AuthService.updatePassword` stores the returned `accessToken` and `refreshToken` and updates the auth store, so the session that changed the password continues.
- A `429` from login shows a localized message with the wait time from `Retry-After` (new `auth.tooManyAttempts` key in all three locales).
- The theme script moves as described in decision 7.

Broader session handling is in `fix-web-session-and-code-refresh`.

## Risks / Trade-offs

- [Everyone must sign in again after the upgrade] → Announced in the release notes. It happens once.
- [A deployment that keeps published secrets on an existing database stays exploitable] → A warning on every start names the variable, and README documents `rotate-key` and changing the JWT secrets. This was the user's chosen trade-off against breaking automatic upgrades.
- [The generated administrator password is written to logs] → It is logged once, at first initialization only. README tells users to change it; `ADMIN_PASSWORD` avoids it entirely.
- [An attacker can delay a known username's logins by up to 15 minutes] → The address dimension stops a single source first; the cap bounds the delay; failed logins are logged for fail2ban.
- [bcrypt cost 12 takes about four times as long as 10, close to one second on small ARM boards] → Only login and password change pay it. The dummy comparison makes unknown-user logins cost the same.
- [Throttling resets on restart] → Acceptable for a single-process server; restarts are rare and visible.
- [The maps are bounded by entry count, so a client that submits more than 10,000 usernames from many addresses can evict a locked username, and an IPv6 client can rotate addresses within its prefix to avoid the address window] → Memory stays bounded and failed logins are logged for fail2ban; per-prefix address keys or persistent throttling state are left for a later change.
- [Until an account signs in once after the upgrade, its cost-10 hash compares about four times faster than the cost-12 dummy, so such accounts can be told apart from unknown usernames by timing] → The first successful sign-in rehashes to cost 12; only accounts that have not signed in since the upgrade are affected.
- [`rotate-key` while v1.2.0 is still running on the same volume is not detected] → README says to stop the service first; the lock covers every release that ships this change.

## Migration Plan

1. Release notes and README state: everyone signs in again; new installations need real secrets and `ADMIN_PASSWORD` (or read the generated password from the log); existing deployments with published secrets should change the JWT secrets (users sign in again) and run `rotate-key` for `ENCRYPTION_KEY`.
2. `rotate-key` procedure: stop the service, back up the database file, run `webtotp rotate-key` with `ENCRYPTION_KEY` (old) and `NEW_ENCRYPTION_KEY` (new), update the configured `ENCRYPTION_KEY`, start the service. For Compose: `docker compose stop`, `docker compose run --rm -e NEW_ENCRYPTION_KEY=... webtotp rotate-key`, update `.env`, `docker compose up -d`.
3. Rollback: run the v1.2.0 image on the same database and configuration. Users sign in again; nothing else is needed. If the key was rotated, v1.2.0 must be given the new key.
