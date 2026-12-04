# release-publication Specification

## Purpose

Defines when a product version is published and what a published version consists of: the triggers, the version and validation checks, the remote tag, the container image, and the GitHub Release.

## Requirements

### Requirement: Merging a version change into main publishes that version
When a push to `main` changes the root `VERSION` file, the system SHALL publish the version that `VERSION` names, from the pushed commit, without any further manual step.

#### Scenario: Version-preparation PR merged
- **GIVEN** the latest stable release is `v1.2.0` and no `v1.3.0` tag exists
- **WHEN** a PR that changes `VERSION` to `1.3.0` is merged into `main`
- **THEN** a release run starts for the merge commit, and after it succeeds the remote tag `v1.3.0` points at that commit, the image `v1.3.0` and the GitHub Release `v1.3.0` exist

### Requirement: Other pushes to main do not publish
The system SHALL NOT start a release for a push to `main` that leaves `VERSION` unchanged.

#### Scenario: Feature merged without a version change
- **WHEN** a PR that does not touch `VERSION` is merged into `main`
- **THEN** only CI runs for the merge commit, and no tag, image, or GitHub Release is created

### Requirement: An automatic release requires a new, higher stable version
The system SHALL fail an automatic release, before creating anything, when `VERSION` is not exactly `X.Y.Z` with a trailing newline at most, when a `vX.Y.Z` tag already exists on another commit, or when `X.Y.Z` is not higher than every existing stable `v*` tag. The failure message SHALL name the reason.

#### Scenario: Malformed version
- **WHEN** a push to `main` changes `VERSION` to `1.3` or to `1.3.0` followed by a space
- **THEN** the release run fails with a message that the version is not a stable `X.Y.Z`, and no tag, image, or GitHub Release is created

#### Scenario: Version already released
- **GIVEN** `v1.2.0` points at an earlier commit
- **WHEN** a push to `main` changes `VERSION` to `1.2.0`
- **THEN** the release run fails with a message that `v1.2.0` already exists on another commit, and nothing is published

#### Scenario: Version lower than the latest release
- **GIVEN** the highest stable tag is `v1.2.0`
- **WHEN** a push to `main` changes `VERSION` to `1.1.5`
- **THEN** the release run fails with a message that `1.1.5` is not higher than `1.2.0`, and nothing is published

### Requirement: Publication waits for full validation
The system SHALL run the full CI validation on the release commit before it creates a tag, publishes an image tag, or creates a GitHub Release, and SHALL publish nothing when that validation fails. Full validation SHALL include the application checks, the workflow script tests and workflow lint, the documentation checks, and a build and smoke test of the image for both `linux/amd64` and `linux/arm64` on native runners.

#### Scenario: Validation fails on the release commit
- **WHEN** a push to `main` changes `VERSION` to a new version and the full validation of that commit fails
- **THEN** the release run fails, and no tag, image, or GitHub Release is created for that version

#### Scenario: ARM64 image fails its smoke test
- **WHEN** a release commit's image builds for `amd64` but fails to build or to pass the smoke test on `arm64`
- **THEN** the release run fails during validation, and no tag, image tag, or GitHub Release is created

#### Scenario: Release run validates the workflows
- **WHEN** a release run validates its commit
- **THEN** the run's validation includes the workflow script tests and actionlint, and none of the validation jobs is skipped

### Requirement: An automatic release tags the validated commit
After validation succeeds and both architecture images of that commit have been built and pushed by digest, the system SHALL create the remote tag `vX.Y.Z` at the validated commit, before it publishes the version image tag and the GitHub Release. When that tag already points at the same commit, for example when the run is re-run, the system SHALL continue without changing the tag.

#### Scenario: Tag created after validation
- **WHEN** an automatic release for `1.3.0` passes validation and both images are built
- **THEN** the remote tag `v1.3.0` is created at the validated commit, and only afterwards are the image tag `v1.3.0` and the GitHub Release created

#### Scenario: Re-run after the tag was created
- **GIVEN** an automatic release created `v1.3.0` at commit C and then failed while publishing
- **WHEN** the same run is re-run in full
- **THEN** the version check accepts the existing `v1.3.0` at C, the tag is left unchanged, and the run continues to publish

#### Scenario: Build fails before tagging
- **WHEN** an automatic release for `1.3.0` passes validation but pushing an architecture image fails
- **THEN** the run fails, no `v1.3.0` tag exists, and the version can be published later through the documented recovery path

### Requirement: A pushed tag publishes that tag
When a stable `vX.Y.Z` tag is pushed to the remote, the system SHALL publish it only if the tagged commit belongs to `main` and its `VERSION` contains `X.Y.Z`.

#### Scenario: Tag matching VERSION
- **WHEN** a maintainer creates the remote tag `v1.3.0` at a `main` commit whose `VERSION` is `1.3.0`, and no automatic release created that tag
- **THEN** a release run validates, builds, and publishes `v1.3.0`

#### Scenario: Tag not matching VERSION
- **WHEN** the remote tag `v1.3.1` is created at a commit whose `VERSION` is `1.3.0`
- **THEN** the release run fails before building, and nothing is published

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
- **WHEN** `VERSION` changes to `1.3.0` and then to `1.3.1` in two quick merges
- **THEN** the release of `1.3.1` starts only after the release of `1.3.0` has finished

#### Scenario: Three releases queued
- **WHEN** a release is running and two more release runs are queued, first for `1.3.1` and then for `1.3.2`
- **THEN** the run for `1.3.1` ends as cancelled, no `v1.3.1` tag is created, and `1.3.2` is released after the running release finishes
