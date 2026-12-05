# Tasks

## 1. Project rule

- [x] 1.1 Add an "Accessibility scope" section to the project `CLAUDE.md`, after "Validation and acceptance before merging", stating that the project does not support screen readers; that proposals, specs, implementation, and acceptance add no screen-reader-specific requirements such as announcements, accessible-name wording, option language marking, or screen-reader checks; that screen-reader items from UI assessments, including `ui-ux-pro-max`, are not adopted; that existing ARIA attributes in the code stay because they also drive styles and browser automation; and that keyboard operation, focus management, and contrast remain required. Verify by reading the section against the proposal for meaning and conflicts with the existing rules, in particular the UI validation rule that names keyboard, responsive, and theme states.

## 2. Integration checks

- [x] 2.1 Run `openspec validate drop-screen-reader-requirements --strict`. Verify that it passes.
- [x] 2.2 Preview the archived result by checking each delta against its main spec: every renamed and modified header matches an existing requirement, and after applying the deltas `grep -niE "screen.?reader|assistive|announced|accessible name|accessible group" openspec/specs` would return no lines. Verify by recording the `grep` result after the archive in the PR.
- [x] 2.3 Confirm with `git diff --stat` that the change touches only `CLAUDE.md` and `openspec/`, so no application E2E run is required as a documentation-only change. Verify by recording the output in the PR.

## Workflow follow-up

- Branch `doc/drop-screen-reader-requirements` from the verified stable remote `main` and record the base SHA.
- `add-theme-preference` also modifies `web-client`, with different requirements. Whichever change archives second merges the first one's result before archiving, as the local workflow rules require.
- Finish with the archive and PR sequence in the local workflow rules.
