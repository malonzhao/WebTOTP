# Acceptance record

## 4.1 Integration checks

All three checks passed on local head `db00bdbed7df9bbb45cf7e97f95174f2e914f607`, based on `96bbd17`:

- `openspec validate automate-release-on-version-bump --strict`: valid.
- `node --test .github/scripts/*.test.cjs`: 68 of 68 tests passed, including the 17 existing classification tests.
- actionlint 1.7.12 with `-shellcheck=''`: exited 0.

`git diff --stat main` showed `build-images.yml`, `ci.yml`, and `VERSION` unchanged, and `publish-release.yml` differing only in `--title`. The scratch-repository runs, the stubbed `gh` cases, and the job-condition truth table are recorded in the description of PR #14.

## 4.2 Pull request

After the user authorized the push, the branch was pushed and PR #14 was opened against `main`. Its description records the background, the scope, the evidence above, the truth table, the review findings and how each was addressed, and the remaining limitations.

PR CI ran as run 47140350549 on head `db00bdbed7df9bbb45cf7e97f95174f2e914f607`:

- `scope`, `application`, `workflows`, and `docs` passed. `workflows` ran the unit tests and actionlint.
- `image` was skipped because no image input changed.
- `validate` passed.

No `Release` run was started for the branch; its only run was CI on `pull_request`.

## 4.3 Merge

The user merged PR #14 as squash commit `293f9c6f60306c9a1a619ba4906854a63d134a24`. Its parent is `96bbd17`, and its tree is identical to the tested head `db00bdb`.

CI run 47140615214 on the merge commit passed:

- `scope`, `application`, `workflows`, `docs`, and `validate` succeeded.
- `image` was skipped.

The only workflow run for that commit is CI on `push`. No `Release` run was started, because `VERSION` stayed `1.2.0`; the latest `Release` run is still `Release v1.2.0` from `b100165`.

This record was added after the merge, in a separate documentation PR.

## Open follow-up

The automatic `main` path has not run yet. At the next PR that changes `VERSION`, monitor its first automatic release and record the evidence, as described under "Workflow follow-up" in `tasks.md`.
