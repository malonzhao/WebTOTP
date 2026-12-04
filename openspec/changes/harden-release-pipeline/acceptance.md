# Acceptance record

## Heads

- Base: `main` at `a809af8cd61e6a259b71c3aa515c9c795f31acc5` (push CI run 47353555142 passed).
- PR #23 head: `cec512df4c5d1e3fb75d086ef1e3585e7f4de5aa`, which superseded `2fe4a3de3a2a39bc3cf7571b989ded4a92c42d7d`.
- Merge: squash commit `96a4fb261c54fb04f0920e8cab1fbe1bef58f4f6`. Its tree `d1024055e296abc134d528762a425a702acc13ee` is identical to the PR head's, and its parent is `a809af8`.

## Local checks (task 5.1, on the content of `cec512d`)

- `node --test .github/scripts/*.test.cjs`: 93 passed, 0 failed.
- actionlint 1.7.12 with `-shellcheck=''`: the local binary and `rhysd/actionlint:1.7.12@sha256:b1934ee5f1c509618f2508e6eb47ee0d3520686341fec936f3b79331f9315667` both exit 0.
- `node .github/scripts/check-toolchains.cjs` passes. Setting `web/.nvmrc` to `22.23.4`, or `toolchain go1.27.3` in `go.mod`, made it fail. A temporary `docker/login-action@v3` reference made `pinned-actions.test.cjs` fail.
- `make lint` and `make test` pass. Go tests also pass with `-count=1`.
- `go build ./...` passes, and `go mod tidy` leaves `go.mod` and `go.sum` unchanged.
- A local `docker build -f docker/Dockerfile .` (amd64) succeeds.
- `openspec validate harden-release-pipeline --strict` passes.
- `git diff main -- VERSION` is empty.
- Truth tables of the job conditions in `release.yml` and `ci.yml` are recorded in the PR #23 description.

## PR CI (tasks 1.2, 1.3, 3.2, 5.2)

- Run 47361579965 on `2fe4a3d` ended `cancelled` when `cec512d` was pushed nine seconds later. This is the PR concurrency of task 1.3.
- Run 47361606096 on `cec512d`: `scope`, `application`, `workflows`, `docs`, `image (amd64, ubuntu-24.04)`, `image (arm64, ubuntu-24.04-arm)`, and `validate` passed.
  - Both image legs passed the native-architecture check and printed `Smoke test passed`.
  - Both legs built from `golang:1.27.4-alpine@sha256:70bd7ddea8b6…` and `node:22.23.5-alpine@sha256:1314fb30ec37…`.
- PR #23 was merged at 15:09:41Z, before this run completed (`validate` finished at 15:11:45Z). The required `validate` check was bypassed with administrator rights, so the pre-merge gate was not met at merge time. The run passed afterwards on a head whose tree equals the merge commit's.

## Dependabot (task 3.3)

No Dependabot configuration check appeared on PR #23. After the merge, all six `Dependabot Updates` runs on `main` succeeded (github_actions, docker, gomod, and npm) and opened update PRs #24–#37, which shows that GitHub accepted the configuration.

## Merge commit (task 5.3)

- Push CI run 47361725495 on `96a4fb2` passed every job, including both image legs.
- No `Release` run started for the branch or the merge commit, because `VERSION` is unchanged. The latest `Release` run is still 47124798076 for v1.2.0.

## Repository settings (task 4.1)

Ruleset `28756320` "Protect release tags" is active for `refs/tags/v*` with the `update` and `deletion` rules, and the repository admin role is its only bypass actor. Creating a variant with GitHub Actions as a bypass actor failed with HTTP 422, because a personal repository cannot use that actor.

## Still open

- The first automatic release with the new order is unexercised until the next `VERSION` bump; see the workflow follow-up in `tasks.md`.
- Dependabot PRs #24–#37 are mostly major-version upgrades and need individual review. #24 (`node` 26) fails `check-toolchains.cjs` by design until `web/.nvmrc` changes with it.
