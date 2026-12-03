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

## Decisions made during implementation

- `web/package.json` is renamed from `@webtotp/web` to `webtotp-web`, so that the 6.1 search for `@webtotp/` stays strict. The package is private, and the name appears only in the manifest and lockfile.
