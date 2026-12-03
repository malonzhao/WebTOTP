## 1. Baseline and Moves

- [x] 1.1 Record the base SHA of the verified remote `main` and the `refactor/` branch name. On the base, run `pnpm install --frozen-lockfile && pnpm lint && pnpm test && pnpm build` and record the results, naming any pre-existing failures. Also record the versions that `pnpm-lock.yaml` resolves for each direct dependency of the web app, for the diff in 3.1.
- [x] 1.2 Move files with `git mv` into the layout from design decision 1 and commit only the moves:
  - `apps/api/{cmd,internal,testdata,go.mod,go.sum,.env.example}` to the root
  - every tracked file of `apps/web`, dotfiles included, to `web/`
  - `packages/shared/types/index.ts` to `web/src/types/index.ts`

  Verify that `git show -M --summary HEAD` lists only 100% renames. Also verify that `git ls-files apps packages` lists only `apps/api/{package.json,.gitignore,scripts/sync-web-bundle.mjs}` and `packages/shared/{index.ts,package.json}`.

## 2. Go Module at the Root

- [x] 2.1 Change the module path to `github.com/malonzhao/WebTOTP`, rewrite the internal imports in the 12 affected Go files, and add `ignore ./web/node_modules` to `go.mod`. Verify:
  - `go build ./...`, `go vet ./...`, and `go test ./...` pass from the root.
  - `git grep 'WebTOTP/apps/api'` finds nothing outside this change's own documents.
  - With a temporary probe `web/node_modules/probe/probe.go` in place, `go list ./...` contains no `node_modules` path. Remove the probe afterwards.
- [x] 2.2 Merge `apps/api/.gitignore` into the root `.gitignore` (`/bin`, `/data`, `/internal/webui/bundle/*` with the `!/internal/webui/bundle/.gitkeep` exception, and `*.log`), then delete `apps/api/.gitignore`. Verify with `git check-ignore -v` that `bin/webtotp`, `data/otp.db`, and `internal/webui/bundle/index.html` are ignored and `internal/webui/bundle/.gitkeep` is not.

## 3. Web App on npm

- [x] 3.1 In `web/package.json`, rename the package to `webtotp-web`, replace each `catalog:` entry with the ranges listed in design decision 6, and add `engines.node` `>=20`. Generate `web/package-lock.json` with `npm install` in `web/`. Verify:
  - `rm -rf web/node_modules && npm --prefix web ci` succeeds.
  - No package outside the existing manifest became a direct dependency.
  - The resolved direct-dependency versions are diffed against the record from 1.1 for the PR.
- [x] 3.2 Switch the 8 `@webtotp/shared/types` imports to relative imports of `src/types`, and remove `baseUrl` and `paths` from `web/tsconfig.json`. Give `test/auth-harness.cjs` a `window` global with its `localStorage`, because the regenerated zustand reads `window.localStorage` for its default `persist` storage. Verify that `npm --prefix web run build` (`tsc` plus Vite), `npm --prefix web run lint`, and `npm --prefix web test` pass, and that `git grep '@webtotp/shared' web` finds nothing.

## 4. Makefile, VERSION, and pnpm Removal

- [x] 4.1 Add `VERSION` containing `1.1.0` and the `Makefile` with the targets in design decision 3. Delete:
  - `apps/api/package.json` and `apps/api/scripts/sync-web-bundle.mjs`
  - the root `package.json`, `pnpm-workspace.yaml`, and `pnpm-lock.yaml`
  - `packages/shared/{index.ts,package.json}`

  Verify that in a fresh `git clone` of the branch in a temporary directory, `make deps lint test build` passes and produces `bin/webtotp`, and that `apps/` and `packages/` do not exist there.
- [x] 4.2 Verify the build outputs:
  - After `make build`, `git status` is clean.
  - Run `bin/webtotp` with a temporary database directory, test secrets, and a free port. `GET /` returns 200 HTML, the default login returns 200 with an `accessToken`, and `GET /api/nope` returns a 404 JSON object.
  - After `make clean`, `go build -o <tmp>/webtotp ./cmd/webtotp` succeeds, and that binary serves `/api`, answers `GET /` with 404, and logs the missing-web-app warning.
  - Running the bundle step without `web/dist/index.html` fails with a message naming that path.
- [x] 4.3 Verify `make dev` with a root `.env` copied from `.env.example` and pointed at a temporary database:
  - Ports 5173 and 8080 both come up, and logging in through `http://localhost:5173` succeeds via the `/api` proxy.
  - With `PORT=8081` in `.env`, `VITE_API_PROXY_TARGET=http://localhost:8081 make dev` works.
  - Ctrl-C stops both processes, and neither port is left listening.
- [x] 4.4 Rewrite the development and testing sections of `README.md` and `README.zh-CN.md`:
  - Prerequisites: Go 1.27, Node.js 22, npm, and make.
  - Commands: `make deps`, `cp .env.example .env`, `make dev`, `make build` producing `bin/webtotp`, `make test`, `go test ./...`, and `npm --prefix web test`.
  - Notes: the root `.env` location and the effect on relative `DATABASE_URL` values.

  Verify that both editions match in content, that each command was exercised in 4.1 to 4.3, and that neither file mentions `pnpm` or `apps/`.

## 5. CI, Docker, and Release

- [x] 5.1 Update the image-affecting pattern in `.github/scripts/classify-changes.cjs`: drop `pnpm-lock.yaml` and `pnpm-workspace.yaml`, and add `package-lock.json`, `VERSION`, and `Makefile`. Move its tests to the new paths and add cases for `VERSION`, `Makefile`, `web/package-lock.json`, and a root `go.mod`. Verify that `node --test .github/scripts/*.test.cjs` passes.
- [x] 5.2 Update the `application` job in `.github/workflows/ci.yml`: npm cache keyed on `web/package-lock.json`, `setup-go` reading the root `go.mod` and `go.sum`, and steps `make deps`, `make lint`, `make test`, `make build`. Keep job names unchanged. Verify with `docker run --rm -v "$PWD:/repo" -w /repo rhysd/actionlint:1.7.12 -shellcheck=''`.
- [x] 5.3 Rewrite the web and Go build stages of `docker/Dockerfile` and update `.dockerignore` as in design decision 8. Verify:
  - `docker build -f docker/Dockerfile -t webtotp:local .` succeeds for `linux/amd64`.
  - The smoke checks from `ci.yml` pass against `webtotp:local`.
  - An image built with `--target build` contains no `web/` directory under `/src`.
- [x] 5.4 Make `release.yml` read the version from `VERSION`, and update the release-version rules in `CLAUDE.md` as in design decision 4. Verify:
  - actionlint passes.
  - The extracted tag check, run locally, passes for `VERSION` `1.1.0` with tag `v1.1.0`, and fails for tag `v1.1.1` and for a `VERSION` with trailing spaces.
  - `git grep -n 'package.json' CLAUDE.md .github/workflows` finds nothing that names a `package.json` as the release version source.

## 6. Integration Acceptance

- [x] 6.1 Run `git grep -n -E 'pnpm|apps/(api|web)|packages/shared|@webtotp/' -- ':!openspec/changes/archive'` and confirm it finds nothing outside this change's own documents. Also confirm that `openspec validate restructure-repo-layout` passes.
- [x] 6.2 Run a browser regression against `bin/webtotp` in an isolated environment (temporary data directory and port) covering:
  - login, the platform list, adding a binding, OTP refresh
  - theme and language switching, and keyboard navigation

  Record the observations and any differences from the baseline.
- [x] 6.3 Once pushing is authorized, push the branch and open a PR targeting `main`. Record in it:
  - the tested head SHA and the acceptance results
  - the direct-dependency version diff
  - manual cleanup notes for existing checkouts
  - the release check as unverified until the next release

  Verify that the `application`, `workflows`, `docs`, and `image` jobs ran rather than being skipped, and that `validate` passed.

## Workflow follow-up

- Merge only the accepted PR head with an exact-head guard, then verify the checks on the actual remote merge commit.
- Archive this change after merge and acceptance.
