# Tasks

## 0. Baseline

- [x] 0.1 Create `fix/keep-copy-button-focus` from remote `main` at `b208016aa99d75e5fc4b376774e7802658c9f852` and confirm that the CI and Release runs on that commit passed and that `v3.0.0` points at it. Verify with `git merge-base HEAD origin/main`, `gh run list --branch main --limit 2`, and `git ls-remote --tags origin v3.0.0`.

## 1. Implementation

- [x] 1.1 Add `copyButtonState()` of design D2 to `web/src/utils/otp-display.ts`, with tests in `web/test/otp-display.test.cjs` for unavailable, step gap (`copyable` false), pending refresh, copying, and ready. Verify with `cd web && npm test`.
- [x] 1.2 Wire `AccountCard`'s copy button per design D1 and D3: `disabled`, `aria-disabled`, `aria-busy`, and the not-ready classes from `copyButtonState()`. Leave the code area's existing behavior. Verify with `cd web && npm test`, `npm run lint`, and `npx tsc -p tsconfig.app.json --noEmit`.

## 2. Acceptance

- [x] 2.1 Run `make lint`, `make test`, and `make build` on the implementation head.
- [x] 2.2 In an isolated environment (separate SQLite file, existing `.env` untouched), verify every scenario of "The copy button keeps focus while a code is not ready" and "An unavailable code's copy button is not focusable".
  - Record a focus and `disabled`/`aria-disabled` timeline across a step boundary with the copy button focused, and confirm focus never leaves it and Enter copies the new code afterwards.
  - Delay the shown card's refresh and fail the batch request with request routing, and confirm that Enter on the focused copy button copies nothing, shows no notice, and keeps focus, and that a code-area click copies nothing and shows no notice.
  - Corrupt one binding's encrypted secret in the isolated database and confirm Tab skips its copy button.
  - Check the not-ready look and the absence of a hover background in both themes, at 375 px and 1280 px, in all three languages.
  - Confirm the focus outline of a focused not-ready copy button keeps its full color in both themes.
  - Record observations and any untested scenario with its reason.

## Workflow follow-up

- Follow the OpenSpec closing sequence in `CLAUDE.local.md` on `fix/keep-copy-button-focus`.
- Merging publishes a patch release: `v3.0.1`, or `v3.0.2` if `close-editor-when-card-masked` merges first. Merging needs separate release authorization; recheck the computed version against remote tags before merging.
