# Tasks

## 1. CI validation scope

- [x] 1.1 Make `scope` output all categories as `true` when `inputs.ref` is set, and pass `ref: ${{ inputs.ref || github.sha }}` to every checkout in `ci.yml`. Verify with actionlint 1.7.12 (`-shellcheck=''`) and by reading the job graph of a `workflow_call` truth table recorded in the PR.
- [ ] 1.2 Turn the `image` job into a native `amd64`/`arm64` matrix with per-architecture cache scopes and the existing smoke test. Verify on the PR that both matrix legs run and pass.
- [ ] 1.3 Add PR concurrency to `ci.yml` per design decision 6. Verify with actionlint and by pushing two commits to the PR in quick succession, recording that the first run was cancelled.
- [x] 1.4 Teach `classify-changes.cjs` the `doc` and `test` prefixes, with tests. Verify with `node --test .github/scripts/*.test.cjs`.

## 2. Release order

- [x] 2.1 Reorder `release.yml` to `prepare` → `validate` → `build` → `tag` → `publish` with conditions per design decision 3, and set `prepare` permissions to `contents: read`, `packages: read`. Verify with actionlint and a truth table covering the `main`, tag, and dispatch paths with build success, failure, and existing image, recorded in the PR.
- [x] 2.2 Update the release sections of `CLAUDE.md`: the new order in step 6 of the standard sequence and in the `release.yml` entry-point description, that a failed build leaves no tag, the recovery path for a failed build, checking for cancelled release runs after several version bumps, that a `VERSION` change merged together with more than 300 changed files may not start a release (use a separate `chore/prepare-v<version>` PR), and the tag ruleset of design decision 7. Verify that the described order matches `release.yml` and that no rule describes tag-before-build.

## 3. Supply chain

- [x] 3.1 Pin every third-party action to a full commit SHA with a version comment, and add `.github/scripts/pinned-actions.test.cjs` that fails on any unpinned `uses:` except local `./` references. Verify with `node --test .github/scripts/*.test.cjs` and actionlint.
- [ ] 3.2 Pin the Dockerfile base images and the actionlint image by digest, keeping the tags as documentation. Verify with a local `docker build -f docker/Dockerfile .` and with the CI image job.
- [ ] 3.3 Add `.github/dependabot.yml` per design decision 4. Verify that GitHub's Dependabot configuration check on the PR reports no errors.
- [x] 3.4 Add the `toolchain` line to `go.mod`, `web/.nvmrc`, `node-version-file` in CI, matching versions in the Dockerfile, `check-toolchains.cjs` run by the `workflows` job, and `web/.nvmrc` as an image input in `classify-changes.cjs`, with tests. Verify with `node --test .github/scripts/*.test.cjs`, `go build ./...`, and a deliberate mismatch that makes the check fail locally.

## 4. Repository settings (needs confirmation)

- [x] 4.1 Ask the user whether to create a ruleset that protects `refs/tags/v*` per design decision 7. If confirmed, create it with `gh api` and record its id; if declined, record the decision in the PR. Verify by reading the rulesets with `gh api repos/{owner}/{repo}/rulesets`. A personal repository cannot make GitHub Actions a bypass actor, so the ruleset restricts updating and deleting, not creating.

## 5. Integration checks and pull request

- [x] 5.1 Run `node --test .github/scripts/*.test.cjs`, actionlint 1.7.12 with `-shellcheck=''`, `make lint`, `make test`, and `openspec validate harden-release-pipeline --strict` on the final local head. Verify that all pass and that `git diff --stat main` leaves `VERSION` unchanged.
- [ ] 5.2 After the user confirms the push, push `chore/harden-release-pipeline` based on the verified stable `main`, open a PR with `gh` whose body records the background, scope, base and head SHAs, the truth tables, the evidence from groups 1–5, and remaining limitations (the automatic path runs only at the next version bump). Verify that PR CI `validate` passes on that head, including both image legs, and that no `Release` run started.
- [ ] 5.3 After the user merges, verify that CI passes on the merge commit and that no `Release` run started, because `VERSION` is unchanged.

## Workflow follow-up

- At the next PR that changes `VERSION`, monitor the first release with the new order and record: validation ran every job on both architectures, the tag appeared only after both builds, and the image, `latest`, and the GitHub Release were published.
- Archive this change after that verification, unless the user chooses to archive earlier and track the verification separately.
