## Why

A release currently starts only when a merge into `main` changes the root `VERSION`, so publication depends on someone remembering to bump it. After v1.2.0, thirteen PRs, including three breaking API changes, were merged without any release until a separate version PR (#54) published v2.0.0. The maintainer wants every merge that changes the product to publish automatically, with the version derived from what was merged.

## What Changes

- **BREAKING (release process)**: every push to `main` runs the release decision. The next version is computed from the highest stable remote tag and the PRs merged since that tag; the root `VERSION` file no longer triggers or names a release.
- Each merged PR maps to a bump level, and a release uses the highest level among the PRs since the latest tag:
  - a `release:major`, `release:minor`, `release:patch`, or `release:none` label overrides everything else;
  - otherwise a title starting with `BREAKING` is major;
  - otherwise the head branch prefix decides: `feat/` is minor; `fix/`, `refactor/`, `build/`, `deps/`, and `dependabot/` are patch; every other prefix, including `doc/`, `docs/`, `test/`, `chore/`, and `ci/`, publishes nothing.
- Commits pushed to `main` without a PR do not affect the bump level.
- **BREAKING (repository)**: the root `VERSION` file is removed. Remote stable tags are the only version source. Release builds receive the computed version as a build argument; local builds derive it from `git describe` and fall back to `dev`.
- The tag-push and manual-dispatch recovery paths stop reading `VERSION`. A pushed tag publishes when it is a stable tag on a `main` commit that is higher than every other stable tag; a dispatch republishes an existing tag.
- Validation, the two-architecture build, tag creation after both builds, publication, the one-at-a-time queue, and the tag protection ruleset stay as they are.
- `CLAUDE.md`, `CONTRIBUTING.md`, `CONTRIBUTING.zh-CN.md`, and the `Makefile` are updated to the tag-based version source and the labelling rules.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `release-publication`: releases are triggered by merges whose PRs imply a bump instead of by `VERSION` changes; the version is computed from tags and PR metadata; the version checks, the tag-push path, and the manual path no longer depend on `VERSION`.

## Impact

- Workflows and scripts: `.github/workflows/release.yml` (trigger, `prepare` permissions and outputs), `.github/workflows/build-images.yml` and `.github/workflows/ci.yml` (version source for the image build), `.github/scripts/release-version.cjs` and its tests, `.github/scripts/classify-changes.cjs` and its tests (no `VERSION` file).
- Build: the `Makefile` stops reading `VERSION`; `docker/Dockerfile` keeps its `VERSION` build argument defaulting to `dev`.
- Repository: the root `VERSION` file and the `release:*` labels on GitHub (four labels to create).
- Documentation and rules: `CLAUDE.md` sections on the version source and the release sequence, `CONTRIBUTING.md`, `CONTRIBUTING.zh-CN.md`.
- Process: every `feat/`, `fix/`, `refactor/`, and Dependabot merge publishes a version without a separate version PR; merging such a PR becomes a release action that needs release authorization.
