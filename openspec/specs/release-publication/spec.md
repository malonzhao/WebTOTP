# release-publication Specification

## Purpose

Defines when a product version is published and what a published version consists of: the triggers, the version and validation checks, the remote tag, the container image, and the GitHub Release.

## Requirements

### Requirement: Publication waits for full validation
The system SHALL run the full CI validation on the release commit before it creates a tag, publishes an image tag, or creates a GitHub Release, and SHALL publish nothing when that validation fails. Full validation SHALL include the application checks, the workflow script tests and workflow lint, the documentation checks, and a build and smoke test of the image for both `linux/amd64` and `linux/arm64` on native runners.

#### Scenario: Validation fails on the release commit
- **WHEN** a push to `main` implies a new version and the full validation of that commit fails
- **THEN** the release run fails, and no tag, image, or GitHub Release is created for that version

#### Scenario: ARM64 image fails its smoke test
- **WHEN** a release commit's image builds for `amd64` but fails to build or to pass the smoke test on `arm64`
- **THEN** the release run fails during validation, and no tag, image tag, or GitHub Release is created

#### Scenario: Release run validates the workflows
- **WHEN** a release run validates its commit
- **THEN** the run's validation includes the workflow script tests and actionlint, and none of the validation jobs is skipped

### Requirement: An automatic release tags the validated commit
After validation succeeds and both architecture images of that commit have been built and pushed by digest, the system SHALL create the remote tag `vX.Y.Z` at the validated commit, before it publishes the version image tag and the GitHub Release. When the highest stable tag already points at the pushed commit, for example when the run is re-run, the system SHALL continue with that tag without changing it.

#### Scenario: Tag created after validation
- **WHEN** an automatic release for `2.2.0` passes validation and both images are built
- **THEN** the remote tag `v2.2.0` is created at the validated commit, and only afterwards are the image tag `v2.2.0` and the GitHub Release created

#### Scenario: Re-run after the tag was created
- **GIVEN** an automatic release created `v2.2.0` at commit C and then failed while publishing
- **WHEN** the same run is re-run in full
- **THEN** the run selects the existing `v2.2.0` at C instead of computing a higher version, the tag is left unchanged, and the run continues to publish

#### Scenario: Build fails before tagging
- **WHEN** an automatic release for `2.2.0` passes validation but pushing an architecture image fails
- **THEN** the run fails, no `v2.2.0` tag exists, and the version can be published later through the documented recovery path

### Requirement: An existing tag can be published again from main
The system SHALL let a maintainer start the release workflow manually on `main` for an existing remote tag. It SHALL reuse an image that is already published for that tag instead of rebuilding it, and SHALL NOT move the tag.

#### Scenario: Retry after a failed publication
- **GIVEN** `v1.3.0` exists and its image was published, but creating the GitHub Release failed
- **WHEN** a maintainer starts the release workflow on `main` with the tag `v1.3.0`
- **THEN** the existing image is reused, the GitHub Release `v1.3.0` is created, and the tag still points at the same commit

### Requirement: A published version has a two-architecture image and a GitHub Release
For each published version, the system SHALL provide the image tag `vX.Y.Z` for `linux/amd64` and `linux/arm64`, each built natively, and a GitHub Release for the tag. A GitHub Release created by the system after v1.2.0 SHALL be titled with the tag alone, such as `v1.3.0`; existing releases keep their titles. The system SHALL move the image tag `latest` and the latest-release mark to that version only when it is the highest stable version.

#### Scenario: Newest version
- **WHEN** `v1.3.0` is published and it is the highest stable version
- **THEN** the image `v1.3.0` lists `amd64` and `arm64`, `latest` resolves to the same digest, and the GitHub Release `v1.3.0` is titled `v1.3.0` and is marked latest

#### Scenario: Older version published again
- **GIVEN** `v1.4.0` is the latest release
- **WHEN** `v1.3.0` is published again through a manual retry
- **THEN** `latest` and the latest-release mark stay on `v1.4.0`

### Requirement: Releases run one at a time
The system SHALL run at most one release at a time and SHALL NOT cancel a release that is already running. At most one further release SHALL wait; when another is queued behind it, the waiting one is replaced, and the replaced run SHALL end as cancelled without publishing anything.

#### Scenario: Two version changes merged in quick succession
- **WHEN** two `fix/` PRs are merged in quick succession after `v2.1.0`
- **THEN** the release for the second merge starts only after the first has finished, and computes its version from the tag the first created

#### Scenario: Three releases queued
- **GIVEN** the highest stable tag is `v2.1.0` and a release is running for a `fix/` merge
- **WHEN** a `feat/` PR and then a `fix/` PR are merged while it runs
- **THEN** the run for the `feat/` merge ends as cancelled, and the remaining run publishes `v2.2.0` covering both PRs

### Requirement: Merges that imply a bump publish automatically
When a push to `main` brings in at least one merged PR whose bump level is not none since the highest stable remote tag, the system SHALL publish the next version from the pushed commit without any further manual step.

#### Scenario: Feature PR merged
- **GIVEN** the highest stable tag is `v2.0.0` and no PR has been merged since it
- **WHEN** a PR from `feat/edit-notes` is merged into `main`
- **THEN** a release run publishes `v2.1.0` from the merge commit: the remote tag `v2.1.0` points at that commit, and the image `v2.1.0` and the GitHub Release `v2.1.0` exist

#### Scenario: Fix PR merged
- **GIVEN** the highest stable tag is `v2.1.0`
- **WHEN** a PR from `fix/countdown-drift` is merged into `main`
- **THEN** `v2.1.1` is published from the merge commit

### Requirement: Merges that imply no bump do not publish
The system SHALL NOT create a tag, image tag, or GitHub Release for a push to `main` when every PR merged since the highest stable tag has bump level none, or when no PR was merged since that tag.

#### Scenario: Documentation PR merged
- **GIVEN** the highest stable tag is `v2.1.1`
- **WHEN** a PR from `doc/clarify-setup` is merged into `main`
- **THEN** the release run ends without publishing, and no `v2.1.2`, `v2.2.0`, or `v3.0.0` tag exists

#### Scenario: Commit pushed without a PR
- **WHEN** a commit that is not associated with any merged PR is pushed to `main`
- **THEN** that commit does not raise the bump level, and nothing is published unless a PR merged since the highest stable tag implies a bump

### Requirement: Each merged PR has one bump level
The system SHALL assign each merged PR a bump level of major, minor, patch, or none. A `release:major`, `release:minor`, `release:patch`, or `release:none` label SHALL decide the level. Without such a label, a title starting with `BREAKING` SHALL be major. Otherwise the head branch prefix SHALL decide: `feat/` is minor; `fix/`, `refactor/`, `build/`, `deps/`, and `dependabot/` are patch; any other prefix is none.

#### Scenario: Breaking fix
- **WHEN** a PR from `fix/validate-secrets` titled `BREAKING (API): Validate binding secrets` is merged
- **THEN** its bump level is major

#### Scenario: Label overrides the branch
- **WHEN** a PR from `feat/new-dialog` labelled `release:none` is merged
- **THEN** its bump level is none

#### Scenario: Label overrides a breaking title
- **WHEN** a PR titled `BREAKING (API): Drop a field` labelled `release:minor` is merged
- **THEN** its bump level is minor

#### Scenario: Dependabot update
- **WHEN** a Dependabot PR from `dependabot/npm_and_yarn/web/vite-7.1.0` is merged
- **THEN** its bump level is patch

#### Scenario: Conflicting labels
- **WHEN** a merged PR carries both `release:minor` and `release:none`
- **THEN** the release run fails before creating anything, with a message naming the PR and its conflicting labels

### Requirement: The next version follows the highest bump since the latest tag
The system SHALL compute the next version from the highest stable `vX.Y.Z` remote tag whose commit the pushed commit contains, and the highest bump level among the PRs merged into `main` after that tag up to the pushed commit: major gives `v(X+1).0.0`, minor gives `vX.(Y+1).0`, patch gives `vX.Y.(Z+1)`. With no such tag, the base SHALL be `0.0.0`. When PR information cannot be read, the run SHALL fail before creating anything.

#### Scenario: Mixed PRs since the latest tag
- **GIVEN** the highest stable tag is `v2.1.1`, and since then a `fix/` PR and then a `feat/` PR were merged and neither was released
- **WHEN** the release run for the later merge computes the version
- **THEN** the version is `v2.2.0`, and its GitHub Release covers both PRs

#### Scenario: Pull request lookup fails
- **WHEN** the release run cannot read the PRs associated with the commits since the latest tag
- **THEN** the run fails with a message naming the failed lookup, and no tag, image tag, or GitHub Release is created

#### Scenario: Merge commit not yet linked to its PR
- **GIVEN** the pushed commit's subject ends with `(#61)` and PR #61 was merged as that commit
- **WHEN** the lookup of PRs associated with the pushed commit returns none at first
- **THEN** the run retries and confirms PR #61 directly, uses its bump level, and fails rather than treating the commit as having no PR when PR #61 cannot be confirmed

#### Scenario: Stable tag outside the pushed history
- **GIVEN** `v2.1.1` is on `main` and the remote tag `v2.3.0` points at a commit that `main` does not contain
- **WHEN** a `fix/` PR is merged into `main`
- **THEN** the base is `v2.1.1`, and because the computed `v2.1.2` does not collide with an existing tag the run publishes `v2.1.2`

#### Scenario: Re-run of a run already covered by a newer release
- **GIVEN** the run for a `fix/` merge M1 failed, and the run for a later `feat/` merge published `v2.1.0` at a commit that contains M1
- **WHEN** the run for M1 is re-run in full
- **THEN** it ends without publishing, naming `v2.1.0` as covering M1, and no `v2.0.1` tag is created

#### Scenario: Computed tag already exists elsewhere
- **GIVEN** the base is `v2.1.1` and the remote tag `v2.2.0` points at a commit outside the pushed history
- **WHEN** the release run computes `v2.2.0`
- **THEN** the run fails before validation with a message that `v2.2.0` already exists on another commit, and nothing is published

### Requirement: An automatic release refuses an unpublished base tag
When the base tag of a push to `main` does not point at the pushed commit and has no GitHub Release, the system SHALL fail the release run before creating anything, with a message naming that tag and how to publish it.

#### Scenario: Recovery tag replaced by a later merge
- **GIVEN** a maintainer created the remote tag `v2.2.0` on `main`, and its tag run was replaced while waiting, so `v2.2.0` has no GitHub Release
- **WHEN** a `doc/` PR is merged into `main`
- **THEN** the release run fails naming `v2.2.0` and the manual dispatch that publishes it, instead of ending with nothing to release

### Requirement: Release builds carry the published version
The system SHALL build the published images with the computed version as the application version, so that the binary in image `vX.Y.Z` reports `X.Y.Z`. A local `make build` SHALL derive the version from the nearest stable tag, or report `dev` when no tag is reachable; an image build without a version argument SHALL report `dev`.

#### Scenario: Version in the published image
- **WHEN** `v2.2.0` is published
- **THEN** the application in image `v2.2.0` reports version `2.2.0`

#### Scenario: Local build without tags
- **WHEN** a contributor builds from a checkout that has no reachable `v*` tag
- **THEN** the build succeeds and the application reports version `dev`

### Requirement: A pushed tag higher than every release publishes that tag
When a stable `vX.Y.Z` tag is pushed to the remote, the system SHALL publish it only if the tagged commit belongs to `main` and `vX.Y.Z` is higher than every other stable tag.

#### Scenario: Recovery tag on main
- **GIVEN** the highest stable tag is `v2.1.1`
- **WHEN** a maintainer creates the remote tag `v2.2.0` at a `main` commit, and no automatic release created that tag
- **THEN** a release run validates, builds, and publishes `v2.2.0`

#### Scenario: Tag not higher than the latest release
- **GIVEN** the highest other stable tag is `v2.2.0`
- **WHEN** the remote tag `v2.1.5` is created at a `main` commit
- **THEN** the release run fails before building, and nothing is published

#### Scenario: Tag outside main
- **WHEN** the remote tag `v2.3.0` is created at a commit that `main` does not contain
- **THEN** the release run fails before building, and nothing is published

### Requirement: PRs of a replaced release run are published later
When a waiting run for a push to `main` is replaced, the system SHALL publish its PRs through a later run for a push to `main`, which covers every PR merged since the latest tag. When a tag push or manual run replaced it, those PRs SHALL be published by the next push to `main` or by a full re-run of the replaced run.

#### Scenario: Main run replaced by a manual retry
- **GIVEN** a run for a `feat/` merge is waiting and a maintainer starts a manual run for an existing tag, which replaces it
- **WHEN** the replaced run is re-run in full, or the next PR is merged into `main`
- **THEN** that run includes the `feat/` PR in its computed version
