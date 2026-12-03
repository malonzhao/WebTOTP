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
- Only a body sent as `application/json` is read, as the `api-conventions` spec defines the API as JSON. Other content types count as an absent body and yield 400 where a required field is missing. The Node server also parsed `application/x-www-form-urlencoded` bodies, so a form-encoded request that succeeded there no longer takes effect; see the limitations under 5.6.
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

- Form-encoded request bodies are not read (see above). Routes with a required field answer 400. Logout and platform rename have no required field, so a form-encoded logout returns 200 without clearing the stored token, and a form-encoded rename returns 200 without renaming.
- A protected route checks the bearer token before it reads the body. Without a valid token, an invalid or oversized JSON body returns 401 where Node returned 400 or 413. Routes that take no body ignore one.
- Route paths are case-sensitive; Express matched them without regard to case. A path such as `/API/platforms` is outside the API and receives the web app.
- HS384 and HS512 tokens are rejected (design decision 8).
- A database failure during refresh or logout returns 500, where Node returned 401 and 200, and a unique-constraint race returns 409 instead of 500.
- A platform rename whose body is absent or is not a JSON object returns 200 without a change, where Node returned 500.
- `ETag` is not sent on API responses.
- A repeated `search` parameter uses its first value, and a compressed request body is not decompressed and returns 400. The Node behavior for both was inferred from its libraries, not recorded.
- An `Accept-Language` entry whose quality value cannot be parsed ranks last; Node left it in place.
- JSON responses escape U+2028 and U+2029 as `\u2028` and `\u2029`. The parsed values are identical.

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

## Review of the Go implementation

Two independent reviews of the committed Go packages reported the findings below. Each was checked before a decision was taken.

| Finding | Decision |
| --- | --- |
| New password hashes carried the `$2a$` prefix. The previous release's bcrypt computes `$2a$` hashes differently for passwords of 255 to 326 bytes, so such a password set on this version failed after a rollback | Fixed: hashes are written with `$2b$`, as earlier releases wrote them |
| Several concurrent refresh requests with one token all succeeded | Fixed: the stored token is replaced by a conditional update, so one request succeeds and the others get 401 |
| A refresh in the second of issuance returns the same token, because `iat` has one-second resolution | Kept, as in earlier releases; added as a scenario to the `user-auth` spec |
| `/api%2Fplatforms` returned the router's plain-text 404 | Fixed: JSON 404 |
| On a database failure the logged error included the username from the request | Fixed: store errors no longer contain request values |
| `JWT_EXPIRES_IN` above about 292 years, such as `1000y`, stopped the server from starting | Fixed: the lifetime is capped at about 292 years |
| `.env`: a reference to a variable defined later in the file resolved to nothing, and backslash escapes in double quotes differed from the dotenv library of the earlier release | Fixed for both. Remaining differences: references in single quotes are not expanded, values cannot span lines, `\'` does not continue a single-quoted value, and a line that cannot be parsed stops startup instead of being skipped |
| `--web-dir` follows symbolic links that point outside the directory | Kept: the directory is supplied by the operator |

A further review of these fixes in a fresh context confirmed them and reported three more points in the `.env` parser, all fixed: a backslash before `$` was removed even when no `${NAME}` followed, backtick quotes were kept as part of the value, and a parse error repeated the start of the offending line, which could be part of a secret. The comparisons with the dotenv library of the earlier release rest on reading its rules; the library is no longer in the repository, so they were not executed against it. The same review noted that the concurrent-refresh test detects a regression only when the test process has at least two CPUs; the conditional update itself is covered deterministically by a store test.

## 8.3 Documentation

- `README.md` and `README.zh-CN.md` state the same facts: the Go 1.27 prerequisite, the shortened development steps, the API address `http://localhost:8080`, the `PORT` and `VITE_API_PROXY_TARGET` alternative, the build output, the wording of `JWT_EXPIRES_IN` and `DATABASE_URL`, and the upgrade note.
- The development steps were run as written from the repository root: `pnpm install`, copying `.env.example`, editing `.env`, and `pnpm dev`. Because port 8080 is taken on this machine, the run used the documented alternative with `PORT=8081`. The web address answered 200 and a seeded login through it returned both tokens. `pnpm --filter @webtotp/api test` and `pnpm --filter @webtotp/web test` pass.
- The statement that a database first created by a later release cannot be used with v1.1.0 was observed: the v1.1.0 image exits with Prisma error P3005 on a database created by the new image.

## 9.1–9.3 Upgrade, rollback, and fresh installation

Environment: Docker 29.10.1 on linux/amd64, temporary bind-mounted data directories, test-only secrets, containers published on host ports 18090 and 18091.

- Previous image: `ghcr.io/malonzhao/webtotp@sha256:044dba61d3cdd694abafe71e4abcef0e89a01ce772be85912331ae68a388625c` (v1.1.0).
- New image: built locally from commit `b2c59fb5adaeb575c32ce6a2a070f134150f1605`, image id `sha256:4a14206ae3d81673c097c8deaad7da9236c05eb693bc62a88d3cb17b742c68ae`. The table reports the run on this image; an earlier run on the image built before the last `.env` parser fix gave the same results.
- Reference codes come from a separate Python implementation of RFC 6238, checked against the RFC test vectors. For the two secrets that are not canonical Base32 it applies the decoding rules of earlier releases, and the previous image agreed with it before the upgrade.

| Check | Result |
| --- | --- |
| 9.1 Data created on the previous image: platform `Acceptance-Old` and four bindings (canonical, RFC key, lowercase without padding, with spaces) | Codes of the previous image equal the reference |
| 9.1 New image started and stopped on that volume without requests | Rows of `users`, `platforms`, `user_platforms`, and `_prisma_migrations` identical; `schema_migrations` added; journal mode `delete`; `integrity_check` ok; only `otp.db` in the directory; exit status 0 |
| 9.1 New image on that volume with the same variables | A refresh token issued by the previous image is accepted; login as `admin` with `admin123`; five platforms and four bindings listed; batch and single codes equal the reference |
| 9.2 On the new image: platform `Acceptance-New`, one binding, password changed to a 300-byte password | 201, 201, 200; the old password is rejected and the new one accepted; five codes equal the reference; the stored hash starts with `$2b$10$`; new timestamps are integers |
| 9.2 Previous image started again on that volume | It starts; the old password is rejected and the 300-byte password accepted; six platforms and five bindings listed, including the records written by the new image; all five codes equal the reference |
| 9.3 New image on an empty volume with the three secrets | Login as `admin` with `admin123`; `GitHub`, `Google`, `Microsoft`, and `Facebook` listed; `/` is HTML; one process; exit status 0 on stop; only `otp.db` in the directory |

Not exercised: an arm64 image, host port 8080, Docker Compose `up` (only `config`), and a volume owned by another user.

## 9.4 Browser check

Chromium driven through Playwright against the new image on `http://127.0.0.1:18091`, starting from an empty volume. The full table was recorded on image `sha256:3c6b74ead2ed…`, built before the last fix to the `.env` parser, which the container does not use. On the final image `sha256:4a14206ae3d8…` a shorter keyboard run was repeated in the dark theme: login, add an account, a code equal to the reference, reload on a client-side route with the session kept, and logout. Every step below was performed by script. Steps marked keyboard used only focus, typing, Tab, arrow keys, Enter, and Escape. No step was performed by hand.

| Flow | Theme | Input | Observation |
| --- | --- | --- | --- |
| Login with a wrong password, then the right one | Browser default | Keyboard | "Invalid username or password", then the dashboard |
| Add a platform inside the add-account dialog and add an account with a spaced secret | Browser default | Keyboard, platform chosen by script | Platform appears and is selected; the card shows a code equal to the reference |
| Code refresh across a 30-second boundary | Browser default | Observation over 24 seconds | The code changes in the first sample after the boundary; both codes equal the reference; the countdown runs 6 to 1 and restarts at 30 |
| Logout through the Settings menu | Browser default | Keyboard | Login form shown, stored tokens removed |
| Change username | Browser default | Keyboard | "Username updated successfully"; profile shows the new name. See the finding below |
| Open `/settings/profile?x=1` directly | Dark | Navigation | 200 with `index.html` and `Cache-Control: no-cache`; the app redirects to `/`; the session and the account list survive the reload |
| Change password, log out, log in | Dark | Keyboard | "Password updated successfully"; the old password is rejected and the new one accepted |
| Delete the binding from its actions menu | Dark | Keyboard | Confirmation dialog focuses Cancel; after Delete, "Deleted successfully" and no accounts |
| Delete the platform in Platform Management | Dark | Keyboard | Confirmation dialog; the platform leaves the list, which keeps the seeded order; Escape closes the dialog |
| Add an account, search, log out | Light | Keyboard | Code equals the reference; `goo` finds one account and `zzz` none; login form shown |

In the rows marked browser default the color scheme was not set and the theme class was not read. The dark theme applied the `dark` class and a dark background, the light theme the `light` class and a light background; one screenshot of each was inspected. The browser console showed errors only for the two deliberately failed logins.

Finding, present before this change: after a successful username change the dashboard shows "0 accounts" and a "Load more accounts" button until the page is reloaded, although the API still returns the bindings. The v1.1.0 image behaves identically with the same steps, and the web app is not modified by this change.

Not exercised: language switching, the copy button, platform rename, "Refresh OTP", narrow viewports, Firefox and Safari, screen readers, and behavior of a tab kept in the background.

## 9.5 Final checks and PR evidence

Tested head: `b2c59fb5adaeb575c32ce6a2a070f134150f1605`. The commit that follows it adds only this record and the task checkboxes.

Automated checks on the tested head, run at the repository root on macOS (amd64) with Go 1.27.4, Node 24.19.0, and pnpm 10.21.0:

| Check | Result |
| --- | --- |
| `openspec validate rewrite-backend-in-go --strict` | Valid |
| `pnpm install --frozen-lockfile` | Pass |
| `pnpm lint` | Pass: `go vet`, `gofmt -l`, and ESLint with the one warning that predates this change |
| `pnpm test` | Pass: nine Go packages and 18 web tests |
| `go test -race` on `config`, `httpapi`, `store`, `auth`, and `cmd/webtotp` | Pass |
| Contract replay | 187 exchanges: 143 identical, 44 declared differences |
| `pnpm build` | Pass: web bundle, then `apps/api/dist/webtotp` |
| `node --test .github/scripts/*.test.cjs` | 15 tests pass |
| `actionlint` | No error. One shellcheck style note (SC2129) in `release.yml`, a file this change does not touch |
| `docker build -f docker/Dockerfile` | Pass on linux/amd64 |
| Upgrade, rollback, and fresh installation script (9.1–9.3) | Pass on the final image |

Acceptance criteria and results:

| Criterion | Evidence | Result |
| --- | --- | --- |
| The Go server answers every recorded request like the Node server, except for the declared corrections | 5.6 | Met |
| A database of an earlier release is adopted without conversion and without changing existing rows | Store tests on `legacy.db`, 9.1 | Met |
| Codes equal those of earlier releases and an independent reference | Golden vectors, 9.1, 9.2 | Met |
| The previous image serves a database after the new image has written to it | 9.2 | Met |
| A fresh installation has the seeded account and platforms | 9.3 | Met |
| One process serves the API and the web app on port 8080 with the unchanged container interface | 8.1 | Met on another host port; host port 8080 is checked by the CI image job |
| Configuration errors stop startup and name the variable; `SIGTERM` exits with status 0 | 6.2, 8.1 | Met |
| The web app works against the new image, including keyboard use and both themes | 9.4 | Met, with one finding that predates this change |
| The Node backend is removed and the workspace commands run the Go checks | 7.1–7.2 | Met |
| Documentation matches the Go server in both languages | 8.3 | Met |

Remaining limitations:

- arm64 was not built or run locally; it is verified only by the publication workflow, which builds on a native arm64 runner.
- Host port 8080 is taken on the development machine. The documented `docker run -p 8080:8080` command, the default Vite proxy target, and `docker compose up` were not run as written; the same paths were exercised on other ports.
- The CI changes (Go setup and the image smoke check) have not run on GitHub; the branch is not pushed. The smoke script passed against the local image.
- Behavior differences from the Node server are listed under 1.2–1.4, 5.6, and the review section. The one most likely to matter to a third-party client is that form-encoded request bodies are no longer read.
- Comparisons with the Node libraries made after the Node backend was removed (the dotenv rules, the bcrypt `$2a$` length handling) rest on the reviewers' experiments and reading. The 300-byte password in 9.2 confirms the bcrypt result on the previous image.
- The dashboard shows no accounts after a username change until reload. The v1.1.0 image does the same; the web app is unchanged here.
- The favicon link in `index.html` points to a path that does not exist in the bundle, as before.
- Code comments in the Go sources are written in Chinese, following the author's conventions.
