## Why

The release pipeline publishes less-tested code than its spec and `CLAUDE.md` claim:

- **Release validation is not full.** When `release.yml` calls `ci.yml` with a release commit, only `full` is set, so the `workflows`, `docs`, and `image` jobs are skipped. The release's own validation therefore runs no image smoke test, actionlint, or workflow script tests. The push CI that the same merge starts runs them, but only for `amd64`, and the release does not wait for it before tagging.
- **ARM64 is first built after tagging.** The CI image job builds only `amd64`, and the release creates the tag before either image is built. A Dockerfile or ARM-specific defect leaves a tag without a release, and the documented recovery path does not cover that case.
- **The supply chain is not pinned.** Every action is referenced by a moving major tag, including `docker/login-action` in a job that can push `latest`, the base images use moving tags, and the actionlint image is pinned by version but not by digest.
- **Smaller gaps.** The concurrency group silently replaces a pending release when a third one queues. The `prepare` job requests `packages: write` although it only reads. CI never cancels superseded PR runs. The Go and Node versions used in CI and in the image can differ. The CI classifier does not recognize the `doc/` and `test/` branch prefixes that `CLAUDE.md` prescribes.

## What Changes

- A release calls CI with every job enabled, and every CI checkout uses the release commit.
- The CI image job builds and smoke-tests `linux/amd64` and `linux/arm64`, each on a native runner.
- **BREAKING (release process)**: an automatic release builds and pushes both architecture images by digest before it creates the tag. The tag is created only after both builds succeed, and then the version tag, `latest`, and the GitHub Release are published. A build failure therefore leaves no tag, and the existing recovery path applies.
- All third-party actions are pinned to full commit SHAs with version comments; the repository's own reusable workflows (`./.github/workflows/*.yml`) stay local paths. Base images and the actionlint image are pinned by digest. `.github/dependabot.yml` proposes updates for GitHub Actions, Docker, Go modules, and npm.
- `prepare` gets `packages: read`. CI cancels superseded runs of the same PR. The release concurrency limitation is specified, and the run summary states that a newer queued release replaces a waiting one.
- The Go toolchain is pinned with a `toolchain` line in `go.mod`, which the Dockerfile and CI both use. Node is pinned in `web/.nvmrc`. A CI check fails when they disagree, and the classifier treats `web/.nvmrc` as an image input so the check runs when it changes.
- The CI classifier recognizes `doc/` and `test/`. `CLAUDE.md` describes the new order, the recovery path for a failed build, the 300-file limit of the `paths` filter, and the tag ruleset that forbids updating and deleting `v*` tags (creation cannot be restricted without also blocking the release workflow).

## Non-goals

- Changing how a release is triggered, or the version rules in `release-version.cjs`.
- Required reviewers on a deployment environment; releases stay automatic.
- Removing the `paths: [VERSION]` filter. Its 300-file limit is documented in `CLAUDE.md` instead.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `release-publication`: full validation includes both architecture images and workflow checks; images are built before the tag; the concurrency limitation; the title rule applies to releases created after v1.2.0, which `publish-release.yml` already titles with the tag alone, so existing releases keep their titles and the workflow does not change for it.

## Impact

- **Workflows**: `ci.yml`, `release.yml`, `build-images.yml`, `publish-release.yml`; new `.github/dependabot.yml`.
- **Scripts**: `.github/scripts/classify-changes.cjs` and its tests (`doc`, `test`, `web/.nvmrc`); a new toolchain consistency check; a pinned-actions test.
- **Build files**: `docker/Dockerfile` (digests, Go and Node versions), `go.mod` (`toolchain`), `web/.nvmrc`.
- **Documentation**: the release sections of `CLAUDE.md`.
- **Repository settings**: a `v*` tag ruleset forbids updating (moving) and deleting release tags, with only repository administrators able to bypass it. Creation cannot be restricted, because a personal repository cannot make GitHub Actions a bypass actor and the release workflow creates tags with `GITHUB_TOKEN`. Changing the ruleset is a remote settings change and needs the user's confirmation.
- **Order**: second of the planned changes, after `secure-container-deployment`, which edits the same `docker/Dockerfile`, CI image job, and `build-images.yml`. This change rebases on it: both matrix legs pass the `VERSION` build argument, the prepared `/root` tree and `HEALTHCHECK` stay, and `check-toolchains.cjs` reads the `FROM` lines of the resulting Dockerfile. `modernize-web-tooling-and-structure` later sets `engines.node` to `^20.19.0 || >=22.12.0`, which the Node 22 version in `web/.nvmrc` must satisfy.
- **Acceptance**: the automatic path still cannot run before merge. The first version bump after this change is monitored and recorded, as was done for the previous release change.
