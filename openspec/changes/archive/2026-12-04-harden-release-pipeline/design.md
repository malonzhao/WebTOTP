# Design

## Context

See `proposal.md` for the motivation and `specs/release-publication/spec.md` for the required behavior. Facts that shape the approach:

- `ci.yml`'s `scope` job sets only `full=true` when called with `ref`. The `workflows`, `docs`, and `image` jobs check out without `ref`, so on a dispatch they would test the head of `main` instead of the release commit.
- The CI `image` job builds `linux/amd64` on `ubuntu-24.04`, loads it, and runs a smoke test with `curl` and `jq`. `build-images.yml` already builds each architecture natively (`ubuntu-24.04`, `ubuntu-24.04-arm`) and pushes by digest without a tag; `publish-release.yml` merges the digests into `vX.Y.Z` and promotes `latest`.
- `release.yml` jobs: `prepare` → `validate` (calls `ci.yml`) → `tag` → `build` → `publish`. `build` and `publish` use `!cancelled()` conditions that accept a skipped `tag` for the tag and dispatch paths.
- The archived design of `automate-release-on-version-bump` chose tag-before-build so a failed build leaves a tag for retries. In practice a build failure caused by the release commit itself burns the version, because the tag already points at a defective commit and the recovery path in `CLAUDE.md` requires the tag to be absent.
- GitHub keeps one pending run per concurrency group; a newer pending run cancels the older pending one.
- The push to `main` that merges a `VERSION` change also starts `ci.yml`; `classify-changes.cjs` counts `VERSION` as an image input, so that run includes the `amd64` smoke test, actionlint, and the script tests, but `release.yml` does not wait for it. The `workflows` job runs only when `.github/` files or image inputs change, and `web/.nvmrc` is not an image input yet.
- `release.yml` calls three local reusable workflows (`./.github/workflows/ci.yml`, `build-images.yml`, `publish-release.yml`), which cannot be pinned by SHA. The actionlint image is pinned to version `1.7.12` by tag. `publish-release.yml` already titles new releases with the tag alone.
- `go.mod` says `go 1.27.0` with no `toolchain` line; `setup-go` reads it, while the Dockerfile uses `golang:1.27-alpine` (latest patch). Node is `22.x` in CI and `node:22-alpine` in the Dockerfile.

## Goals / Non-Goals

**Goals:**

- Nothing is tagged until everything that will be published has been built and tested from the same commit on both architectures.
- Every third-party component in the pipeline is identified by an immutable reference, with automated update proposals.

**Non-Goals:**

- Signing images or generating SBOMs and provenance attestations (a possible follow-up).
- Changing release triggers or version rules.

## Decisions

### 1. Release validation enables every CI job on the release commit

When `inputs.ref` is set, `scope` outputs `full`, `docs`, `workflows`, and `image` as `true`. Every checkout in `ci.yml` uses `ref: ${{ inputs.ref || github.sha }}`. When `inputs.ref` is set, the `validate` aggregator also requires every job to succeed and treats a skipped job as a failure, so a later condition change cannot silently drop a check from release validation.

### 2. Native two-architecture smoke test in CI

The CI `image` job becomes a matrix over `amd64`/`ubuntu-24.04` and `arm64`/`ubuntu-24.04-arm`, each with its own build cache scope and the existing smoke test script. It runs whenever `image` is selected, in PRs and in release validation. The smoke test keeps logging in with the administrator password it configures through `ADMIN_PASSWORD`.

### 3. Build before tag

`release.yml` becomes `prepare` → `validate` → `build` → `tag` → `publish`. `build` needs `validate` and pushes by digest as today; nothing visible to users exists yet. `tag` needs `build` and keeps its idempotent create-or-verify logic. `publish` needs `tag` (success or skipped) and `build` (success, or skipped when the image already exists). The conditions keep `!cancelled()` and the existing-image reuse for retries.

A build failure leaves untagged digests in the registry, which are harmless, and no tag; the run can be re-run in full, or, if the release commit is defective, a fix is merged and the tag is created at the fixing commit through the documented recovery path. `CLAUDE.md` is updated to say so.

Alternative: keep tag-before-build and extend the recovery rules to allow moving a tag. Rejected; moving published tags is forbidden by the project rules.

### 4. Pinning and updates

- Every third-party `uses:` reference becomes `owner/repo@<40-hex SHA> # vX.Y.Z`. A test in `.github/scripts/` fails when a workflow references an action without a full SHA; references starting with `./` (the repository's own reusable workflows) are exempt.
- `FROM` lines in the Dockerfile use `image:tag@sha256:<digest>`. The actionlint image in `ci.yml` uses a digest.
- `.github/dependabot.yml` covers `github-actions` (`/`), `docker` (`/docker`), `gomod` (`/`), and `npm` (`/web`), weekly, with grouped minor and patch updates so routine bumps arrive as few PRs. The `docker` group excludes `golang` and `node`: their updates arrive as separate PRs, because each needs a manual commit that updates `go.mod`'s `toolchain` line or `web/.nvmrc` (decision 5), and grouping them would also block the unrelated distroless digest updates. Every ecosystem ignores major-version updates, so Dependabot proposes only minor and patch updates and digest refreshes; a major upgrade is planned as its own change.

### 5. Toolchain consistency

`go.mod` gains `toolchain go1.27.N` (the patch in use when implemented). The Dockerfile's build stage uses `golang:1.27.N-alpine@sha256:...`. `web/.nvmrc` holds the Node version used by the Dockerfile's web stage, and `setup-node` reads `node-version-file: web/.nvmrc`. A script `.github/scripts/check-toolchains.cjs`, run in the `workflows` job, fails when the Dockerfile's Go or Node version differs from `go.mod`'s `toolchain` or `web/.nvmrc`. `classify-changes.cjs` adds `web/.nvmrc` to the image inputs (`go.mod` already is one), so a change to either file runs the `workflows` job and the image build.

### 6. Permissions, concurrency, and classification

- `prepare` requests `contents: read` and `packages: read`.
- `ci.yml` adds `concurrency: { group: ${{ inputs.ref != '' && format('ci-release-{0}', github.run_id) || format('ci-{0}', github.event.pull_request.number || github.sha) }}, cancel-in-progress: ${{ github.event_name == 'pull_request' }} }`. The workflow-level concurrency of a called workflow also applies, and its `github` context belongs to the caller, so a plain `ci-<sha>` group would make release validation share a group with the push CI of the same merge commit and queue behind or replace it. Release validation therefore uses a group isolated by `run_id`.
- The release concurrency stays as it is. The run summary of `prepare` states the version and that a newer queued release would replace a waiting one. `CLAUDE.md` tells agents to check for cancelled release runs after merging several version bumps and to use the recovery path.
- `classify-changes.cjs` treats `doc` like `docs` and adds `test` to the known prefixes that do not force full validation for documentation-only diffs. Tests cover both.

### 7. Tag ruleset (needs confirmation)

The repository ruleset "Protect release tags" restricts updating (moving) and deleting `refs/tags/v*`, with repository administrators as the only bypass actors; without the deletion rule, a token with write access could delete a tag and recreate it elsewhere. The release workflow never updates or deletes tags. The ruleset does not restrict creation: a personal repository cannot make the GitHub Actions integration a bypass actor (the API returns 422), so a creation rule would also block the release workflow's `tag` job, which creates tags with `GITHUB_TOKEN`. Creating or changing the ruleset is a remote settings change; the task asks the user before applying it with `gh api`, and records the result either way.

## Risks / Trade-offs

- [ARM runners add time and cost to PRs that change image inputs] → The image job runs only when image inputs change, and the arm64 runner for public repositories has no extra charge.
- [Pinned SHAs go stale] → Dependabot proposes updates; the SHA test keeps references immutable. The actionlint image digest sits in a `run` step that Dependabot does not scan, so it is updated by hand.
- [A Dependabot PR bumping the `golang` or `node` image fails `check-toolchains.cjs`] → Intended: the PR needs a commit that updates `go.mod`'s `toolchain` line or `web/.nvmrc` to the same version before it can merge. `CLAUDE.md` says so.
- [Untagged digests from failed builds accumulate in the registry] → They are small and can be pruned; a cleanup policy is outside this change.
- [The automatic path cannot be exercised before merge] → Unit tests, actionlint, and a truth table of job conditions are recorded in the PR; the first real run after merge is monitored and recorded.

## Migration Plan

1. Merge with `VERSION` unchanged; verify that CI on the merge commit passes and no release starts.
2. At the next version bump, monitor the run and record that the tag appears only after both builds, both smoke tests ran in validation, and `latest` and the Release were published.
