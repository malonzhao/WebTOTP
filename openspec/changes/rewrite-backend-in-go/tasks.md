## 1. Baseline and Characterization of the Node Backend

- [x] 1.1 Inspect remote `main`, its checks, and the acceptance evidence of its latest PR; create `refactor/rewrite-backend-in-go` from the verified stable commit and record the base SHA. Run install, Prisma generation, lint, test, and build, and record the results, identifying pre-existing failures.
- [ ] 1.2 Write a throwaway script that uses the current Node code with a fixed test `ENCRYPTION_KEY` and fixed JWT secrets to produce `apps/api/testdata/golden.json` (ciphertexts with plaintexts, TOTP codes for the secrets and instants listed in design decision 1, bcrypt hashes with passwords, far-future access and refresh tokens). Verify the file holds every category and that the four reference codes in the `totp-bindings` spec appear in it.
- [ ] 1.3 Create `apps/api/testdata/legacy.db` with `prisma migrate deploy`, the seed script, and the Node code: a second user, extra platforms, and bindings for both users with known secrets under the test key. Verify with `sqlite3` that timestamps are integers, `_prisma_migrations` has the init row, and both users have bindings; add each binding's expected codes at fixed instants to `golden.json`.
- [ ] 1.4 Record `apps/api/testdata/contract.json` by running the Node API on a copy of `legacy.db` with a scripted request list. Verify it covers the success and error paths of all 16 routes, the full response header set, a CORS preflight, missing-field requests, and searches containing `%` and `_`.

## 2. Go Module and Configuration

- [ ] 2.1 Create the Go module in `apps/api` with a module path matching the repository URL, the directory layout from design decision 2, and the three approved dependencies with `go.sum`. Verify `go build ./...` and `go vet ./...` pass.
- [ ] 2.2 Implement `internal/config`: `.env` loading with `${NAME}` expansion and environment precedence, variable parsing, the `JWT_EXPIRES_IN` duration parser, and startup validation. Verify with unit tests for the 32-byte key rule including a multibyte key, missing `JWT_SECRET`, the refresh-secret fallback warning, each duration unit and a bare number, an invalid duration, and both `.env` scenarios in the `server-runtime` spec.

## 3. Storage

- [ ] 3.1 Implement database opening in `internal/store`: `DATABASE_URL` parsing with the `file:` form, the `${HOME}/.otp/otp.db` default, parent directory creation, foreign keys, busy timeout, and the single-connection pool. Verify with tests that the URL scenarios resolve to the expected paths, an unwritable path returns an error naming it, `PRAGMA foreign_keys` reads 1, and the journal mode of `legacy.db` is unchanged.
- [ ] 3.2 Implement the embedded baseline schema, the `schema_migrations` runner, adoption, and seeding as in design decision 6. Verify with tests that an empty database gets tables and indexes whose definitions match those in `legacy.db` plus the seed rows; that starting on a copy of `legacy.db` leaves `users`, `platforms`, `user_platforms`, and `_prisma_migrations` rows identical; and that a database with a renamed admin and a deleted default platform is not reseeded.
- [ ] 3.3 Implement the timestamp scanner type and the cuid-shaped id generator. Verify with tests that integer milliseconds, `YYYY-MM-DD HH:MM:SS` text, and RFC 3339 text scan to the correct instant, and that 100,000 generated ids are unique, 25 characters long, and match `^c[a-z0-9]{24}$`.
- [ ] 3.4 Implement the user, platform, and binding repositories with hand-written queries. Verify with tests on a copy of `legacy.db` and on a fresh database: newest-first ordering across old and new rows, pagination totals and `hasMore`, search on account and platform names matching the wildcard behavior recorded in `contract.json`, cascade deletion leaving no orphaned bindings, unique-constraint conflicts, `updatedAt` changing on every update including refresh-token writes, and `typeof` of stored timestamps being `integer`.

## 4. Cryptography, TOTP, and Localization

- [ ] 4.1 Implement `internal/secretbox`. Verify with tests that every golden ciphertext decrypts to its plaintext, new ciphertexts match the three-part lowercase hexadecimal format with a 12-byte nonce and round-trip, and a modified tag or a different key fails.
- [ ] 4.2 Implement `internal/totp` with the tolerant Base32 decoder ported from the earlier behavior. Verify that every TOTP vector in `golden.json` matches, including the lowercase, unpadded, padded, `0`/`1`, spaced, and odd-length cases.
- [ ] 4.3 Implement `internal/auth`: bcrypt verification and hashing at cost 10, and HS256 token issue and verification. Verify with tests that golden hashes verify, golden tokens are accepted, tokens with another secret, an expired time, or a non-HS256 algorithm are rejected, and the access token lifetime follows the configuration.
- [ ] 4.4 Move the three locale files into `internal/i18n`, embed them, and implement language negotiation. Verify with tests for the three `Accept-Language` scenarios in the `api-conventions` spec, quality-value ordering, and fallback to the key's English text.

## 5. HTTP API

- [ ] 5.1 Implement routing, middleware, typed errors, error rendering, and the JSON decoding helper that reports absent and wrongly typed fields in `internal/httpapi`. Verify with tests that an unknown `/api` path returns the JSON 404, invalid JSON returns 400, a panicking handler returns the generic 500 without details, and security and CORS headers equal those recorded in `contract.json`.
- [ ] 5.2 Implement login, refresh, logout, and bearer authentication. Verify with handler tests for every scenario in the `user-auth` spec, including a superseded refresh token, a disabled user, and a token issued before a username change.
- [ ] 5.3 Implement the profile, password, and username routes. Verify with handler tests for every scenario in the `user-account` spec and the two scenarios of "Requests that succeeded in earlier releases keep succeeding".
- [ ] 5.4 Implement the platform routes. Verify with handler tests for every scenario in the `platform-catalog` spec.
- [ ] 5.5 Implement the binding and code-generation routes with an injectable clock. Verify with handler tests for every scenario in the `totp-bindings` spec, including batch input validation and all batch codes sharing one instant.
- [ ] 5.6 Add a contract replay test that sends the `contract.json` request list to the Go API on a copy of `legacy.db` and compares status, body keys and value types, and headers. Verify it passes with differences limited to the rows of the table in design decision 4, each asserted explicitly.

## 6. Web Delivery and Process Lifecycle

- [ ] 6.1 Implement `internal/webui` with the committed placeholder, the embedded bundle, the file-or-`index.html` handler, cache policies, the directory override, and the absent-bundle behavior. Verify with tests over in-memory file systems for the scenarios of the four web requirements in the `server-runtime` spec, including `HEAD` requests and `/api` paths never receiving `index.html`.
- [ ] 6.2 Implement `cmd/webtotp`: flags, wiring, the listening port, and graceful shutdown. Verify with a test that starts the built executable on a free port with a temporary data directory, signs in as the seeded admin, sends `SIGTERM`, and observes exit status 0 with no `-wal` or `-shm` files; and that a 31-byte key, a missing `JWT_SECRET`, and an override directory without `index.html` each exit non-zero naming the cause.
- [ ] 6.3 Add the bundle sync script and change the Vite dev proxy to target port 8080 without rewriting the path. Verify that building the web app, syncing, and building the executable yields a binary that serves the app from an empty working directory, and that a login request sent through the Vite dev server reaches the Go API.

## 7. Removal of the Node Backend and Workspace Scripts

- [ ] 7.1 Delete the Node backend sources, tests, Prisma files, generated-client references, and Node configuration from `apps/api`; replace `apps/api/package.json` with the script forwarder; make the root `build` script sequential; remove root and catalog dev dependencies that a search confirms only the Node backend used; refresh `pnpm-lock.yaml`. Verify `pnpm install --frozen-lockfile`, `pnpm lint`, `pnpm test`, and `pnpm build` pass at the root and run the Go checks, and that a search finds no NestJS or Prisma reference outside `openspec/changes/archive`.
- [ ] 7.2 Update `.gitignore` files for the executable output and the bundle directory, and rewrite `apps/api/.env.example` for the Go server (no `NODE_ENV`, `DATABASE_URL` described without Prisma, optional `PORT` and `WEB_DIR`). Verify `git status` is clean after a full build and that `go vet ./...` passes in a checkout where the web app has not been built.

## 8. Container, Pipelines, and Documentation

- [ ] 8.1 Rewrite `docker/Dockerfile` as the three stages in design decision 13, delete `docker/nginx.conf`, `docker/supervisord.conf`, and `docker/entrypoint.sh`, and update `.dockerignore`. Verify a local build succeeds, the documented `docker run` command serves the web page and a seeded login on port 8080, the container runs a single process, and `docker compose -f docker/docker-compose.yaml config` shows the unchanged ports, volume, and variables.
- [ ] 8.2 Update `ci.yml` (Go setup from `apps/api/go.mod`, no Prisma step, image smoke check of the web page and a seeded login) and `classify-changes.cjs` with its test (`go.mod` and `go.sum` as image-affecting). Verify `node --test .github/scripts/*.test.cjs` passes and `actionlint` accepts all workflow files.
- [ ] 8.3 Update `README.md` and `README.zh-CN.md`: Go prerequisite, development and test commands, environment variable wording, and an upgrade note stating that no steps are needed, that rollback to the previous image works for upgraded databases only, and that the image has no shell. Verify the documented development commands run as written and that both languages state the same facts.

## 9. Integration Acceptance

- [ ] 9.1 Upgrade check in an isolated environment: run the published previous image on a temporary volume, create a second platform and several bindings with known secrets, then start the new image on the same volume with the same variables. Verify the user signs in without changes, all platforms and bindings are listed, and each code equals an independently computed reference for the same instant; record the image digests.
- [ ] 9.2 Rollback check: on that volume with the new image, create a platform and a binding and change the password, then start the previous image again. Verify it starts, the user signs in with the changed password, and the new records are listed with correct codes.
- [ ] 9.3 Fresh installation check: start the new image on an empty volume with only the three secrets set. Verify sign-in as `admin` with `admin123` and four listed platforms.
- [ ] 9.4 Browser check against the new image: sign in and out, add and delete a platform and a binding, watch codes refresh across a 30-second boundary, change username and password, reload a client-side route, and repeat the main flows with keyboard only and in light and dark themes. Record observations, marking each as automated or manual, and list scenarios not exercised.
- [ ] 9.5 Run `openspec validate rewrite-backend-in-go --strict` and the full root checks on the final head, then assemble the PR evidence: tested head SHA, acceptance criteria with results, automated checks, browser observations, and remaining limitations, including that arm64 is verified only by the release workflow.

## Workflow follow-up

- Push the branch and open the PR against `main` after the user confirms the push.
- Merge the exact accepted head once the repository's pre-merge gates pass, then verify the checks of the remote merge commit.
- Archive this change after the merge and verify the archived specs.
- A release, including the version number, is a separate request.
