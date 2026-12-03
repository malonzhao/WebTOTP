## 1.1 Baseline

- Base: remote `main` at `ff72187a1a1c4c8fdecebeffd401be3b0bcf5118` ("Archive the Go backend rewrite change and add its main specs"). Its push CI run succeeded, and the preceding PR #11 (merge `f1b26c1`) passed `scope`, `application`, `workflows`, `docs`, `image`, and `validate`.
- Branch: `refactor/restructure-repo-layout`.
- Toolchain: Go 1.27.4 (darwin/amd64), Node.js 24.19.0, npm 12.2.3, pnpm 10.21.0, GNU Make 3.81, Docker 29.10.1 (amd64).

| Command | Result |
|---|---|
| `pnpm install --frozen-lockfile` | Pass |
| `pnpm lint` | Pass. Pre-existing: 1 ESLint warning (`react-hooks/exhaustive-deps`, missing `loadingUser` dependency at line 60), within `--max-warnings 4`, and the ESLint eslintrc deprecation notice |
| `pnpm test` | Pass. Go: 9 packages `ok`. Web: 18 tests, 18 pass |
| `pnpm build` | Pass. Vite build, 5 files synced into the bundle, `apps/api/dist/webtotp` built |

Direct dependencies of the web app as resolved by `pnpm-lock.yaml` (`pnpm list --depth 0` in `apps/web`):

| Package | Range | pnpm |
|---|---|---|
| `@headlessui/react` | `^2.2.9` | 2.2.9 |
| `@heroicons/react` | `^2.2.0` | 2.2.0 |
| `axios` | `^1.12.2` | 1.12.2 |
| `date-fns` | `^4.1.0` | 4.1.0 |
| `i18next` | `^25.2.0` | 25.5.2 |
| `react` | `^19.1.1` | 19.1.1 |
| `react-dom` | `^19.1.1` | 19.1.1 |
| `react-i18next` | `^15.3.0` | 15.7.4 |
| `react-router-dom` | `^7.9.2` | 7.9.2 |
| `zustand` | `^5.0.8` | 5.0.8 |
| `@types/node` | `^22.19.0` (catalog) | 22.18.10 |
| `@types/react` | `^19.1.13` | 19.1.13 |
| `@types/react-dom` | `^19.1.9` | 19.1.9 |
| `@typescript-eslint/eslint-plugin` | `^8.46.3` (catalog) | 8.46.1 |
| `@typescript-eslint/parser` | `^8.46.3` (catalog) | 8.46.1 |
| `@vitejs/plugin-react` | `^5.0.3` | 5.0.3 |
| `autoprefixer` | `^10.4.21` | 10.4.21 |
| `eslint` | `^9.39.1` (catalog) | 9.37.0 |
| `eslint-plugin-react-hooks` | `^5.2.0` | 5.2.0 |
| `eslint-plugin-react-refresh` | `^0.4.21` | 0.4.21 |
| `postcss` | `^8.5.6` | 8.5.6 |
| `prettier` | `^3.6.2` (catalog) | 3.6.2 |
| `tailwindcss` | `^3.4.17` | 3.4.17 |
| `typescript` | `^5.9.3` (catalog) | 5.9.3 |
| `vite` | `^7.1.7` | 7.1.7 |

The `apps/web` importer in `pnpm-lock.yaml` holds stale catalog resolutions below the catalog's own lower bounds (`@types/node` 22.18.10, `@typescript-eslint/*` 8.46.1, `eslint` 9.37.0), while the root importer resolves the same catalog entries to 22.19.0, 8.46.3, and 9.39.1. Any resolution that honors the ranges, including npm, must move these packages to at least the lower bound.

## 2.1 Go module at the root

The module path is now `github.com/malonzhao/WebTOTP`. The internal imports of the 12 Go files were rewritten (`cmd/webtotp/{run.go,lifecycle_unix_test.go}` and 10 files in `internal/httpapi`), and `go mod edit -ignore=./web/node_modules` added the `ignore` directive. `gofmt -l cmd internal` prints nothing after the rewrite.

| Check | Result |
|---|---|
| `go build ./...` | Pass |
| `go vet ./...` | Pass |
| `go test ./...` | Pass, 9 packages `ok`. The first run failed once in `cmd/webtotp` `TestGracefulShutdown/terminated` with `bind: address already in use`: `freePort` closes its listener before the child binds the port, so another process can take it. The rerun and `go test -count=3 ./cmd/webtotp` passed. The race predates this change |
| `git grep 'WebTOTP/apps/api'` | Only this change's `proposal.md` and `tasks.md` describe the old path. `git grep 'WebTOTP/apps/api' -- ':!openspec/changes/restructure-repo-layout'` finds nothing |
| `go list ./...` with `web/node_modules/probe/probe.go` present | The 9 module packages only, no `node_modules` path. The probe was removed afterwards |

Control: in a scratch copy of `cmd/`, `internal/`, and `go.mod` without the `ignore` line, the same probe appears as `github.com/malonzhao/WebTOTP/web/node_modules/probe`, and restoring the line removes it.

## 2.2 Ignore rules

The root `.gitignore` gains `*.log`, `/bin`, `/data`, `/internal/webui/bundle/*`, and `!/internal/webui/bundle/.gitkeep`. The other entries of `apps/api/.gitignore` (`dist`, `.env`) are already covered by the root `dist/` and `.env` rules, and the file is deleted.

```
$ git check-ignore -v --no-index bin/webtotp data/otp.db internal/webui/bundle/index.html
.gitignore:9:/bin	bin/webtotp
.gitignore:10:/data	data/otp.db
.gitignore:11:/internal/webui/bundle/*	internal/webui/bundle/index.html
$ git check-ignore -v --no-index internal/webui/bundle/.gitkeep
.gitignore:12:!/internal/webui/bundle/.gitkeep	internal/webui/bundle/.gitkeep
$ git check-ignore --no-index internal/webui/bundle/.gitkeep; echo $?
1
```

The three generated paths are ignored, and `.gitkeep` matches only the negation rule, so it is not ignored.

## 3.1 Web app on npm

`web/package.json` is renamed to `webtotp-web`, its six `catalog:` entries become the ranges from design decision 6, and it gains `engines.node` `>=20`. `npm install --registry=https://registry.npmjs.org/` in `web/` generated `web/package-lock.json` (`lockfileVersion` 3, npm 12.2.3). The registry flag overrides the local mirror configured in `~/.npmrc`, so all 350 `resolved` URLs point to `registry.npmjs.org`. The lockfile lists the optional native packages for every platform, including `@esbuild/linux-x64` and `@rollup/rollup-linux-x64-gnu` for CI.

| Check | Result |
|---|---|
| `rm -rf web/node_modules && npm --prefix web ci` | Pass, `added 300 packages`. npm 12 reports that the `esbuild` postinstall and the `fsevents` install scripts were blocked because they are not covered by `allowScripts`; the build in 3.2 works without them |
| Direct dependencies | The 25 names in `dependencies` and `devDependencies` match the base `apps/web/package.json` at `ff72187` and the lockfile root entry. No other package became a direct dependency |

Resolved direct-dependency versions, pnpm from the 1.1 record and npm from `web/package-lock.json` (`npm --prefix web ls --depth=0` agrees). 21 of 25 changed, all within the unchanged ranges:

| Package | Range | pnpm (1.1) | npm | Diff |
|---|---|---|---|---|
| `@headlessui/react` | `^2.2.9` | 2.2.9 | 2.2.10 | Changed |
| `@heroicons/react` | `^2.2.0` | 2.2.0 | 2.2.0 |  |
| `axios` | `^1.12.2` | 1.12.2 | 1.22.0 | Changed |
| `date-fns` | `^4.1.0` | 4.1.0 | 4.4.0 | Changed |
| `i18next` | `^25.2.0` | 25.5.2 | 25.10.10 | Changed |
| `react` | `^19.1.1` | 19.1.1 | 19.3.1 | Changed |
| `react-dom` | `^19.1.1` | 19.1.1 | 19.3.1 | Changed |
| `react-i18next` | `^15.3.0` | 15.7.4 | 15.7.4 |  |
| `react-router-dom` | `^7.9.2` | 7.9.2 | 7.18.7 | Changed |
| `zustand` | `^5.0.8` | 5.0.8 | 5.1.0 | Changed |
| `@types/node` | `^22.19.0` | 22.18.10 | 22.20.7 | Changed |
| `@types/react` | `^19.1.13` | 19.1.13 | 19.3.3 | Changed |
| `@types/react-dom` | `^19.1.9` | 19.1.9 | 19.3.0 | Changed |
| `@typescript-eslint/eslint-plugin` | `^8.46.3` | 8.46.1 | 8.74.0 | Changed |
| `@typescript-eslint/parser` | `^8.46.3` | 8.46.1 | 8.74.0 | Changed |
| `@vitejs/plugin-react` | `^5.0.3` | 5.0.3 | 5.2.0 | Changed |
| `autoprefixer` | `^10.4.21` | 10.4.21 | 10.7.1 | Changed |
| `eslint` | `^9.39.1` | 9.37.0 | 9.39.5 | Changed |
| `eslint-plugin-react-hooks` | `^5.2.0` | 5.2.0 | 5.2.0 |  |
| `eslint-plugin-react-refresh` | `^0.4.21` | 0.4.21 | 0.4.26 | Changed |
| `postcss` | `^8.5.6` | 8.5.6 | 8.5.34 | Changed |
| `prettier` | `^3.6.2` | 3.6.2 | 3.10.2 | Changed |
| `tailwindcss` | `^3.4.17` | 3.4.17 | 3.4.19 | Changed |
| `typescript` | `^5.9.3` | 5.9.3 | 5.9.3 |  |
| `vite` | `^7.1.7` | 7.1.7 | 7.3.8 | Changed |

`npm audit` reports one moderate advisory, GHSA-6jcc-5g8w-32mx for `i18next <26.3.4`. The pnpm-locked 25.5.2 is in the same range, so the advisory predates this change, and the fix is a major upgrade outside this change. The install also prints a deprecation notice for `eslint@9.39.5`.

## 3.2 Shared types inside the web app

The 8 imports now use `../types` (`src/pages/Dashboard.tsx` and three files in `src/stores`) or `../../types` (four files in `src/services/api`), and `web/tsconfig.json` no longer has `baseUrl` or `paths`.

| Check | Result |
|---|---|
| `npm --prefix web run build` | Pass. `tsc` reports nothing, and Vite 7.3.8 transforms 680 modules into `dist/index.html` and three assets |
| `npm --prefix web run lint` | Pass. The same single `react-hooks/exhaustive-deps` warning as the baseline, plus the eslintrc deprecation notice |
| `npm --prefix web test` | Pass after the harness fix below: 18 tests, 18 pass. Before it: 16 pass, 2 fail |
| `git grep '@webtotp/shared' web` | Nothing found |

The two failures before the fix were `failed refresh clears both token storage and persisted login state without navigation` and `successful refresh retries and synchronizes the persisted tokens`. Both failed with `TypeError: Cannot read properties of null (reading 'state')` because `auth-storage` was never written, and zustand logged `[zustand persist middleware] Unable to update item 'auth-storage', the given storage is currently unavailable.`

Cause: the regenerated lockfile resolves `zustand` 5.1.0 instead of the pnpm-locked 5.0.8. In 5.1.0, the default `persist` storage is `createJSONStorage(() => window.localStorage)` (`web/node_modules/zustand/middleware.js:502`), while 5.0.8 used `() => localStorage`. `test/auth-harness.cjs` loads the real `zustand` in the Node main context and defined only `global.localStorage`, not `global.window`, so persistence was disabled there. Browsers have `window.localStorage`, so this affected the test harness, not the shipped app; the browser regression in 6.2 covers persisted login. Both workarounds were confirmed in scratch copies: zustand 5.0.8 with the old harness passes 18 of 18, and 5.1.0 with a `window` global passes 18 of 18.

Fix: the harness now also sets `global.window = { localStorage: storage }` in `setup()` and deletes it in `cleanup()`, so the real zustand sees the same browser globals it sees in production. Pinning `zustand` to 5.0.8 was rejected because design decision 6 chose fresh resolution over pinning direct dependencies.

## 4.1 Makefile, VERSION, and pnpm removal

`VERSION` contains `1.1.0` and a trailing newline. The root `Makefile` declares `deps`, `dev`, `dev-api`, `dev-web`, `build`, `bundle`, `test`, `lint`, and `clean` as `.PHONY` and uses no feature newer than GNU Make 3.81. `build` runs `npm --prefix web run build`, then `$(MAKE) bundle`, then `CGO_ENABLED=0 go build -o bin/webtotp ./cmd/webtotp`, so the steps stay ordered even under `-j`. `bundle` only copies an existing `web/dist` and does not build the web app. `build` does not depend on `deps`. Deleted: `apps/api/package.json`, `apps/api/scripts/sync-web-bundle.mjs`, the root `package.json`, `pnpm-workspace.yaml`, `pnpm-lock.yaml`, and `packages/shared/{index.ts,package.json}`.

Fresh clone at `0c08699`: `git clone --branch refactor/restructure-repo-layout /Users/malon/Projects/WebTOTP /tmp/webtotp-restructure/clone`, then `make deps lint test build` in the clone.

| Step | Result |
|---|---|
| `npm --prefix web ci` | `added 300 packages` |
| `go mod download` | Pass |
| `go vet ./...` and the `gofmt -l cmd internal` check | Pass |
| `npm --prefix web run lint` | Pass, with the baseline `react-hooks/exhaustive-deps` warning |
| `go test ./...` | 9 packages `ok` |
| `npm --prefix web test` | 18 tests, 18 pass |
| `npm --prefix web run build`, `make bundle`, `go build` | Pass, `bin/webtotp` produced (18193520 bytes) |
| Overall | `make` exit 0; `apps/` and `packages/` do not exist; `git status --short` is empty |

`make lint` fails closed on formatting: with a temporary `internal/totp/zz_fmtprobe.go` containing `var  x=1`, it printed `gofmt -l reports unformatted files:` and `internal/totp/zz_fmtprobe.go` and exited with `make: *** [lint] Error 1`. The probe was removed.

## 4.2 Build outputs

| Check | Result |
|---|---|
| `make build`, then `git status --short` | Exit 0; no output. `internal/webui/bundle/` holds `.gitkeep`, `index.html`, and `assets/`, all but `.gitkeep` ignored |
| `bin/webtotp` from a temporary working directory, port 18091, temporary `DATABASE_URL`, and the CI smoke-test secrets | `GET /` → `200 text/html; charset=utf-8` starting with `<!DOCTYPE html>`. `POST /api/auth/login` as `admin` / `admin123` → `200 application/json; charset=utf-8` with a non-empty string `accessToken`. `GET /api/nope` → `404 application/json; charset=utf-8`, body `{"message":"Cannot GET /nope","error":"Not Found","statusCode":404}`. Log: `msg="server started" address=[::]:18091 ... web=embedded` |
| `make clean` | Removes `bin` and `web/dist`; the bundle directory holds only `.gitkeep`; `git status --short` is empty |
| `go build -o /tmp/webtotp-restructure/nobundle/webtotp ./cmd/webtotp` after `make clean`, run the same way on port 18092 | Build passes. `GET /` → `404 text/plain; charset=utf-8`. Login → `200 application/json` with an `accessToken`. `GET /api/nope` → `404 application/json` JSON object. Log: `level=WARN msg="no web app is available: the executable contains no web bundle and no web directory was given; serving the API only"` and `web=none` |
| `make bundle` without `web/dist` | Exit 2: `No web build found at web/dist/index.html. Build the web app first: npm --prefix web run build` and `make: *** [bundle] Error 1` |
| `make bundle` with `web/dist/assets/x.js` but no `web/dist/index.html` | Same message and exit 2; the bundle directory was left untouched |

## 4.3 `make dev`

A root `.env` was created from `.env.example` with `DATABASE_URL=file:/tmp/webtotp-restructure/dev/data/otp.db` and deleted after the checks. `make dev` ran in its own process group (`perl -e 'setpgrp; exec @ARGV' make dev`), and Ctrl-C was reproduced with `kill -INT -<pgid>`, which signals the whole group as a terminal does.

| Check | Result |
|---|---|
| Processes | `make dev` → `make -j2 dev-api dev-web` → `go run ./cmd/webtotp` (the built `webtotp`) and `npm run dev` (`vite`), all in one process group |
| Ports | `lsof` showed `webtotp` listening on `*:8080` and `node` on `*:5173`. The backend logged `msg="server started" address=[::]:8080 database=/tmp/webtotp-restructure/dev/data/otp.db web=none` |
| `GET http://localhost:5173/` | `200 text/html` with `<title>WebTOTP</title>` and `/@vite/client` |
| `POST http://localhost:5173/api/auth/login` (curl) | `200 application/json; charset=utf-8` with an `accessToken` |
| Browser login at `http://localhost:5173/` (Playwright) as `admin` / `admin123` | The dashboard ("Your accounts", "Add your first account") appeared. Requests: `POST http://localhost:5173/api/auth/login => 200`, then `GET /api/platforms?page=1&limit=10 => 200` and `GET /api/user-platforms?page=1&limit=20&search= => 200` |
| `kill -INT -<pgid>` | The backend logged `shutting down` and `server stopped`; make reported `make[1]: *** [dev-api] Error 1` (the exit status that `go run` reports for an interrupted program), `make[1]: *** [dev-web] Interrupt: 2`, and `make: *** [dev] Interrupt: 2`. No process remained in the group, and `lsof -nP -iTCP:5173 -iTCP:8080 -sTCP:LISTEN` found nothing |
| `PORT=8081` in `.env`, `VITE_API_PROXY_TARGET=http://localhost:8081 make dev` | `webtotp` on `*:8081` (`address=[::]:8081`), `node` on `*:5173`, nothing on 8080. `POST http://localhost:5173/api/auth/login` → `200 application/json` with an `accessToken`. After `kill -INT -<pgid>`, no process remained and none of 5173, 8080, or 8081 was listening |

## 4.4 README development and testing sections

Only the Development and Testing sections of `README.md` and `README.zh-CN.md` changed. Both editions carry the same content in the same order:

- Prerequisites: Go 1.27 or later, Node.js 22.x, npm, and make. The existing instructions to edit the copied `.env` and to keep an existing `.env` stay.
- Commands: `make deps`, `cp .env.example .env`, `make dev`, the `VITE_API_PROXY_TARGET=http://localhost:8081 make dev` variant with `PORT` in `.env`, `make build` producing `bin/webtotp`, `make test`, `go test ./...`, `npm --prefix web test`, and `make lint`.
- Notes: the backend reads `.env` from the repository root, which is its working directory under `make dev`, so a relative `DATABASE_URL` resolves against the root and a relative value copied from an `.env` of the previous layout points to a different file. Optional web settings belong in `web/.env`.

Where each command was exercised:

| Command | Evidence |
|---|---|
| `make deps`, `make lint`, `make test`, `make build` (`bin/webtotp`) | 4.1 fresh clone; `make build` again in 4.2 |
| `cp .env.example .env` and editing it | 4.3, which used a copy of `.env.example` with `DATABASE_URL` pointed at a temporary database |
| `make dev` and `VITE_API_PROXY_TARGET=http://localhost:8081 make dev` | 4.3 |
| `go test ./...` | 2.1, and as part of `make test` in 4.1 |
| `npm --prefix web test` | 3.2, and as part of `make test` in 4.1 |

`grep -n -i 'pnpm\|apps/' README.md README.zh-CN.md` finds nothing.

## Decisions made during implementation

- `web/package.json` is renamed from `@webtotp/web` to `webtotp-web`, so that the 6.1 search for `@webtotp/` stays strict. The package is private, and the name appears only in the manifest and lockfile.
- `web/test/auth-harness.cjs` gains a `window` global with `localStorage` (see 3.2). This edit to a test file is outside the tasks as first written and is recorded in task 3.2 and design decision 6.
- The 2.1 check `git grep 'WebTOTP/apps/api'` necessarily matches this change's own `proposal.md` and `tasks.md`, so it is evaluated excluding this change's documents, as in 6.1. Task 2.1 now says so.
- `cmd/webtotp` `TestGracefulShutdown` can fail with `bind: address already in use` because `freePort` releases the port before the child binds it (see 2.1). The race predates this change and is left for a separate fix.
