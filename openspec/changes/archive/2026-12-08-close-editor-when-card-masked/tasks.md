# Tasks

## 0. Baseline

- [x] 0.1 Create `fix/close-editor-when-masked` from remote `main` at `bacb4591241ba42864e4753a6252c89c85f82994` and confirm that the CI and Release runs on that commit passed and that `v3.0.1` points at it. Verify with `git merge-base HEAD origin/main`, `gh run list --branch main --limit 2`, and `git ls-remote --tags origin v3.0.1`.

## 1. Implementation

- [x] 1.1 Add the close decision of design D6 as a pure function under `web/src/utils/`, with tests in `web/test/` for every result: not open, still revealed, session changed, saving, visible, and hidden. Verify with `cd web && npm test`.
- [x] 1.2 Wire `Dashboard` per design D1–D3:
  - close the editor when its card leaves `revealed`;
  - record the user at open;
  - announce `dashboard.editClosedMasked` at once, or defer it while hidden and announce it on the next visible `visibilitychange`;
  - return focus to the menu button or the fallback.
  
  Add the key of design D5 to the three locale files, with a locale test for the exact strings. Verify with `cd web && npm test`, `npm run lint`, and `npx tsc -p tsconfig.app.json --noEmit`.
- [x] 1.3 Add `onSavingChange` and `onSaveError` to `EditBindingModal` per design D4. A failure that settles after the dialog closed is reported through `onSaveError`, not `formError`. `Dashboard` skips the closing notice while saving and announces a reported error. Test the reporting rule where the test setup allows it; otherwise cover it in 2.2. Verify with `cd web && npm test`, `npm run lint`, and `npx tsc -p tsconfig.app.json --noEmit`.
- [x] 1.4 Per design D7, render the account name field of `EditBindingModal` empty once its card leaves `revealed`, so the closing transition shows no account name after a hidden page returns. Verify with `cd web && npm test`, `npm run lint`, and `npx tsc -p tsconfig.app.json --noEmit`, and recheck the hidden-page, time-limit, cross-tab, and normal save/cancel scenarios of 2.2 in the browser.

## 2. Acceptance

- [x] 2.1 Run `make lint`, `make test`, and `make build` on the implementation head.
- [x] 2.2 In an isolated environment (separate SQLite file, existing `.env` untouched), verify every scenario of "Editing ends when its card is masked" and "A save in progress outlives masking", plus "Failure after the dialog closed by masking" and "Other dialogs stay open".
  - Run them in both themes, all three languages, and at 375 px and 1280 px, with keyboard focus checked after each close.
  - Use the browser clock for the 5-minute limit. Use a second tab for cross-tab masking.
  - Use a headed browser or a recorded `visibilitychange` simulation for the hidden page, and say which.
  - Delay or fail the update request with request routing for the save cases.
  - Record observations and any untested scenario with its reason.

## Workflow follow-up

- Follow the OpenSpec closing sequence in `CLAUDE.local.md` on `fix/close-editor-when-masked`.
- Merging publishes a patch release, `v3.0.2`. Merging needs separate release authorization; recheck the computed version against remote tags before merging.
