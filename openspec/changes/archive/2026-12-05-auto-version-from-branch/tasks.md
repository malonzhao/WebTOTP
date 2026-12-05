## 1. Version decision script

- [x] 1.1 Add `levelOf({labels, title, branch})` and `nextVersion(base, levels)` to `.github/scripts/release-version.cjs` (label override, conflicting labels fail, `BREAKING` title, branch prefix table, `0.0.0` base without tags) and verify with new cases in `release-version.test.cjs` covering every scenario of "Each merged PR has one bump level" and "The next version follows the highest bump since the latest tag"; `node --test .github/scripts/*.test.cjs` passes
- [x] 1.2 Replace the `main` branch of `readInputs`/`decide`: find the highest stable tag, list `--first-parent` commits since it, fetch each commit's merged PRs through the GitHub API (failing on any lookup error), take the highest level, select the existing tag when it already points at HEAD, and write per-PR levels to the step summary; restrict the base to tags in HEAD's history, fail on a computed tag that exists elsewhere or a base tag without a GitHub Release, and confirm HEAD's `(#N)` PR directly when the commit lookup is still empty; verify with tests that stub the PR lookup for the mixed-range, no-PR, none-only, re-run, lookup-failure, outside-tag, collision, unpublished-base, and unlinked-HEAD cases, plus an integration test running the real entry point against a temporary repository and a stub `gh`
- [x] 1.3 Change the tag and dispatch branches to drop the `VERSION` match: tag push requires a stable tag on `origin/main` that is higher than every other stable tag, dispatch requires an existing stable tag on `origin/main`; verify with tests for the recovery-tag, lower-tag, and outside-main scenarios

## 2. Workflows and build

- [x] 2.1 In `release.yml`, remove the `paths: [VERSION]` filter from the push trigger, give `prepare` `pull-requests: read` and the `GH_TOKEN`/repository environment the script needs, and pass the computed version to `build-images.yml`; verify with actionlint and by reading the job graph
- [x] 2.2 Make `build-images.yml` take the version as an input instead of reading `VERSION`, and make the CI image job and `classify-changes.cjs` stop reading `VERSION` (CI images report `dev`); update `classify-changes.test.cjs` and verify `node --test .github/scripts/*.test.cjs` and actionlint pass
- [x] 2.3 Delete the root `VERSION`, make the `Makefile` derive `APP_VERSION` from `git describe --tags --match 'v[0-9]*' --exclude 'v*-*' --abbrev=0` without the `v`, falling back to `dev`; verify `make build` then `bin/webtotp` reports `2.0.0` on the current checkout and `dev` in a clone without tags, and `make lint`, `make test` pass

## 3. Rules and documentation

- [x] 3.1 Rewrite the `CLAUDE.md` sections on the release sequence, the version source and maintenance, and the remote-only tag recovery path for the tag-based, label-driven model (merging a bump-implying PR is a release action; `release:*` labels replace `chore/prepare-v<version>`); verify by checking every `VERSION` mention in `CLAUDE.md` is gone or intentional and no rule contradicts `specs/release-publication/spec.md`
- [x] 3.2 Update `CONTRIBUTING.md` and `CONTRIBUTING.zh-CN.md` (version source, the Docker build command, how branch prefix and labels decide a release); verify both files say the same thing and the documented `docker build` command runs

## 4. Repository setup and integration

- [x] 4.1 Create the repository labels `release:major`, `release:minor`, `release:patch`, `release:none` with `gh label create`; verify with `gh label list`
- [x] 4.2 Run `openspec validate auto-version-from-branch --strict`, `make lint`, `make test`, `make build`, and the full workflow script tests on the final head, and confirm PR CI `validate` passes; record the SHA and results in the PR

## Workflow follow-up

- Open the PR from a `chore/` branch (or label it `release:none`) so merging it publishes nothing; after merging, confirm the Release run for the merge commit ends in `prepare` with a "nothing to release" notice.
- Archive the change per `CLAUDE.local.md` before pushing, then verify the first `feat/` or `fix/` merge afterwards publishes the expected next version with tag, Release, both architectures, and `latest`.
