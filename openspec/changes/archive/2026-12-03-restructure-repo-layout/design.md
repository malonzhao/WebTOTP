## Context

See `proposal.md` for motivation and scope. These facts were verified against the current tree and shape the approach:

- `internal/webui` embeds its sibling `bundle/` directory with `//go:embed all:bundle`. That directory holds only a committed `.gitkeep`, and the bundle counts as present only when it contains `index.html`. The server-runtime spec requires a build without a web bundle to compile and start.
- `go:embed` patterns cannot contain `..`, so a Go package can only embed files inside its own directory tree.
- `config` reads `.env` from the process working directory. `pnpm dev` currently runs the backend with `apps/api` as its working directory.
- Go tests read fixtures through `../../testdata/...` relative to `internal/<package>/`.
- The Go tool skips directories whose names start with `.` or `_`, and directories named `testdata`, but not `node_modules`. A spike with Go 1.27 confirmed that a `go.mod` `ignore ./web/node_modules` directive removes packages under that path from `go list ./...`. `gofmt -l .` does not honor the directive.
- All 8 imports of `@webtotp/shared/types` are type-only. Vite's esbuild transform and the `node --test` harness (`ts.transpileModule`) erase them, and only `tsc` resolves them through `tsconfig.json` `paths`.
- `release.yml` reads the version with `node -p "require('./package.json').version"`. `classify-changes.cjs` flags `package.json`, `pnpm-lock.yaml`, `pnpm-workspace.yaml`, `.npmrc`, `go.mod`, and `go.sum` as image-affecting.
- PRs are squash-merged, so each PR lands as one commit on `main`.
- The root `.gitignore` ignores every `dist/` and `node_modules/` directory and every `.env` file.

## Goals / Non-Goals

**Goals:**

- `make deps lint test build` from a clean checkout is the single entry point for contributors, CI, and README instructions.
- The released image is functionally identical: same entrypoint, environment defaults, port, data path, and embedded web app.
- `go test ./...` and `go vet ./...` at the root cover exactly the module's own packages.

**Non-Goals:**

- Windows-native development without make. The project already assumes a POSIX shell in its scripts.
- Restructuring `internal/` packages or web source folders beyond the moves listed here.
- Changing how CI selects jobs, apart from updating the file patterns.

## Decisions

### 1. Target layout

```
WebTOTP/
+-- VERSION               1.1.0
+-- Makefile
+-- go.mod / go.sum       module github.com/malonzhao/WebTOTP
+-- cmd/webtotp/
+-- internal/             auth config httpapi i18n secretbox store totp webui
+-- testdata/             contract.json golden.json legacy.db
+-- .env.example          backend variables (was apps/api/.env.example)
+-- web/                  self-contained npm project
|   +-- package.json, package-lock.json, .env.example, .gitignore
|   +-- src/types/index.ts    (was packages/shared/types/index.ts)
|   +-- test/ index.html vite.config.ts tsconfig*.json ...
+-- docker/ .github/ openspec/ assets/
```

`internal/` keeps its depth below the root, so the `../../testdata` paths in tests stay valid without edits. The frontend directory is named `web/` as requested. `ui/` and `frontend/` were not considered further.

### 2. Keep the bundle copy step and move it into the Makefile

`internal/webui/bundle/` keeps its committed `.gitkeep`. `make build` builds the web app, checks that `web/dist/index.html` exists, empties `internal/webui/bundle/` except `.gitkeep`, copies `web/dist/` into it, and runs `go build`. The Node script `apps/api/scripts/sync-web-bundle.mjs` is deleted, so building the Go side needs no Node script.

Alternatives considered:
- **`web/embed.go` with `//go:embed all:dist`**: removes the copy step, but `go build` fails whenever `web/dist` is missing. That breaks the spec requirement for bundle-less builds and makes `go test ./...` depend on a prior web build.
- **Vite `outDir` pointing at `internal/webui/bundle`**: Vite empties its output directory before building, which deletes `.gitkeep` and leaves the working tree dirty after every build.
- **Keeping the Node sync script**: it works, but a Go project would then need Node just to copy files.

### 3. Makefile as the orchestration layer

Targets:

| Target | Effect |
|---|---|
| `deps` | `npm --prefix web ci` and `go mod download` |
| `dev` | runs `dev-api` (`go run ./cmd/webtotp`) and `dev-web` (`npm --prefix web run dev`) in parallel through `$(MAKE) -j2` |
| `build` | web build, bundle copy, then `CGO_ENABLED=0 go build -o bin/webtotp ./cmd/webtotp` |
| `test` | `go test ./...` and `npm --prefix web test` |
| `lint` | `go vet ./...`, a `gofmt -l cmd internal` check that fails on any output, and `npm --prefix web run lint` |
| `clean` | removes `bin/` and `web/dist/`, and empties the bundle directory except `.gitkeep` |

`build` does not depend on `deps`. That avoids reinstalling `node_modules` on every local build. CI and the README run `make deps` explicitly. `test` and `lint` do not require a web build, which matches the current CI order (lint, test, build). The backend runs with the repository root as its working directory, so its `.env` lives at the root. npm runs `web` scripts with `web/` as the working directory, so Vite still reads `web/.env`. Environment variables such as `VITE_API_PROXY_TARGET` reach both processes because make passes its environment to recipes.

Alternatives considered: a root `package.json` (thin manifest or npm workspaces) was rejected by the user in favor of a conventional Go root without Node manifests. A zero-dependency Node `dev.mjs` runner was unnecessary once make handles parallelism.

### 4. `VERSION` file as the release version source

`VERSION` contains `X.Y.Z` and a trailing newline. In `release.yml`, `version=$(<VERSION)` replaces the Node call, so the prepare job no longer needs Node. Command substitution strips trailing newlines only, so any other stray whitespace, including a carriage return or a trailing space, makes the comparison fail closed. The `CLAUDE.md` release rules replace "root `package.json`" with "root `VERSION`" and the `"version": "X.Y.Z"` pairing with `VERSION` `X.Y.Z` ↔ `vX.Y.Z`. The rule about workspace package versions now covers `web/package.json`, which stays at `0.0.0`.

Alternatives considered (rejected by the user): tag-only versioning, which removes the reviewed version-preparation PR, and a Go source constant, which is harder for CI to parse.

### 5. Exclude `web/node_modules` from Go package patterns

`go.mod` gets `ignore ./web/node_modules`, which requires a `go` directive of at least 1.25 (currently `1.27.0`). Because `gofmt` ignores that directive, the format check lists `cmd` and `internal` explicitly. Alternative: `go list -f '{{.Dir}}' ./... | xargs gofmt -l` is precise but harder to read. The explicit directories cover every Go file in the module.

### 6. npm migration of the web app

`catalog:` entries in `web/package.json` become the catalog's ranges (`@types/node ^22.19.0`, `@typescript-eslint/* ^8.46.3`, `eslint ^9.39.1`, `prettier ^3.6.2`, `typescript ^5.9.3`). `engines.node` (`>=20`) moves from the root manifest into `web/package.json`. The package name changes from `@webtotp/web` to `webtotp-web`, because the `@webtotp` scope only served the workspace. `npm install` in `web/` generates `package-lock.json`, and CI uses `npm ci`. The root devDependencies are dropped because no TypeScript remains at the root.

npm cannot import `pnpm-lock.yaml`, so transitive versions are resolved again within the existing ranges. Pinning direct dependencies to their pnpm-locked versions first was considered. It would reduce drift for direct dependencies only, and it still needs the same regression checks. Fresh resolution plus a recorded diff of resolved direct-dependency versions gives reviewers the same visibility with less ceremony. Fresh resolution moves `zustand` from 5.0.8 to 5.1.0, whose default `persist` storage reads `window.localStorage`. The Node test harness therefore defines a `window` global with its `localStorage`, matching the browser, instead of pinning `zustand`.

### 7. Shared types folded into the web app

`packages/shared/types/index.ts` moves unchanged to `web/src/types/index.ts`. The 8 imports become relative (`../types` or `../../types`), and the `paths` entry and `baseUrl` that served only that alias are removed from `web/tsconfig.json`. Unused interfaces (`User`, `UserPlatform`) stay as they are, because pruning them is outside a layout change.

### 8. CI, Docker, and ignore files

- **`ci.yml` `application` job**: `setup-node` uses `cache: npm` with `cache-dependency-path: web/package-lock.json`; `setup-go` reads `go.mod` and `go.sum` at the root; the steps are `make deps`, `make lint`, `make test`, and `make build`. Job names, including the required `validate`, are unchanged.
- **`classify-changes.cjs`**: the image-affecting pattern drops `pnpm-lock.yaml` and `pnpm-workspace.yaml` and adds `package-lock.json`, `VERSION`, and `Makefile`; `package.json`, `.npmrc`, `go.mod`, and `go.sum` stay. Version-preparation PRs that touch only `VERSION` keep triggering the image check, as root `package.json` changes did before. The test cases switch to the new paths and add cases for `VERSION`, `Makefile`, and `web/package-lock.json`.
- **`docker/Dockerfile`**: the web stage copies `web/package.json` and `web/package-lock.json`, runs `npm ci`, copies `web/`, and builds. The Go stage copies `go.mod`, `go.sum`, `cmd/`, and `internal/` explicitly, so `web/` never enters it, and copies the web stage's `dist/` into `internal/webui/bundle/`. The Dockerfile does not call make, because the Go Alpine image has no make. The runtime stage is unchanged.
- **`.dockerignore`**: `apps/api/data`, `apps/api/testdata`, and `apps/api/internal/webui/bundle/*` become `data`, `testdata`, and `internal/webui/bundle/*`, keeping the `.gitkeep` exception, and `bin` is added.
- **`.gitignore`**: the root file absorbs `apps/api/.gitignore` (`/bin`, `/data`, `/internal/webui/bundle/*` with the `.gitkeep` exception, `*.log`). `web/.gitignore` stays with the web project.

### 9. Commit structure and history

The branch first commits the pure moves (`git mv`, no content edits) and then the content changes in later commits, so reviewers can read the moves separately. Squash merging collapses them into one commit on `main`, where `git log --follow` relies on Git's similarity-based rename detection. Moved files get only the edits they need, which keeps them well above the detection threshold.

## Risks / Trade-offs

- [Transitive dependency drift from the regenerated lockfile] → Run lint, tests, and build, and record the direct-dependency version diff in the PR. Run a browser regression in an isolated environment covering login, platform list, adding a binding, OTP refresh, theme and language switching, and keyboard navigation.
- [Release version check cannot be exercised before a real release] → Validate `release.yml` with actionlint in the `workflows` CI job, review the version-reading change in isolation, and run the extracted check locally against matching, mismatching, and whitespace-padded `VERSION` values. Report the real release run as unverified until the next release.
- [Intermediate branch commits do not build] → Acceptable, because PRs are squash-merged and only the final head is validated and merged.
- [Contributors' existing checkouts keep untracked leftovers (`apps/api/.env`, `apps/api/data`, `apps/api/dist`, the old bundle output under `apps/api/internal/webui/bundle/`, `apps/web/.env`, `apps/web/.env.local`, root `node_modules/`, root `dist/`), and some of them are no longer ignored once `apps/api/.gitignore` is gone, so a careless `git add -A` could commit build output or a database] → The README development section says where `.env` files live now, and the PR description tells contributors to move `.env` files and any database they keep, then delete `apps/` and `packages/` entirely. A leftover `apps/` directory holds no Go files after the move, so it cannot shadow packages.
- [Relative `DATABASE_URL` values in a contributor's `.env` resolve against the new working directory] → Point this out in the README note next to the `.env` location. The default `${HOME}/.otp/otp.db` is unaffected.
- [make becomes a hard requirement for local development] → make ships with macOS command-line tools and every Linux CI runner, and the README lists it as a prerequisite.

## Migration Plan

1. On a `refactor/` branch, move files with `git mv` into the target layout.
2. Rewrite the module path and imports. Add `VERSION`, `Makefile`, the `go.mod` `ignore` directive, the npm manifests, and the lockfile. Remove the pnpm files and the root `package.json`.
3. Update CI, Docker, ignore files, README editions, and `CLAUDE.md`.
4. Validate locally (`make deps lint test build`, bundle-less build, `make dev`, image smoke test), then through PR CI and the browser regression.
5. Deployments need no migration: the image interface is unchanged. Rollback is reverting the squash commit. No data or configuration format changes.
