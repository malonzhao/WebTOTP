## Why

The repository still has the pnpm workspace layout from its Node/TypeScript era. The Go backend sits under `apps/api` behind a `package.json` that only wraps `go` commands. A 32-line `packages/shared` type package serves only the web app. The root `package.json` mainly hosts pnpm orchestration and the release version. Now that the backend is a single Go executable, a conventional Go root layout with a self-contained npm frontend in `web/` removes the workspace layer and lets each toolchain work in its native shape.

## What Changes

- Move the Go module to the repository root: `go.mod`, `go.sum`, `cmd/`, `internal/`, `testdata/`, and the backend `.env.example`. The module path changes from `github.com/malonzhao/WebTOTP/apps/api` to `github.com/malonzhao/WebTOTP`, and `go.mod` ignores `./web/node_modules`.
- Move the web app from `apps/web` to `web/` as a self-contained npm project with its own `package-lock.json`. Replace pnpm `catalog:` references with the same explicit version ranges.
- Fold the `packages/shared` types into the web app at `web/src/types/index.ts`. Remove the `@webtotp/shared` alias and the `packages/` directory.
- **BREAKING (contributors)**: Remove the pnpm workspace (`pnpm-workspace.yaml`, `pnpm-lock.yaml`), the root `package.json`, and `apps/api/package.json`. Add a root `Makefile` with `deps`, `dev`, `build`, `test`, `lint`, and `clean` targets. `pnpm dev`, `pnpm build`, `pnpm test`, and `pnpm lint` become `make dev`, `make build`, `make test`, and `make lint`.
- **BREAKING (release process)**: Move the release version source from the root `package.json` `version` field to a root `VERSION` file, initially `1.1.0`. `release.yml` validates the tag against `VERSION`, and the release rules in `CLAUDE.md` name `VERSION` as the version source.
- Change the local build output from `apps/api/dist/webtotp` to `bin/webtotp`. A Makefile step copies the web build into the embedded bundle directory and replaces `apps/api/scripts/sync-web-bundle.mjs`.
- Update CI (`ci.yml`, `classify-changes.cjs` and its tests), `docker/Dockerfile`, `.dockerignore`, `.gitignore`, and both README editions to match the new layout and commands.
- For local development, the backend `.env` moves from `apps/api/.env` to the repository root, and the web `.env` moves from `apps/web/.env` to `web/.env`.

## Non-goals

- No version output from the executable, such as a `--version` flag or a version in startup logs.
- No intentional dependency upgrades. The regenerated npm lockfile keeps the existing direct version ranges.
- No changes to the release workflow structure beyond the version source: `build-images.yml` and `publish-release.yml` stay as they are.
- No Git history rewrite and no change to the published image name, tags, or Compose example.

## Capabilities

### New Capabilities

None. This change only restructures the repository, its tooling, and its documentation. Delta specs are skipped through `skip_specs: true` in `.openspec.yaml`.

### Modified Capabilities

None. API routes, runtime behavior, embedded web delivery with the `WEB_DIR` override, configuration variables, the database schema, and the container interface (entrypoint, environment, port, and data mount) remain unchanged.

## Impact

- **Code**: All Go sources and test data move to the root. 12 Go files have their internal imports rewritten. 8 web source files switch from `@webtotp/shared/types` to a relative import, and `web/tsconfig.json` drops its `paths` mapping.
- **Tooling**: Contributors need Go 1.27, Node.js 22, npm, and make. pnpm is no longer used. No new npm or Go dependencies are added.
- **Dependencies**: Generating `web/package-lock.json` from scratch resolves transitive versions again within the existing ranges, so browser regression testing is required.
- **CI and release**: `ci.yml`, `.github/scripts/classify-changes.cjs` and its tests, `release.yml` (version check only), `docker/Dockerfile`, and `.dockerignore`. The required `validate` check keeps its name.
- **Documentation**: `README.md`, `README.zh-CN.md`, and the release-version rules in `CLAUDE.md`.
- **Unchanged**: `docker/docker-compose.yaml`, `docker/data`, the `web/package.json` version (`0.0.0`), image naming, and environment variable names.
- **Local state**: Existing checkouts keep untracked leftovers that contributors move or delete by hand: root `node_modules/` and `dist/`, `apps/api/.env`, `apps/api/data`, `apps/api/dist`, the old bundle output in `apps/api/internal/webui/bundle/`, `apps/web/.env` and `apps/web/.env.local`, and `apps/web/node_modules` and `apps/web/dist`. With `apps/api/.gitignore` gone, some of them are no longer ignored. Contributors move `.env` files and any database they keep to the new locations, then delete `apps/` and `packages/` entirely.
