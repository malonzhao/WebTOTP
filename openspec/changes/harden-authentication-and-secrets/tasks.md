# Tasks

## 1. Configuration and startup checks

- [ ] 1.1 Add `config.PublishedSecrets` with every secret value that has appeared in tracked examples (current and historical `docker/docker-compose.yaml`, `.env.example`, `web/.env.example`, both READMEs, found with `git log -p` on those files) plus `default-refresh-secret`. Add a test that scans the tracked example files for `ENCRYPTION_KEY`, `JWT_SECRET`, `JWT_REFRESH_SECRET`, and `ADMIN_PASSWORD` assignments and fails when a value is not in the list. Verify with `go test ./internal/config/...`.
- [ ] 1.2 Make `config.Load` return weaknesses (published value, JWT secret under 32 bytes, equal JWT secrets) separately from hard errors; add the `JWT_EXPIRES_IN` range [60 s, 30 d] and `TRUSTED_PROXIES` parsing (IPs and CIDRs via `net/netip`) as hard errors whose messages name the variable and, for `JWT_EXPIRES_IN`, suggest the unit form. Verify with table tests covering `1800`, `0`, `-1h`, `31d`, `60s`, `30d`, and an invalid proxy entry.
- [ ] 1.3 Replace the `DefaultRefreshSecret` fallback with `HMAC-SHA256(JWT_SECRET, "webtotp/refresh-token-key/v1")` and keep the startup warning. Verify with a test that the derived key is stable, differs from `JWT_SECRET`, and that a token signed with the old constant fails verification.
- [ ] 1.4 In `cmd/webtotp/run.go`, open the database before preparing it, ask the store whether the `users` table exists, and exit non-zero before `Prepare` when the database is new and weaknesses exist; otherwise log one warning per weakness (the `ENCRYPTION_KEY` warning names `rotate-key`). Verify with startup tests: an empty data directory with the old Compose values exits non-zero and leaves no application tables; a copy of `testdata/legacy.db` with a published key starts and logs the warnings.
- [ ] 1.5 Seed the administrator from `ADMIN_PASSWORD` (at least 12 characters, checked before any table is created) or a generated 20-character password logged once; log at info level when `ADMIN_PASSWORD` is set on an initialized database. Remove `SeedPassword`. Verify with store and startup tests for the four first-run scenarios in the `data-persistence` delta, including that `admin123` is rejected.
- [ ] 1.6 Replace the secret values in `docker/docker-compose.yaml`, `.env.example`, `README.md`, and `README.zh-CN.md` with placeholders from `PublishedSecrets`, and document generating real values, `ADMIN_PASSWORD`, the generated-password log line, `TRUSTED_PROXIES`, and the `JWT_EXPIRES_IN` range in both READMEs. Verify that the test from 1.1 passes, that both READMEs describe the same variables, and that starting the server with the new `.env.example` copied unchanged exits with a message naming the placeholders.

## 2. Data migration and storage

- [ ] 2.1 Add migration 2: add `users.tokenVersion INTEGER NOT NULL DEFAULT 0` and clear `users.refreshToken`. Verify with `go test ./internal/store/...` that it runs once, is recorded in `schema_migrations`, and that on a copy of `testdata/legacy.db` every other column of `users`, `platforms`, `user_platforms`, and `_prisma_migrations` is unchanged.
- [ ] 2.2 Store refresh tokens as `sha256:<hex>` and compare by hash in `SetRefreshToken`, `ReplaceRefreshToken`, and the new logout and password-change paths; expose `tokenVersion` on `store.User` and add store methods that increment it in the same statement as the refresh-token change. Verify with store tests for rotation, concurrent replacement (exactly one winner), and version increments.
- [ ] 2.3 Create the database directory with `0o700` and tighten an existing database file owned by the process user to `0o600`, logging a warning when that fails. Verify with tests on a temporary directory that check both modes and an existing `0o644` file.
- [ ] 2.4 Verify rollback: copy a database migrated by this branch after creating a platform, a binding, and a password change, and start the published `ghcr.io/malonzhao/webtotp:v1.2.0` image on it with the same configuration. Record that it starts, the user signs in with the changed password, and the new binding's code matches. Keep the commands and output for the PR.

## 3. Tokens and sessions

- [ ] 3.1 Rework `internal/auth/token.go`: claims `sub`, `username`, `typ`, `jti` (16 random bytes, base64url), `sv`, `iat`, `exp`, encoded with `encoding/json`; verification requires HS256, the expected `typ`, a `jti`, and an integer `sv`. Verify with `go test ./internal/auth/...`, including that two tokens issued in the same second differ, that a refresh token fails `VerifyAccess` even with equal secrets, and that a v1.2.0-format token from `testdata/golden.json` is rejected.
- [ ] 3.2 Check `sv` against `tokenVersion` in `authenticate` and in refresh. Verify with httpapi tests that an access token issued before a version increment is rejected with 401.
- [ ] 3.3 Make logout act only when the posted refresh token's hash equals the stored one, clearing it and incrementing `tokenVersion`. Verify with httpapi tests for the three logout scenarios in the `user-auth` delta.
- [ ] 3.4 Make password change store the hash, increment `tokenVersion`, and return `message`, `accessToken`, and `refreshToken` in one transaction. Verify with httpapi tests for the six `Change password` scenarios, including that another client's tokens are rejected afterwards.
- [ ] 3.5 Update `internal/httpapi/contract_test.go` and its fixtures for the intended differences from v1.1.0 (token claims, logout, password change response, the limit cap, and the stricter framing headers), listing each intentional deviation next to the test. Verify that `go test ./internal/httpapi/...` passes and that no other contract expectation changed.

## 4. Login protection

- [ ] 4.1 Implement client-address resolution from the peer address and `TRUSTED_PROXIES`. Verify with tests for no proxies, a trusted proxy chain, a forged header from an untrusted peer, and an unparsable header entry.
- [ ] 4.2 Implement the in-memory login limiter (address window and username consecutive failures, 30 s doubling to 15 min, bounded maps, injectable clock) and return 429 with `Retry-After` before any password work. Verify with tests for the three throttling scenarios in the `user-auth` delta, map eviction at the bound, and that throttled attempts do not extend the lock.
- [ ] 4.3 Always run one bcrypt comparison per non-throttled login, using a dummy cost-12 hash for unknown and disabled users, and write a structured warning per failed or throttled login with `username`, `client_ip`, and `reason`. Verify with tests that count comparisons through an injected verifier and inspect captured log records, including that the password never appears.
- [ ] 4.4 Raise bcrypt cost to 12 and rehash on a successful login against a lower-cost hash. Verify with tests on a cost-10 hash from `testdata/legacy.db` that the stored hash changes to cost 12 and still verifies.

## 5. Web delivery and headers

- [ ] 5.1 Change the API header set to `frame-ancestors 'none'` and `X-Frame-Options: DENY`, and add the web header set from design decision 7 to every `internal/webui` response, including errors. Verify with `go test ./internal/webui/... ./internal/httpapi/...` asserting the exact header values.
- [ ] 5.2 Answer 404 for paths with a segment starting with `.` and for missing files under `/assets/`. Verify with webui tests for `/.env` in a `WEB_DIR`, `/assets/missing.js`, and an unchanged deep-link fallback.
- [ ] 5.3 Move the theme script from `web/index.html` to `web/public/theme-init.js`, loaded synchronously in `<head>`. Verify with `npm --prefix web run build` that `dist/index.html` contains no inline script, and in the browser check of 8.2 that the theme does not flash.

## 6. Key rotation

- [ ] 6.1 Add the database lock: the server takes an exclusive non-blocking `flock` on `<database path>.lock` at startup, holds it until exit, and exits non-zero with a message when it is held. Verify with a test that starts two servers on one database and with the existing lifecycle tests.
- [ ] 6.2 Add `webtotp rotate-key`: read `ENCRYPTION_KEY` and `NEW_ENCRYPTION_KEY` from the environment and `.env`, reject an invalid, weak, or unchanged new key, take the lock, decrypt everything first, re-encrypt in one transaction, verify each value, and report the count. Update `--help`. Verify with tests for the four `Encryption key rotation command` scenarios using a copy of `testdata/legacy.db`, checking that codes are identical before and after.
- [ ] 6.3 Document the rotation procedure for the binary and for Compose in both READMEs. Verify by following the documented Compose steps against a local image built from this branch and recording the output.

## 7. Web app adaptations

- [ ] 7.1 Store the tokens returned by a password change in `localStorage` and the auth store. Verify with a new `web/test` case that a successful password change keeps the session and uses the new access token on the next request.
- [ ] 7.2 Show a localized message with the remaining wait for a `429` login response, adding `auth.tooManyAttempts` to `en.json`, `zh-CN.json`, and `zh-TW.json`. Verify with a `web/test` case and `npm --prefix web run lint` and `npm --prefix web test`.

## 8. Integration checks and pull request

- [ ] 8.1 Run `make lint`, `make test`, `go test -race ./...`, `make build`, and `openspec validate harden-authentication-and-secrets --strict` on the final local head. Verify that all pass and record the head SHA.
- [ ] 8.2 Browser acceptance against `bin/webtotp` with a fresh data directory, opened through the LAN IP over plain HTTP: the generated password from the log signs in; six wrong passwords show the localized throttle message; a password change keeps the session while a second browser profile is signed out; logout makes a copied access token fail; the console shows no CSP violations in light and dark themes; an `iframe` on another origin is refused. Record the observations.
- [ ] 8.3 Upgrade acceptance: start the branch build on copies of `testdata/legacy.db` and of a database last written by v1.2.0, with published secrets. Verify that both start with warnings, that users sign in again with existing passwords, and that every code matches the earlier release. Record the output.
- [ ] 8.4 Dispatch a fresh-context `reviewer` with this change's proposal, specs, and design against the branch diff, and resolve each finding or record why it does not apply.
- [ ] 8.5 After the user confirms the push, push `feat/harden-authentication-and-secrets` from the verified stable `main` base, open a PR with `gh` whose body records the background, scope, base and head SHAs, acceptance evidence from groups 1–8, and remaining limitations. Verify that PR CI `validate` passes on that head.

## Workflow follow-up

- Release notes for the version that ships this change must state that all users sign in again and how to replace published secrets.
- Archive this change after the PR is merged and its merge commit's CI passes.
