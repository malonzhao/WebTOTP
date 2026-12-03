## Why

Merging into `main` does not publish anything: a release starts only when someone creates a remote `vX.Y.Z` tag, so every release needs a separate manual step after the version-preparation PR has merged. The version is already decided and reviewed in that PR through the root `VERSION` file, so merging it can start the release directly. The first release from the new layout, `v1.2.0`, was still published by creating its tag by hand.

## What Changes

- `release.yml` also starts when a push to `main` changes `VERSION`. It reads the version from `VERSION`, checks that it is a stable `X.Y.Z`, that no `vX.Y.Z` tag exists on another commit, and that it is higher than every existing stable release tag. It then runs the existing full validation on that commit, creates the remote `vX.Y.Z` tag at that commit, and builds and publishes as today.
- Pushes to `main` that do not change `VERSION` keep running only CI.
- A `VERSION` that is malformed, already released on another commit, or not higher than the latest release fails the run with a message that names the reason. No tag, image, or GitHub Release is created.
- The existing entry points stay: a remote tag push publishes that tag, and a manual dispatch on `main` retries an existing tag.
- The version decisions move into a tested script under `.github/scripts/`, run by the existing `workflows` CI job.
- GitHub Releases are titled with the tag alone, such as `v1.3.0`, instead of `Release v1.3.0`, on every release path. Releases that already exist keep their titles.
- **BREAKING (release process)**: merging a PR that changes `VERSION` publishes a release. Agents no longer create release tags by hand for a normal release. The release rules in `CLAUDE.md` change accordingly; creating a tag through the API remains only as a recovery path.

## Non-goals

- No automatic version bumps, changelog generation, or third-party release tooling.
- No new secrets: the workflow uses its own `GITHUB_TOKEN`.
- No change to image naming, platforms, release notes, or the promotion of `latest`. GitHub Release creation changes only in its title.
- No retroactive release: `v1.2.0` is already published, and merging this change does not release anything by itself.

## Capabilities

### New Capabilities

- `release-publication`: when and how a product version is published (triggers, version checks, validation gate, remote tag, multi-architecture image, GitHub Release, and retries).

### Modified Capabilities

None.

## Impact

- **Workflows**: `.github/workflows/release.yml` gains the `main` trigger, version checks, and a tag job. `publish-release.yml` changes only the release title. `build-images.yml` and `ci.yml` stay unchanged.
- **Scripts and tests**: a new release-version script with tests under `.github/scripts/`, picked up by `node --test .github/scripts/*.test.cjs`.
- **Documentation**: the release sections of `CLAUDE.md`.
- **Repository settings**: none required. `main` branch protection, which requires `validate` with up-to-date branches, is already in place. The tag job requests `contents: write` for itself; the repository's default token permission stays read-only.
- **Acceptance**: unit tests and actionlint in the PR. The first real automated run happens at the next version bump and is verified then.
