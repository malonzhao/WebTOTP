# Acceptance evidence

Evidence collected while implementing this change. It is the source for the PR description.

## 1.1 Baseline

- Base: `83074b64743881ab4e18ca0df08168de79a12d30` on remote `main` (merge commit of PR #10), inspected on 2026-12-02.
- Remote checks on the base (CI run 46895985093): `scope`, `application`, `workflows`, `image`, and `validate` succeeded; `docs` was skipped by the change classifier.
- Acceptance evidence of the latest PR (#10): tested head `ad238296d7cbe5b9c74008539cf83e53036981b4`, acceptance table in the PR body, all selected checks successful. No open PRs and no known regression on `main`.
- Branch: `refactor/rewrite-backend-in-go`, created from the base.
- Local toolchain: Go 1.27.4 (darwin/amd64), Node 24.19.0, pnpm 10.21.0, SQLite 3.51.0, Docker 29.10.1 (x86_64), actionlint 1.7.12.

Results on the base before any change:

| Command | Result |
| --- | --- |
| `pnpm install --frozen-lockfile` | Pass, lockfile up to date |
| `pnpm -F @webtotp/api prisma:generate` | Pass, Prisma Client 6.17.1 |
| `pnpm lint` | Pass |
| `pnpm test` | Pass, API 5 suites and 32 tests |
| `pnpm build` | Pass |

Pre-existing findings: no failures. `apps/web` lint reports one `react-hooks/exhaustive-deps` warning in `UserSettingsForm.tsx`, within its `--max-warnings 4` limit.

Correction to the planning artifacts: the backend has 16 routes (3 auth, 3 users, 5 platforms, 5 bindings), not 14. The specs already describe all 16; the count was corrected in `proposal.md`, `design.md`, and `tasks.md`.

## 1.2–1.4 Characterization of the Node backend

Recorded with `node apps/api/characterization/run-all.cjs` from the Node code at the base commit, using a test-only `ENCRYPTION_KEY` and JWT secrets stored in `golden.json`.

| Artifact | Contents | Checks |
| --- | --- | --- |
| `apps/api/testdata/golden.json` | 11 ciphertexts, 344 TOTP vectors, 9 bcrypt hashes, 31 bcrypt comparisons, 30 duration inputs, 16 tokens, 4 users and 17 bindings of `legacy.db` | The reference codes of the `totp-bindings` spec match (`324550`, `619733`, `582125`, `035672`), and the five RFC 6238 SHA-1 vectors match |
| `apps/api/testdata/legacy.db` | Created by `prisma migrate deploy` and the seed script, then filled through the Node code and API: 4 users (one disabled), 12 platforms, 17 bindings (one encrypted under another key) | `integrity_check` ok, journal mode `delete`, every `createdAt` and `updatedAt` is an integer, `_prisma_migrations` holds `20251020074152_init`, sha256 `60382f88…19771` unchanged by the contract recording |
| `apps/api/testdata/contract.json` | 187 exchanges recorded from `node dist/main.js` on a copy of `legacy.db` | Each of the 16 routes has success and error exchanges; statuses 200, 201, 204, 400, 401, 403, 404, 409, 413, 500; preflight, header set, missing fields, `%` and `_` searches |

Findings that the Go implementation follows:

- `%` and `_` in `search` act as wildcards; matching ignores ASCII case.
- Every response carries the twelve helmet headers and `Access-Control-Allow-Origin` fixed to the configured origin, whatever the request origin.
- A guard rejection has no `error` field in its body; a business 401 has one. A 500 body is `{statusCode, message}`.
- The 404 message names the path without `/api`; a trailing slash still reaches the route; a method mismatch is a 404.
- A platform rename with `{}` returns 200 and leaves `updatedAt` unchanged.
- An empty secret is accepted, stored as `nonce::tag`, and produces codes.
- bcrypt compares the first 72 bytes of a password; `$2y$` hashes do not verify.
- The seeded platforms share one `createdAt`; ties appear in insertion order.
- `JWT_EXPIRES_IN` follows the `ms` grammar: a bare number is milliseconds, and the lifetime is rounded down to whole seconds.

Decisions taken from these findings, recorded in design decision 4 and the `api-conventions` spec:

- `page=1.5` and `page=2abc`, which the Node code read as 1 and 2, return 400 like every other value that is not a positive integer.
- Refresh and logout without any request body return 401 and 200 instead of 500.
- A platform rename with an unknown extra field returns 200 and ignores the field, instead of 500.
- Only a body sent as `application/json` is read, as the `api-conventions` spec defines the API as JSON. Other content types count as an absent body and yield 400 where a required field is missing. The Node server also parsed `application/x-www-form-urlencoded` bodies, so a form-encoded request that succeeded there is now rejected; see the limitations under 5.6.
- HS384 and HS512 tokens, accepted by the Node library default but never issued, are rejected.

## 5.6 Contract replay

`go test ./internal/httpapi/ -run TestContractReplay` sends the 187 recorded exchanges to the Go API on a copy of `legacy.db` with the recording's key and secrets and a clock started at the recording time. It compares status, headers (ignoring `date`, `etag`, `content-length`, `connection`, `keep-alive`, `transfer-encoding`, and rejecting headers the recording does not have), and bodies by key set, JSON type, and value, except for values that differ per run such as new ids, timestamps, tokens, and ciphertexts.

Result: 143 exchanges are identical to the recording and 44 differ. Every difference is declared by name in the test, which fails on an undeclared difference and on a declared one that no longer differs.

| Origin | Exchanges | Node | Go |
| --- | --- | --- | --- |
| Decision 4 row 1, required field absent or wrongly typed | 21 | 500 (401 once, 409 once) | 400 |
| Decision 4 row 2, unknown `platformId` | 1 | 500 | 404 |
| Decision 4 row 3, `page` or `limit` not a positive integer | 16 | 500 or 200 | 400 |
| Decision 4 row 4, rename with an extra field | 1, plus 1 later read that shows the new name | 500 | 200 |
| Decision 4 row 5, refresh or logout without a body | 2 | 500 | 401, 200 |
| Text of the invalid-JSON message | 2 | 400 | 400 |

Differences from the Node server that the recording does not exercise:

- Form-encoded request bodies are not read (see above).
- A protected route checks the bearer token before it reads the body. Without a valid token, an invalid or oversized JSON body returns 401 where Node returned 400 or 413. Routes that take no body ignore one.
- Route paths are case-sensitive; Express matched them without regard to case.
- HS384 and HS512 tokens are rejected (design decision 8).
- A database failure during refresh returns 500 instead of 401, and a unique-constraint race returns 409 instead of 500.
- `ETag` is not sent on API responses.

## 6.2–6.3 Executable and web delivery

- `go test ./cmd/webtotp/ -race` builds the executable and runs it as a child process: seeded login on a free port, `SIGTERM` and `SIGINT` exiting with status 0 and leaving no `-wal` or `-shm` file, and a non-zero exit naming the cause for a 31-byte key, a missing `JWT_SECRET`, an invalid `JWT_EXPIRES_IN`, an override directory without `index.html`, an unknown flag, and an unwritable database location. It also covers the default database under `$HOME`, the directory override, a build without a bundle, the refresh-secret fallback warning, and `.env` in the working directory.
- Manual run on macOS: `pnpm -F @webtotp/web build`, `node apps/api/scripts/sync-web-bundle.mjs`, and `CGO_ENABLED=0 go build ./cmd/webtotp` gave an executable that, started in an empty directory, answered `/` with `index.html` and `Cache-Control: no-cache`, a hashed asset with the immutable policy, and a client-side route with `index.html`.
- A login sent to the Vite dev server reached the Go API and returned 200 with both tokens. The run set `VITE_API_PROXY_TARGET` to the test port because another process on this machine holds port 8080; the default proxy target `http://localhost:8080` was not exercised.

## 7.1–7.2 Removal of the Node backend

- Removed from `apps/api`: `src`, `test`, `prisma`, `characterization`, and the ESLint, Jest, and TypeScript configuration. The recording scripts remain available in commit `f97272a`; their output stays in `apps/api/testdata`.
- `apps/api/package.json` forwards `dev`, `test`, `lint`, and `build` to Go and has no dependencies. The root `build` runs the web build and then the API build.
- Removed dependencies, each confirmed unused by a repository search: `@types/jest`, `@types/passport-jwt`, `eslint-config-prettier`, `eslint-plugin-prettier`, `jest`, `ts-jest`, `ts-loader`, `ts-node`, and `tsconfig-paths` from the root, the same catalog entries, the five Jest and ts-node entries that `apps/web` declared without using, and the `bcrypt` build exemption. `tsconfig.base.json` was deleted because only the Node backend extended it.
- At the root: `pnpm install --frozen-lockfile`, `pnpm lint` (`go vet`, a `gofmt -l` check, and the web ESLint run), `pnpm test` (nine Go packages and 18 web tests), and `pnpm build` (web bundle, sync, `apps/api/dist/webtotp`) pass. An unformatted Go file makes `pnpm lint` fail and names the file.
- After the build, `git status` lists no build output. With only the placeholder in the bundle directory, `go vet ./...` and `go build ./...` pass.
- `pnpm-lock.yaml` has no `@nestjs/`, `prisma`, `bcrypt`, or `jest` entry. Outside `openspec`, the remaining mentions are the `_prisma_migrations` table name in store tests and three comments in `internal/httpapi` that name the header-parsing rule kept from `passport-jwt`.

## 8.1 Container image

- `docker build -f docker/Dockerfile -t webtotp:local .` succeeds on linux/amd64 with the default `GOPROXY`. The image is 23.6 MB, runs `/usr/local/bin/webtotp` as root, exposes 8080, and sets `HOME`, `DATABASE_URL=file:/root/.otp/otp.db`, and `JWT_EXPIRES_IN=1800s`.
- The documented `docker run` command, with the host port changed to 18080 because port 8080 is taken on this machine, serves `/` as HTML, a hashed asset with the immutable cache policy, a client-side route as `index.html`, a seeded login, four platforms, and a JSON 404 for `/api/nope`. Publishing on host port 8080 was not exercised locally; the CI image job does so.
- `docker top` shows one process. `docker stop` returns in under a second with exit status 0 and leaves only `otp.db` in the data directory. The container also starts without a volume.
- `docker compose -f docker/docker-compose.yaml config` shows the unchanged port mapping, volume, and three variables; the file is not modified.
- The smoke script of the CI image job, extracted from `ci.yml` and run against the local image with only the host port changed, passes.
- The publication workflow builds each architecture on a native runner, so the Dockerfile does not cross-compile. Only the amd64 image was built locally.
- With the Dockerfile rewritten, a search outside `openspec` finds no NestJS or Prisma reference other than the `_prisma_migrations` table name in store tests, which completes the check of task 7.1.
