# Contributing to WebTOTP

English | [简体中文](CONTRIBUTING.zh-CN.md)

This guide covers the local workflow from a fresh clone to a merged pull request. Update the English and Simplified Chinese editions together.

## 1. Prerequisites

| Tool | Version | Pinned in |
| --- | --- | --- |
| Go | 1.27.4 | `go.mod` (`toolchain`) |
| Node.js | 22.23.5 | `web/.nvmrc` |
| npm, make, git | any recent version | — |
| Docker | optional, for testing the image | `docker/Dockerfile` |
| GitHub CLI (`gh`) | optional, for opening PRs | — |

With nvm, run `nvm use` inside `web/` to pick up the pinned Node.js version.

## 2. Get the code

```bash
# Contributors without write access: fork on GitHub first, then clone the fork
git clone https://github.com/<you>/WebTOTP.git
cd WebTOTP
git remote add upstream https://github.com/malonzhao/WebTOTP.git
```

## 3. Set up the environment (once)

```bash
make deps              # npm --prefix web ci + go mod download
cp .env.example .env   # skip if .env already exists
```

Edit `.env` in the repository root:

- `ENCRYPTION_KEY`: exactly 32 bytes, e.g. `openssl rand -hex 16`.
- `JWT_SECRET` and `JWT_REFRESH_SECRET`: at least 32 bytes each and different from each other; run `openssl rand -hex 32` once for each.
- `DATABASE_URL`: a writable local SQLite path. Relative paths resolve against the repository root.
- `ADMIN_PASSWORD` (optional, at least 12 characters): the password of the `admin` account created with a new database. When unset, a generated password is logged once at startup.

The server refuses to create a new database while any secret still holds a `CHANGE_ME_` value. `.env` is ignored by git; never commit it. Optional dev-server settings go in `web/.env` (see `web/.env.example`).

## 4. Run locally

```bash
make dev
```

- Web: <http://localhost:5173> (open this one; it forwards `/api` to the API)
- API: <http://localhost:8080>

Sign in as `admin`. If port 8080 is taken, set `PORT` in `.env` and point the dev server at it, e.g. `VITE_API_PROXY_TARGET=http://localhost:8081` in `web/.env`. To use another device on your network, set `VITE_DEV_HOST=0.0.0.0`.

To run the services separately, use `make dev-api` and `make dev-web`.

## 5. Develop on a branch

Start from the latest `main`, never commit to `main` directly:

```bash
git switch main
git pull upstream main          # or origin main if you cloned the main repository
git switch -c feat/<short-name>
```

| Prefix | Use for | Release when merged |
| --- | --- | --- |
| `feat/` | new features or behavior changes | minor |
| `fix/` | bug fixes | patch |
| `refactor/` | restructuring without behavior changes | patch |
| `test/` | tests only | none |
| `doc/` | documentation only | none |
| `chore/` | tooling, dependencies, maintenance | none |

Keep one purpose per branch. Do not use `codex/*` branches.

Every merge into `main` may publish a release. The version comes from the latest release tag and the PRs merged since it: a PR title starting with `BREAKING` makes a major release, otherwise the branch prefix decides as in the table, `build/`, `deps/`, and Dependabot's `dependabot/` branches publish a patch release, and any other prefix publishes nothing. The maintainer can override a PR's level with exactly one of the labels `release:major`, `release:minor`, `release:patch`, or `release:none`.

Changes to user-visible behavior or the API are planned with [OpenSpec](https://github.com/Fission-AI/OpenSpec): the proposal, design, delta specs, and tasks live in `openspec/changes/<name>/`, and the archived result updates `openspec/specs/`. Small fixes and documentation changes do not need a change proposal.

## 6. Conventions

- **Formatting and lint**: Go code must pass `gofmt` and `go vet`; web code must pass ESLint with zero warnings. `npm --prefix web run lint:fix` fixes what it can.
- **Dependencies**: discuss new dependencies in the issue or PR first, and commit the updated `go.sum` or `web/package-lock.json` with them.
- **Toolchains**: when changing the Go or Node.js version, update `go.mod`, `web/.nvmrc`, and the `docker/Dockerfile` base images together; CI fails when they differ.
- **Versions**: the version comes only from release tags; do not add a version file or bump a version in the source, and keep `web/package.json` at `0.0.0`. `make build` stamps the nearest `v*` tag, or `dev` when no tag is reachable.
- **Docs**: when you change behavior described in `README.md`, update `README.zh-CN.md` in the same PR.
- **Secrets**: never commit `.env`, databases, or real TOTP secrets. Test fixtures belong in `testdata/`.

## 7. Verify before pushing

Run the same checks as CI from the repository root:

```bash
make lint    # go vet, gofmt check, ESLint
make test    # go test ./... and the web tests
make build   # web build, embedded bundle, bin/webtotp
```

Also, as relevant to your change:

- **Run the built binary**: `./bin/webtotp` serves the API and the embedded web app on port 8080.
- **Fuzz a parser**: `go test -run '^$' -fuzz '^FuzzParseDotEnv$' -fuzztime 30s ./internal/config/` (one target at a time; failing inputs land in `testdata/fuzz/` and run with `go test` afterwards).
- **Docker image** (for changes under `docker/`, dependency or toolchain files): `docker build -f docker/Dockerfile -t webtotp:dev .` (the image reports version `dev`)
- **UI changes**: exercise the affected pages in a browser, including keyboard navigation, narrow and wide screens, and both light and dark themes.

## 8. Commit and open a pull request

- Write commit messages and PR titles in English. Use a short imperative subject (e.g. `Fix the countdown drifting after the tab wakes up`) and explain why in the body. Prefix the subject with `BREAKING (API):` when an API change is incompatible.
- Push the branch and open a PR against `main`:

```bash
git push -u origin feat/<short-name>
gh pr create --base main
```

The PR description should include:

1. **What and why**: the problem and the change.
2. **Acceptance criteria and results**: the observable behavior you checked, including failure paths and affected existing behavior.
3. **Tested head SHA** and the checks you ran (`make lint`, `make test`, `make build`, others).
4. **Manual or browser observations**, if any.
5. **Limitations**: scenarios you did not test and why.

CI runs on every PR; the required check is `validate`. If `main` moves on before the merge, merge it into your branch and rerun the affected checks. Releases, tags, and the `release:*` PR labels are handled by the maintainer; contributors never create or push tags.

## 9. Clean up

After the PR is merged:

```bash
git switch main
git pull upstream main
git branch -D feat/<short-name>   # -D because PRs are squash-merged
make clean     # optional: remove bin/, web/dist, and the embedded bundle
```
