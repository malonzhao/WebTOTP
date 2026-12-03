## Context

See `proposal.md` for motivation and scope. The facts below were verified against the current code and a database written by it, and they shape the approach.

- The backend is about 1,500 lines of TypeScript: 16 routes, 3 tables, about 15 queries. nginx strips `/api/` before proxying, so the backend's own routes have no prefix.
- Prisma stores `DateTime` as integer Unix milliseconds in SQLite although the columns are declared `DATETIME DEFAULT CURRENT_TIMESTAMP`. Relying on the column default would write text and break `ORDER BY "createdAt"` across mixed types.
- Prisma enables foreign keys on its connections; SQLite itself defaults to off. Platform deletion depends on `ON DELETE CASCADE`.
- Prisma bumps `updatedAt` on every update, including the refresh-token write at login and refresh.
- Secrets are stored as `ivHex:cipherHex:tagHex` (AES-256-GCM, 12-byte IV, key = UTF-8 bytes of `ENCRYPTION_KEY`).
- TOTP uses speakeasy with `base32.js`, whose decoder uppercases input, skips `=`, maps `0` to `O` and `1` to `I`, treats every other unknown character as symbol 0, and appends a trailing partial byte when it is non-zero.
- Several declared behaviors are not active: no `ThrottlerGuard` is registered, and only the batch OTP route has a `ValidationPipe`. Requests with missing fields reach bcrypt or Prisma and fail with status 500.
- Environment variables reach the Node process in development only because the generated Prisma client loads `.env` with `${VAR}` expansion.
- The root `.gitignore` ignores every `dist` directory.

Decisions already confirmed with the user: in-place upgrade compatibility, the minimal-correction policy for malformed input, an embedded web bundle with directory override, replacing `apps/api` in place, and a standard-library-first dependency set.

## Goals / Non-Goals

**Goals:**

- A Go implementation whose behavior for previously successful requests is indistinguishable from the Node implementation, proven by evidence captured from the Node implementation before it is removed.
- One statically linked executable that contains the web bundle and needs no runtime besides the kernel.
- Developer commands at the repository root (`pnpm dev`, `test`, `lint`, `build`) keep working.

**Non-Goals:**

- Opening a database first created by the Go server in images older than this change. Prisma refuses a non-empty database without its migration table, and forging that table is not worth the coupling.
- Byte-identical parity for stored secrets containing non-ASCII characters.
- WAL mode, connection pooling, response compression, health endpoints, a non-root container user, and version reporting in the binary.
- Any item listed as out of scope in `proposal.md`.

## Decisions

### 1. Capture the Node implementation's behavior before deleting it

The first commits on the branch add characterization artifacts under `apps/api/testdata/`, produced by short throwaway scripts run against the current Node code with a fixed test `ENCRYPTION_KEY` and fixed JWT secrets:

- `golden.json`: ciphertexts with their plaintexts, TOTP codes for a list of secrets and instants (including lowercase, unpadded, `0`/`1`, spaced, and odd-length secrets), bcrypt hashes with their passwords, and signed access and refresh tokens with a far-future expiry.
- `legacy.db`: a database created by `prisma migrate deploy` and the seed script, then populated through the Node API with a second user, extra platforms, and bindings.
- `contract.json`: recorded status, body shape, and headers for a scripted list of requests covering every route's success and error paths, the response headers set by helmet and CORS, a preflight request, and searches containing `%` and `_`.

Go tests replay these artifacts. The scripts are deleted with the Node code; the commit that ran them stays in history and is referenced in the PR.

Alternative considered: keeping both backends on `main` and comparing them in CI. Rejected because it doubles CI and documentation for a codebase this small, and the recorded artifacts give the same evidence.

### 2. Module layout in `apps/api`

```
apps/api/
  go.mod, go.sum
  package.json                 thin script forwarder, no dependencies
  cmd/webtotp/main.go          flag parsing, wiring, signal handling
  internal/config              .env loading, environment parsing, validation
  internal/store               SQLite access, baseline schema, seeding
  internal/auth                password hashing, token issue and verification
  internal/secretbox           AES-GCM secret encryption
  internal/totp                tolerant Base32 decoding, code generation
  internal/i18n                embedded locale files, language negotiation
  internal/httpapi             routing, middleware, handlers, error mapping
  internal/webui               embedded bundle, static and fallback handler
  testdata/                    artifacts from decision 1
```

`apps/api/package.json` stays as a dependency-free forwarder (`dev`: `go run ./cmd/webtotp`; `test`: `go test ./...`; `lint`: `go vet ./...` plus a `gofmt -l` check; `build`: sync the bundle, then `go build`). It keeps the pnpm workspace filter `@webtotp/api` and the root `pnpm -r` scripts valid. The root `build` script becomes sequential, web first.

Alternative considered: a root-level `go.mod`. Rejected by the user in favor of keeping the Go and pnpm toolchains in separate directories.

### 3. HTTP layer on `net/http`

A `ServeMux` with method-and-path patterns registers the 16 routes under `/api`, a catch-all `/api/` that returns the JSON 404, and `/` for the web handler. Middleware is plain function composition in this order: panic recovery, security headers, CORS, language negotiation, then bearer authentication on protected routes.

Handlers decode JSON into structs with pointer fields so that an absent field and a wrongly typed field are both detectable. Errors are typed values carrying a status and message; one function renders them as `{statusCode, message, error}`, where `error` is the status text, matching the earlier bodies. Validation failures carry a list of strings in `message`, the shape the batch route already produced.

### 4. Corrections limited to requests that failed with status 500

| Request | Before | After |
|---|---|---|
| Required field absent or wrongly typed (login, password, username, platform, binding), including a body that is absent, is not a JSON object, or is not sent as `application/json` | 500; 401 for a login with an unknown username and no password; 409 for a binding without `accountName` when the user already has a binding on that platform. A form-encoded body was parsed by the Node server and could succeed | 400 |
| Binding creation with an unknown `platformId` | 500 | 404 |
| `page` or `limit` that is not a positive decimal integer | Bindings: 500 for a non-numeric or non-positive `page` and a non-numeric `limit`, 200 with an empty or partial page for `limit` of 0 or less. Platforms: 200 with an empty or partial list. Values with a numeric prefix, such as `1.5` or `2abc`, were read as that prefix | 400 |
| Platform rename with an unknown extra field | 500 | 200, the extra field is ignored as platform creation always did |
| Refresh or logout without a request body | 500 | 401 and 200, the same as a missing token |
| Invalid `JWT_EXPIRES_IN` | 500 at first login | startup failure |

The Before column is what `contract.json` and `golden.json` record. A platform rename with an empty object stays a 200 that leaves `updatedAt` unchanged, as recorded.

Empty strings in required fields remain accepted, because earlier releases accepted them. Refresh and logout with a missing token keep their 401 and 200 responses.

### 5. SQLite access with `modernc.org/sqlite` and `database/sql`

- The driver is pure Go, so the build uses `CGO_ENABLED=0` and the native amd64 and arm64 release jobs need no C toolchain.
- The connection string sets `foreign_keys` on and a busy timeout. The journal mode is not changed.
- The pool is limited to one open connection. This serializes database access, guarantees the pragmas apply to every statement, and is ample for this workload; bcrypt and TOTP work happen outside the connection.
- Queries are hand-written with quoted camelCase column names. Each repository method is one statement or one transaction.
- Timestamps are written as `UnixMilli()` integers by the application, never by column defaults. They are read through a scanner type that accepts an integer, a text value in SQLite or RFC 3339 form, or a driver-converted time. How the driver presents integers in `DATETIME`-declared columns is confirmed by the first store test against `legacy.db`.
- Every update statement sets `updatedAt`, including refresh-token writes, as Prisma did.
- `LIKE` search mirrors what `contract.json` records for `%` and `_`: both act as wildcards, and matching ignores ASCII case.
- Lists order by `createdAt` descending with `rowid` as the tie-breaker (ascending for platforms, as recorded for the seeded platforms that share one timestamp; descending for bindings).

Alternatives considered: `mattn/go-sqlite3` needs CGO and a libc-matched runtime layer; GORM's naming and time conventions conflict with the existing columns; sqlc adds a code-generation step for about 15 queries.

### 6. Schema preparation and adoption

The baseline DDL is the earlier init migration, embedded verbatim. At startup, in one transaction:

1. Create `schema_migrations (version INTEGER PRIMARY KEY, appliedAt INTEGER NOT NULL)` if absent.
2. If version 1 is not recorded and the `users` table exists, record version 1 without running the baseline. This is the adoption path for databases from earlier releases.
3. If version 1 is not recorded and `users` does not exist, run the baseline, record version 1, and insert the seed data.

`_prisma_migrations` is never read or written. The previous image ignores the extra `schema_migrations` table because `prisma migrate deploy` does not check for drift. Future schema changes append numbered steps to the same runner.

Alternative considered: `PRAGMA user_version` instead of a table. Rejected because a table is visible to anyone inspecting the file and extends naturally to recording timestamps.

### 7. Identifiers

New ids come from a small generator that follows the cuid layout Prisma used: `c`, a base-36 millisecond timestamp, a per-process counter, a process fingerprint, and random blocks from `crypto/rand`, 25 characters in total. Ids are opaque to clients; the shape is kept so old and new rows are indistinguishable.

### 8. Credentials and tokens

- Passwords: `golang.org/x/crypto/bcrypt` at cost 10 over the first 72 bytes of the password. It verifies the stored `$2b$` hashes and writes hashes with the `$2b$` prefix, as earlier releases did. The library's own `$2a$` prefix is not used because the previous release's bcrypt computes `$2a$` hashes differently for passwords of 255 to 326 bytes, which would fail to verify after a rollback.
- Tokens: `github.com/golang-jwt/jwt/v5`, accepting HS256 only. Claims are `sub`, `username`, `iat`, and `exp`. Earlier releases also accepted HS384 and HS512 tokens through a library default but never issued them; those are now rejected.
- `JWT_EXPIRES_IN` uses a parser compatible with the earlier library: a number with `ms`, `s`, `m`, `h`, `d`, `w`, or `y`, and a bare number meaning milliseconds. A lifetime beyond about 292 years is capped at that value instead of being rejected.
- Refresh replaces the stored token with a conditional update on the posted value, so of several concurrent requests with one token only one succeeds. A token's `iat` has one-second resolution and there is no token id, as before: a refresh in the second the token was issued returns the same token.
- Protected routes load the user on every request and use the stored username, as before.
- An absent `JWT_REFRESH_SECRET` keeps the fallback `default-refresh-secret` with a startup warning, because failing would break deployments that never set it.

### 9. Secret encryption and TOTP in the standard library

`secretbox` splits and joins the three hexadecimal parts around `cipher.AEAD`; Go appends the tag to the ciphertext, so the code separates the last 16 bytes.

`totp` ports the `base32.js` decoder behavior listed in Context exactly, including symbol 0 for unknown characters and the trailing partial byte, then computes HMAC-SHA-1 over the 30-second counter with dynamic truncation to 6 digits. The batch route samples the clock once after loading and decrypting all secrets.

Alternative considered: `pquerna/otp`. Rejected because its strict decoding would have to be bypassed anyway, and the algorithm is about 20 lines.

### 10. Web bundle

`internal/webui/bundle/` holds a committed placeholder file and is otherwise ignored by git. The directory is named `bundle` because the root `.gitignore` ignores `dist`. The package embeds it with an `all:` pattern. A sync script copies `apps/web/dist` into it before `go build`; the Dockerfile copies the web stage's output to the same place.

The handler takes an `fs.FS`: the embedded tree, or `os.DirFS` of the directory given by `--web-dir` or `WEB_DIR`. The bundle counts as present when it contains `index.html`. Requests resolve to a file when one exists, otherwise to `index.html`; `index.html` gets `no-cache` and files under `assets/` get the immutable policy. Requests under `/api` never reach this handler.

### 11. Headers

Security headers and CORS headers are applied to `/api` responses only and are copied from the values recorded in `contract.json`. Web files get no security headers, as under nginx, which keeps the inline theme script in `index.html` working without a content security policy exception.

### 12. Configuration and logging

`config` reads `.env` from the working directory with a small parser (`KEY=VALUE`, `#` comments, optional quotes, `${NAME}` expansion) without overriding existing variables, then validates everything once and returns a typed struct. Like the dotenv library bundled with the earlier release, it accepts single, double, and backtick quotes, resolves a reference to a variable defined anywhere in the file, turns only `\n` and `\r` into control characters inside double quotes, and removes the backslash of `\${NAME}` while leaving the reference unexpanded. Unlike it, the parser does not expand references inside single quotes, does not read values that span lines, and fails on a line it cannot parse instead of skipping it; such an error names the line number and never the text of the line. Logging uses `log/slog` to standard error; request bodies, tokens, secrets, and key material are never logged.

Alternative considered: a dotenv dependency. Rejected under the standard-library-first decision.

### 13. Container and pipelines

`docker/Dockerfile` has three stages: Node builds the web app, a Go image builds the executable with the bundle, and `gcr.io/distroless/static-debian12` runs it as root with `HOME=/root`, `DATABASE_URL=file:/root/.otp/otp.db`, `JWT_EXPIRES_IN=1800s`, and `EXPOSE 8080`. The server creates `/root/.otp` when no volume is mounted.

`ci.yml` adds Go setup from `apps/api/go.mod` to the application job and drops the Prisma generation step; the image job starts the built image and checks the web page and a seeded login. `classify-changes.cjs` treats `go.mod` and `go.sum` as image-affecting. The release workflows keep reading the version from the root `package.json`.

The Vite dev proxy targets port 8080 and no longer rewrites the path.

## Risks / Trade-offs

- [The driver may present integer values in `DATETIME` columns differently than assumed] → The scanner type accepts every representation, and the first store test reads `legacy.db`.
- [A decoding difference would silently produce wrong codes for some users] → Golden vectors cover each tolerance rule, and the upgrade acceptance compares every binding in `legacy.db` against recorded codes.
- [A mistake in the ciphertext format makes secrets unreadable] → Golden ciphertexts are decrypted in tests, and Go-written ciphertexts are decrypted by the previous image in the rollback acceptance.
- [Foreign keys silently off] → A test deletes a platform with bindings and checks for orphans.
- [One PR replaces the whole backend] → Commits are ordered as artifacts, Go implementation, pipeline, removal, so each step is reviewable; the PR carries the acceptance evidence required by the repository rules.
- [The runtime image has no shell] → `docker exec` debugging and custom command overrides stop working; the README notes this.
- [A database created by the Go server cannot be opened by older images] → Documented as a one-way condition for new installations; upgraded databases are covered by the rollback acceptance.
- [Bug-compatible behaviors are preserved knowingly: no rate limiting, format rules unenforced, `encryptedSecret` in responses, a hard-coded refresh-secret fallback] → Each is listed in the proposal as a candidate for a follow-up change.

## Migration Plan

Repository: branch `refactor/rewrite-backend-in-go` from the verified stable remote `main`, record the base SHA, and deliver through one PR with the evidence the repository rules require.

Deployments: users pull the new image and restart with unchanged configuration and volume. No data step runs beyond adding the `schema_migrations` table.

Rollback: users with a database from an earlier release switch back to the previous image tag; their data, including records written after the upgrade, stays usable. Repository rollback is a revert of the merge commit.

## Open Questions

- The release version for this change (`1.2.0` or `2.0.0`), decided against the remote tags when a release is requested.
- Whether the committed `docker/data/otp.db`, which holds one binding encrypted under an unknown key, stays in the repository. It does not affect this change; tests use `apps/api/testdata/legacy.db`.
