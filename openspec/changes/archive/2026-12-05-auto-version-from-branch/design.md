## Context

See proposal.md for motivation. Current constraints that shape the approach:

- `main` is protected by the required status check `validate` in strict mode. A commit pushed straight to `main` by `GITHUB_TOKEN` is rejected, so a workflow cannot write a bumped `VERSION` back without a privileged token that bypasses protection.
- `release.yml` already validates the exact commit, builds both architectures by digest, creates the tag with `GITHUB_TOKEN` only after both builds succeed, then publishes. v2.0.0 (run 47581707124) proved that path end to end. The ruleset "Protect release tags" forbids moving and deleting `v*` tags, but not creating them.
- PRs are usually squash-merged, so each PR lands as one commit on `main`; the repository also allows merge commits and rebase merges. PR titles mark breaking changes with a `BREAKING (API):` prefix, and head branches follow the `feat/`, `fix/`, `refactor/`, `doc/`, `test/`, `chore/` convention from `CLAUDE.md`; Dependabot uses `dependabot/...`.
- `VERSION` is read by `release-version.cjs`, `build-images.yml`, the CI image job, `classify-changes.cjs`, and the `Makefile`; `docker/Dockerfile` only declares the `VERSION` build argument with the default `dev`.

## Goals / Non-Goals

**Goals:**
- Decide the bump from merged PRs only; never write to `main` from a workflow.
- Keep the validate, build, tag, publish chain and its recovery paths intact, changing only how `prepare` picks the tag.
- Lose no PR's bump when queued runs are replaced.

**Non-Goals:**
- Conventional-commit parsing of commit messages, changelog files, or release-PR bots.
- Pre-release or build-metadata versions.
- Changing image naming, the `latest` rule, or the release notes generator.

## Decisions

### Tags are the only version source; `VERSION` is deleted
Alternatives: a bot commit that writes `VERSION` back (needs a stored PAT or GitHub App with bypass, breaks the "only PRs reach `main`" rule, and must avoid retriggering itself); keeping `VERSION` as a manual floor (two sources to reconcile). The maintainer chose tags only. Release builds pass the computed version as the `VERSION` build argument; the `Makefile` uses `git describe --tags --match 'v[0-9]*' --exclude 'v*-*' --abbrev=0` without the leading `v`, falling back to `dev`; the Dockerfile keeps its `dev` default.

### Bump is computed over the whole range since the latest tag
`prepare` takes the highest stable tag T (peeled to a commit) and lists `git rev-list --first-parent T..HEAD`. For each commit it calls `GET /repos/{repo}/commits/{sha}/pulls` and keeps PRs that are merged into `main` and whose merge commit is that commit. Taking the maximum level over the range, instead of the PR of the pushed commit alone, means a run that replaces a cancelled pending run still publishes that run's PRs. The job gains `pull-requests: read`. Any API failure fails the run (no guessing).
Alternative: read the PR from the push event: unavailable on `push`, and loses replaced runs.

### The base tag must be in the pushed history and published
Only stable tags whose commit is an ancestor of HEAD are candidates for the base, so a stray tag outside `main` cannot widen the range; a computed tag name that already exists elsewhere fails in `prepare` instead of in the `tag` job. Because tag-push and dispatch runs share the `webtotp-release` group with main runs, a later merge can replace a waiting recovery run. When the base tag is not at HEAD, `prepare` therefore requires its GitHub Release (`GET /releases/tags/<tag>`) and fails naming the tag and the dispatch that publishes it. Separate concurrency groups were rejected because concurrent runs would race on promoting `latest`.

### A fresh merge commit may not be linked to its PR yet
`GET /commits/{sha}/pulls` can briefly return an empty list right after a push. For HEAD only, when the subject ends with `(#N)` (squash) or starts with `Merge pull request #N from` (merge commit) and the list has no matching PR, `prepare` retries with backoff and then reads `GET /pulls/N`, accepting it only when it is merged into `main` with `merge_commit_sha` equal to HEAD; otherwise the run fails. Older commits in the range are long indexed and keep the single lookup. A rebase-merged HEAD names no PR and relies on the lookup alone.

### A run already covered by a newer release publishes nothing
When a stable tag at or above the computed version points at a commit that contains HEAD, a full re-run of an older run would otherwise publish a lower version after a newer one, and the tag ruleset forbids deleting it. `prepare` therefore ends with nothing to release, naming the covering tag.

### Level rules live in a pure function
`release-version.cjs` exports a `levelOf({labels, title, branch})` and `nextVersion(base, levels)`, unit-tested like the current `decide`. Order: exactly one `release:*` label wins (more than one fails the run); then a title starting with `BREAKING`; then the branch prefix table from the spec. Unknown prefixes are none, so a mis-named branch does not publish by accident; the `release:*` label is the escape hatch.

### Re-runs and recovery select an existing tag
If the highest stable tag already points at HEAD, `prepare` outputs that tag with `create_tag=false` (re-run case). Tag-push and dispatch paths keep their current shape but replace the `VERSION` match with: the tag is stable, its commit is on `origin/main`, and for a tag push it is higher than every other stable tag; dispatch only requires an existing stable tag on `main`. Dispatch for older tags such as `v1.1.0`, whose commits lack a root `VERSION`, becomes possible as a side effect.

### Trigger runs on every push to `main`
The `paths: [VERSION]` filter is removed. Runs that compute level none end in `prepare` with a notice, costing one short job per merge. The `concurrency` group and its replace-pending behaviour are unchanged.

### Merging a bump-implying PR is a release action
`CLAUDE.md` currently ties release authorization to merging a `VERSION` change. It is rewritten so that merging a PR whose computed level is not none publishes a version: agents state the computed next version before merging and need release authorization for it, while `doc/`, `test/`, `chore/` merges remain ordinary merges. The `chore/prepare-v<version>` flow is replaced by `release:*` labels.

## Risks / Trade-offs

- [A wrong branch prefix publishes or skips a release] → The label override; `prepare` writes the per-PR levels to the step summary so the decision is visible.
- [Consecutive breaking PRs produce several majors] → Accepted by the maintainer; label earlier PRs `release:none` to batch them.
- [GitHub API rate limits or outages block a release] → The run fails before creating anything; a full re-run recomputes.
- [Local builds from shallow or tagless clones report `dev`] → Accepted; only release images need an exact version.
- [The first run after migration] → v2.0.0 at `06000b1` is the base; the migration PR is a `chore/` or `refactor/` branch. If it lands as `refactor/` it publishes `v2.0.1`, so the migration PR uses `chore/` (or a `release:none` label) to avoid an empty release.

## Migration Plan

1. Create the four `release:*` labels on the repository.
2. Merge the change (from a `chore/` branch, level none); its push runs the new `prepare` and ends without publishing, which is the first live check.
3. The next `feat/` or `fix/` merge publishes `v2.1.0` or `v2.0.1`; verify tag, release, images, and `latest` as in `CLAUDE.md`.
4. Rollback: revert the PR. Restoring `VERSION` at `2.0.0` and the `paths` filter returns to the previous model; tags created meanwhile stay valid, and the next `VERSION` must exceed them.
