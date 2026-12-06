# WebTOTP agent rules

These repository-wide rules apply to all agents and sessions working in this project.

## Communication and Git changes

- Communicate with the user in Chinese unless requested otherwise. Write commit messages and PR titles/descriptions in English.
- Work on descriptive branches that identify the purpose of the change: `feat/<name>`, `fix/<name>`, `doc/<name>`, `refactor/<name>`, `test/<name>`, or `chore/<name>`. The prefix also decides whether merging the PR publishes a version; see "Version source and maintenance".
- Do not create or push `codex/*` branches, including `codex/release-*`.
- Keep related changes together and unrelated changes separate. Do not include unrelated local edits in a commit.
- Submit changes through a branch and PR; do not commit or push changes directly to `main`.
- Before writing to the remote, inspect the configured remote and current branch. Use the user's existing authorization; do not repeatedly request permission for already authorized steps.
- If work starts on a legacy branch that violates these rules, preserve its commits and use an allowed branch for subsequent submissions. Do not delete old branches or rewrite shared history without authorization.

## Stable development baseline

- `main` is the stable development baseline. Only reviewed, tested, and accepted changes belong there; it is not a staging area for unfinished requirements or integration experiments. Stable does not mean bug-free, and passing CI alone does not establish acceptance.
- Start independent requirement branches from the latest verified stable remote `main` commit. Before branching, inspect remote `main`, its applicable checks, and the relevant PR acceptance evidence. Record the base SHA. An unverified latest commit is not automatically a stable baseline.
- If the latest `main` has a known regression or unresolved acceptance failure, report it and prioritize a fix or revert. When independent work must continue, use an explicitly identified earlier verified stable commit and record the reason; do not silently propagate the affected baseline.
- Do not start independent work from another requirement branch, an unaccepted release candidate, or a temporary integration branch. If requirements truly depend on each other, document the dependency explicitly and validate the prerequisite before the dependent change enters `main`.
- A new branch inherits its base commit. Existing branches do not receive later fixes or reverts automatically; affected branches must incorporate the correction and rerun relevant checks before merging.

## Validation and acceptance before merging

- Define observable acceptance criteria from the user's request before implementation. Cover the intended behavior, relevant failure paths, and affected existing behavior; scale validation to the change's risk and scope.
- Validate the requirement branch before merging. Use an isolated preview/test environment for UI and integration work. Exercise the affected user journeys and regression scenarios; for UI changes, include keyboard interaction and relevant responsive/theme states.
- Record evidence in the PR: the tested head SHA, acceptance criteria and results, automated checks, browser/manual observations when applicable, and remaining limitations. Do not claim untested scenarios passed or interpret a generic request to merge/release as proof of acceptance.
- Agents may verify objective acceptance criteria within the user's authorized scope. If a required criterion depends on the user's judgment or information only they possess, present the concrete result for acceptance. Do not introduce an additional approval request for criteria already accepted in the session.
- Documentation-only changes can satisfy acceptance through checking meaning, consistency, examples, and conflicts with existing rules; they do not require unrelated application E2E tests.
- Before merging, verify the current PR head matches the reviewed and tested head, applicable checks pass, acceptance criteria are satisfied, and the result is compatible with current `main`. Use an exact-head merge guard. Do not bypass required checks or branch protection.
- If the PR head changes or intervening `main` changes can affect the result, revalidate the affected combination before merging. Prefer testing the prospective merge result in CI or an isolated checkout. After merging, verify the actual remote merge commit's applicable checks; hold dependent merges and publication if they fail.
- An unresolved acceptance failure or known blocking regression prevents merging. An untested non-blocking scenario must be disclosed with the reason it is outside the required acceptance scope, rather than silently treated as validated.

## Accessibility scope

- The project does not support screen readers. Proposals, specs, implementation, and acceptance add no screen-reader-specific requirements, such as announcements, accessible-name wording, option language marking, or screen-reader checks.
- Do not adopt screen-reader items from UI assessments, including `ui-ux-pro-max`.
- Keep the existing ARIA attributes, `role` values, and `sr-only` text in the code; they also drive styles and browser automation. Do not remove them as part of this scope.
- Keyboard operation, focus management, and contrast remain required, as does the keyboard validation for UI changes above.

## Temporary integration and regression recovery

- When several requirements need joint validation, create a disposable branch named `test/integration-<purpose>` from the verified stable baseline and merge the selected requirement heads into it. Record those SHAs and test the combined behavior in an isolated environment.
- Never use a temporary integration branch as the base for new development, merge it wholesale into `main`, or publish a release from it. Keep fixes on the owning requirement branches and update the integration candidate for retesting.
- After acceptance, merge the individual requirement PRs into `main` in dependency order. Recheck each prospective merge against the current baseline; a previous integration test does not validate an arbitrary new combination of commits.
- If a regression reaches `main`, identify the introducing commit and affected dependent branches. Prepare a focused fix or revert PR, validate it, and restore the stable baseline before continuing affected integration or publication. Do not reset or force-push shared history.
- Sync the correction into affected branches through the repository's normal PR/merge workflow and rerun the relevant acceptance checks. Merely fixing `main` does not repair branches already based on the faulty commit.

## Standard delivery and release sequence

1. Identify the verified stable remote `main` base, define acceptance criteria, and implement on an allowed requirement branch.
2. Commit and push that branch, then create a PR targeting `main` with `gh`. Attach the validation and acceptance evidence described above; opening a PR does not authorize bypassing acceptance.
3. Complete branch-level and, when needed, combined integration acceptance. Merge the exact accepted head only after the pre-merge gates pass, then verify the actual remote merge commit's checks.
4. Every push to `main` starts `.github/workflows/release.yml`, which computes a release level from the PRs merged since the highest stable remote tag, as described below. The release action is merging a PR into `main` when that computed level is not `none`; there is no separate version-preparation PR, and `release:*` labels on the requirement PRs choose or suppress the bump.
5. Merging a PR that publishes a version needs explicit release authorization in addition to the pre-merge gates above. Before merging, state the version the merge will publish, computed as described below, and verify the PR's applicable checks and acceptance of the final combination with current `main`. Merging a PR whose computed level is `none`, such as a `doc/`, `test/`, or `chore/` PR with no unpublished bump pending, is an ordinary merge. Resolve blocking regressions before merging; the publication workflow is an additional check, not a substitute for pre-merge acceptance.
6. When the computed level is not `none`, the release run fully validates the merge commit on both architectures, builds and pushes both architecture images by digest, creates the remote `vX.Y.Z` tag at that commit only after both builds succeed, and then publishes the version image tag, `latest` when it is the highest stable version, and the GitHub Release. A failed validation or image build leaves no tag. Do not create the tag yourself for a normal release.
7. Monitor that run until it completes. Before claiming success, verify that the remote tag points at the merge commit, the GitHub Release `vX.Y.Z` exists, the image is published for native AMD64 and ARM64, and `latest` moved when the version is the highest stable one.

An explicit request for the full release process includes the `release:*` labels needed for the intended version, the merge of the publishing PR after successful checks and applicable acceptance, and monitoring the publication that the merge starts. This authorization does not waive the stable-baseline gates. A request only to inspect rules or workflows does not authorize publication, and neither does a generic request to merge a PR whose merge publishes a version.

## Version source and maintenance

- Remote stable `vX.Y.Z` tags are the only product version source; the repository has no version file. Remote GitHub releases and remote tags are authoritative when predicting or checking a version. Inspect both, including unpublished tags, to avoid collisions. Never predict, select, or skip a release number because of a local tag, and do not delete or overwrite a conflicting tag to proceed.
- Each merged PR has one release level. Exactly one `release:major`, `release:minor`, `release:patch`, or `release:none` label decides it; more than one fails the release run before anything is created. Without such a label, a title starting with `BREAKING` is `major`. Otherwise the head branch prefix decides: `feat/` is `minor`; `fix/`, `refactor/`, `build/`, `deps/`, and `dependabot/` are `patch`; any other prefix, including `doc/`, `docs/`, `test/`, `chore/`, and `ci/`, is `none`. Commits pushed to `main` without a PR do not count.
- The release run for a push to `main` takes the highest stable remote tag `vX.Y.Z` whose commit the pushed commit contains (or `0.0.0` when none exists) and the PRs merged into `main` after it up to the pushed commit, following first parents, and applies their highest level: `major` gives `v(X+1).0.0`, `minor` gives `vX.(Y+1).0`, and `patch` gives `vX.Y.(Z+1)`. When every level is `none`, or no PR was merged, nothing is published. When the highest stable tag already points at the pushed commit, the run continues with that tag. When PR information cannot be read, the run fails before creating anything. The run also fails when the computed tag already exists on another commit, and when that base tag is not at the pushed commit and has no GitHub Release; publish such a tag with a manual dispatch, then re-run the failed run in full.
- PRs merged after the highest stable tag stay in the range until a release covers them. After a failed or cancelled release, the next merge into `main`, even a `none` PR, publishes them, so check for such pending PRs before merging and treat that merge as a release action.
- Before merging, compute the version the merge will publish from the remote's highest stable tag and the levels of every PR merged since it plus the PR being merged, and explain it to the user. If the user specifies a version, check it against the remote and reach it with labels: label the PR with the needed `release:*` level, or label earlier PRs `release:none` so that several PRs publish as one version. A version that no level produces, such as one that skips numbers, can only be published through the tag recovery path below with release authorization.
- Commits never bump a version in the source, and publication does not mutate the tagged source. Release images receive the computed version through the Dockerfile's `VERSION` build argument; `make build` takes it from `git describe --tags --match 'v[0-9]*' --exclude 'v*-*' --abbrev=0` without the leading `v` and reports `dev` when no tag is reachable, and a Docker build without the argument reports `dev`.
- Keep the `web/package.json` version at `0.0.0` unless its independent versioning or publication is explicitly part of the task. Do not synchronize it with release tags.
- The Go and Node toolchain versions are pinned in `go.mod`'s `toolchain` line, `web/.nvmrc`, and the `docker/Dockerfile` base images, and CI's `check-toolchains.cjs` fails when they differ. A Dependabot PR that bumps the `golang` or `node` image therefore needs a commit on its branch that updates the matching file before it can merge. The actionlint image digest in `ci.yml` is not covered by Dependabot and is updated by hand.

## Remote-only tag creation and publication

- **Never create release tags locally or push tags from the local repository.** Do not use `git tag`, `git push --tags`, or a tag refspec to publish a release.
- Existing or fetched local tags are not release decision inputs. Do not modify them as part of release preparation.
- For a normal release, the release workflow creates the remote tag; agents do not create release tags.
- Creating a remote `refs/tags/vX.Y.Z` reference with `gh api` is only a recovery path, for a version that the automatic flow will not publish: the latest bump-implying merge got no tag and no later push to `main` will cover it (no automatic run started, the run was cancelled without a replacing run, or the `tag` job could not create the tag and a full re-run cannot succeed), or the user authorized a version that no release level produces. Use it only with release authorization, at the verified `main` commit to publish. Before creating it, recheck remote tag absence and that the version is higher than every existing stable tag. When a release commit failed validation or an image build because of a defect, do not tag it: fix the defect through a normal PR, whose merge publishes the pending PRs with the computed version.
- Do not manually create a GitHub Release just to trigger publication. The existing Actions workflow owns tag creation for automatic releases, image building, GitHub Release creation, release notes, and promotion of `latest`.
- `.github/workflows/release.yml` has three entry points, all of which validate, build, and publish through the same jobs:
  - Every push to `main` computes the release level as described in "Version source and maintenance". When it is not `none`, the run validates the commit, builds both architecture images, creates the remote `vX.Y.Z` tag at the commit after both builds succeed, and then publishes. When it is `none`, the run ends in `prepare` with a "nothing to release" notice.
  - A remote `v*` tag push publishes that tag. It requires a stable `vMAJOR.MINOR.PATCH` tag at a commit contained in remote `main` that is higher than every other stable tag. This is the path the recovery tag uses.
  - Manual dispatch on `main` with an existing remote stable tag whose commit is contained in remote `main` is the retry path once the tag exists. It reuses an already published image; do not move the tag or publish another version merely to retry a failed run.
- Retry a failed automatic run with **Re-run all jobs**, not **Re-run failed jobs**. A full re-run recomputes the version from the current remote tags and PR labels and continues past a tag that already points at the same commit; re-running only the failed jobs reuses the earlier decision. A re-run of a commit that a newer stable tag already contains publishes nothing, so retry the latest run rather than an older one. When the run failed because of a defect in the release commit, do not re-run it: fix the defect through a normal PR as above.
- A failed image build leaves only untagged digests in the registry and no tag. Retry a transient build failure with **Re-run all jobs**; when the release commit itself is defective, use a fixing PR as above.
- After merging several PRs in quick succession, check the Release runs for cancelled ones. GitHub keeps only one pending run per concurrency group, and a replaced run ends as cancelled without creating a tag or publishing anything; the run that replaced it publishes its PRs, possibly as a higher version than predicted for the replaced merge, because every run covers all PRs merged since the highest stable tag. A tag push or manual run can also replace a waiting run for a push to `main`; its PRs are then published only by the next push to `main` or a full re-run of the cancelled run. Report a cancelled run whose PRs no later run published, and use the next merge, a full re-run of the cancelled run, or the recovery path to publish them.
- The repository ruleset "Protect release tags" forbids updating (moving) and deleting `refs/tags/v*`, and only repository administrators can bypass it. It does not restrict creation, because a personal repository cannot make GitHub Actions a bypass actor and the release workflow creates tags with `GITHUB_TOKEN`. Changing or deleting that ruleset is a remote settings change and needs the user's confirmation.
- Before relying on these workflow details, inspect the current workflow files. If the implementation conflicts with the requested process, report and resolve the conflict rather than silently bypassing it.

## Verification and reporting

- Report local commits, remote pushes, PR creation, PR merge, remote tag creation, and completed publication as separate outcomes. Do not describe a triggered workflow as a completed release.
- Verify native AMD64 and ARM64 publication through the release workflow results; do not infer it from a local build.
- Distinguish automated tests, browser E2E observations, and unverified scenarios. In particular, a browser page that still reports `visible` does not validate background-tab suspension or recovery.
- If interrupted or an operation has uncertain results, query current remote state before retrying to avoid duplicate PRs, tags, or releases.
