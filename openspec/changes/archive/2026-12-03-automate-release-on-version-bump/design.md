## Context

See `proposal.md` for motivation and `specs/release-publication/spec.md` for the required behavior. Facts that shape the approach:

- `release.yml` starts on a remote `v*` tag push or on `workflow_dispatch` (on `main`, with an existing tag). Its `prepare` job derives the tag, checks out the tagged commit, compares the tag with `VERSION`, checks that the commit belongs to `main`, and detects an already published image. `validate` calls `ci.yml` with the commit, `build` calls `build-images.yml` (native amd64 and arm64 runners), and `publish` calls `publish-release.yml`, which runs `gh release create --verify-tag --title "Release $TAG"` and therefore needs the tag to exist. The workflow uses the concurrency group `webtotp-release` with `cancel-in-progress: false`.
- Events caused by the workflow's own `GITHUB_TOKEN`, including a tag it creates, do not start other workflow runs. A tag created inside a run therefore cannot hand off to the tag-push trigger.
- The repository's default workflow token permission is `read`; jobs request more with `permissions`, as `publish` already does. There are no tag rulesets. `main` is protected and requires the `validate` check with up-to-date branches, with admin bypass allowed.
- `v1.2.0` was published from `b100165` through a manually created tag; its run passed `prepare` with the `VERSION` check, validation, both native builds, and publication.
- `.github/scripts/classify-changes.cjs` with `node:test` tests is the existing pattern for workflow logic that needs tests; the `workflows` CI job runs `node --test .github/scripts/*.test.cjs` and actionlint.

## Goals / Non-Goals

**Goals:**

- One workflow owns every release path, so a merged version change, a pushed tag, and a manual retry go through the same validation, build, and publish jobs.
- Every version decision is made by tested code before anything is created, and a refused release names its reason.

**Non-Goals:**

- Changing `build-images.yml` or `ci.yml`, or anything in `publish-release.yml` other than the release title.
- Renaming releases that already exist.
- Detecting or preventing accidental `VERSION` edits in PRs beyond the existing review, the classification that already marks `VERSION` as image-affecting, and the documented rule.

## Decisions

### 1. Automatic releases run inside `release.yml`

`release.yml` gains `push: branches: [main]` with `paths: [VERSION]`, next to the existing tag and dispatch triggers. In that path, `prepare` takes the commit from `github.sha`, and a new `tag` job creates `vX.Y.Z` after `validate` succeeds and before `build`. Because the tag comes from the run's own token, it starts no second run.

Alternatives considered:
- **A separate workflow that creates the tag**: the tag push would not start `release.yml` with `GITHUB_TOKEN`, so it would need a personal access token or GitHub App secret. Rejected because it adds a secret to manage.
- **A separate workflow that creates the tag and then dispatches `release.yml`**: works with `GITHUB_TOKEN` (`actions: write`), but splits one release across two runs and creates the tag before validation. Rejected.
- **Creating the tag inside `publish`**: would keep failed builds tag-free, but `publish-release.yml` is shared by the retry path, which must not create tags. Rejected; the tag-before-build order also gives a failed build an existing tag that the documented retry path can use.

### 2. Version decisions live in a tested script

A new `.github/scripts/release-version.cjs` exports a pure function that receives the event kind (`main`, `tag`, or `dispatch`), the raw `VERSION` bytes, the release commit, the previous `VERSION` (for `main`), and the existing tags with their commits. It returns the tag, the commit, whether to release, and whether to create the tag, or throws an error whose message names the reason. A small command-line entry reads these inputs from the checkout and writes `GITHUB_OUTPUT`. `release-version.test.cjs` covers each rule. The `workflows` job runs it with the existing `node --test .github/scripts/*.test.cjs`, so no CI change is needed. The runner image provides Node, so `prepare` needs no setup step.

The rules:
- `VERSION` must match `^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\n?$` exactly, the same shape the tag check accepts today. Carriage returns and spaces fail.
- `main` path: the previous `VERSION` is read at the push's previous `main` head (`before` in the push event), or at the release commit's first parent when that commit is missing, all zeros, or not in the checkout, so a rebase merge or a multi-commit push that changes `VERSION` in an earlier commit still releases. When `VERSION` equals the previous `VERSION`, the run releases nothing and succeeds quietly. This covers runs that GitHub starts without a path match, such as diffs it cannot compute. Otherwise, a `vX.Y.Z` tag on another commit fails ("already released"). A tag on the same commit is accepted without creating it again, which covers re-runs. A version not strictly higher than the highest existing stable tag fails, using a numeric comparison.
- `tag` and `dispatch` paths keep today's rules: the tag is a stable `vX.Y.Z`, `VERSION` at the tagged commit matches it, and the commit belongs to `origin/main`.

Existing tags come from the run's own full checkout (`fetch-depth: 0`), which reflects the remote at run time. That is a fresh CI checkout, so it complies with the rule that local developer tags are not release inputs.

Alternative: keep the checks inline in bash. Rejected because the `main` path adds enough branching (unchanged version, same-commit tag, ordering) that it needs unit tests, and the repository already tests workflow logic this way.

### 3. Job wiring and conditions

`prepare` outputs `release` and `create_tag` in addition to its current outputs. `validate` runs only when `release` is `true`. `tag` runs only when `create_tag` is `true`, requests `contents: write`, and creates `refs/tags/vX.Y.Z` with `gh api`. If the reference already exists, it succeeds only when the reference points at the same commit. Because `tag` is skipped on the tag and dispatch paths, `build` and `publish` change their conditions to `!cancelled()` with `prepare` and `validate` successful and `tag` either successful or skipped. Without that, a skipped `tag` would skip them. The existing-image check and the retry behavior stay as they are.

`run-name` currently shows `Release main` for a branch push. It becomes `Release <tag>` for tags and dispatches, and `Release from main <sha>` for the `main` path, because the version is not known before the run reads `VERSION`.

### 4. Release rules in `CLAUDE.md`

The standard sequence changes:
- Merging a PR that changes `VERSION` is the release action. It needs the same explicit release authorization that creating a tag needed before.
- A PR changes `VERSION` only when that version should be published at merge.
- After merging, agents monitor the release run and verify the GitHub Release, both architectures, and the `latest` promotion.
- Creating `refs/tags/vX.Y.Z` through `gh api` stays only as a recovery path for a merged `VERSION` change that got no tag: no automatic run started, the run was cancelled or failed before its `tag` job and a full re-run cannot succeed, or the `tag` job could not create the tag. The tag goes on the verified `main` commit to publish, which is the merge commit or, after a defect blocked validation, the commit that fixes it while `VERSION` still names the unpublished version. Local tags stay forbidden.
- A failed automatic run is retried with a full re-run, which repeats the version checks; re-running only failed jobs reuses the earlier checks.
- Manual dispatch remains the retry path for an existing tag.

The workflow description in the "Remote-only tag creation and publication" section lists the three entry points.

### 5. Releases are titled with the tag alone

`publish-release.yml` passes `--title "$TAG"` instead of `--title "Release $TAG"`. Every release path publishes through it, so automatic releases, tag pushes, and retries all get the same title. The step creates only missing releases, so a retry leaves an existing release's title unchanged.

Alternative: omit `--title`. Rejected because the title would then come from `--generate-notes`, which can supply its own generated name; an explicit value keeps the title exact.

## Risks / Trade-offs

- [Any merged `VERSION` change publishes] → The documented rule, the `image` CI check that a `VERSION` change already triggers, the required `validate` check, and the version checks that refuse equal, lower, or malformed versions.
- [Concurrency keeps only one pending run; a third release queued behind a running one cancels the pending second one] → Version bumps are rare and reviewed one at a time. A cancelled `main` run that never reached `tag` is recovered by creating its tag through `gh api`, which starts the tag path.
- [A failed build leaves a tag without a release] → The spec requires a full re-run to continue past the existing same-commit tag, and manual dispatch retries the existing tag.
- [The automatic path cannot run before merge, because it publishes] → Unit tests cover the decisions, and actionlint covers the workflow wiring. The first real run happens at the next version bump and is monitored then (decided with the user).
- [The job-level `contents: write` request could be blocked by a future repository or organization policy] → The `tag` job would fail before anything is published, and the recovery path still works.
- [An admin bypassing branch protection could push a `VERSION` change directly] → The same checks and the full validation run before anything is created.

## Migration Plan

1. Merge the PR. `VERSION` stays `1.2.0`, so the merge starts no release; confirm that no `Release` run appears for the merge commit.
2. The next release is a PR that changes `VERSION`, such as `chore/prepare-v<version>` or a feature PR with an authorized release. Its merge starts the first automatic release, which is monitored and verified like a manual one, including its `vX.Y.Z` title. Releases published before this change keep their titles.
3. Rollback: revert the PR. Manual tag creation through `gh api` keeps working throughout, because the tag-push path is unchanged.
