# Tasks

## 1. Countdown fraction helper

- [x] 1.1 Add `otpRemainingFraction` and a `fraction` field on `CodeView` in `web/src/utils/otp-display.ts` (design D3), and extend `web/test/otp-display.test.cjs` for mid-period, full period, clamp above 1, expired, missing, and undecryptable entries; verify with `cd web && npm test`

## 2. Account card: click-to-copy, confirmation, countdown bar

- [x] 2.1 In `AccountCard.tsx`, make the code box copy on click unless a text selection inside the code exists or the code is not visible, with `cursor-pointer` only while visible and no new focus stop (design D1); verify `make lint` passes and, in the browser, that a click copies, a drag selects without copying, and Tab still lands only on the copy button
- [x] 2.2 Add the 1.5 s check-mark confirmation on the copy button, restarted on each copy, cleared on unmount, and not shown on failure (design D2); verify in the browser for a success and for a rejected clipboard write (for example, by stubbing `navigator.clipboard.writeText` to reject)
- [x] 2.3 Add the countdown bar under the code using `fraction`, transform-scaled with a 1 s linear transition, keyed by token, in normal and expiring colors (design D3); verify in the browser at mid-period, ≤5 s, updating, and undecryptable states in both themes, and measure fill-to-track contrast ≥3:1

## 3. Dashboard toast and search feedback

- [x] 3.1 Add `web/src/components/common/Toast.tsx` and render it from `Dashboard.tsx` in place of the notice line, keeping `announce` and its 5 s timer (design D4); verify `make lint` and, in the browser, that copied, copy-failed, added, deleted, and saved notices appear in the toast, replace each other, vanish after 5 s, show above an open dialog, do not take focus, and do not overlap the floating group at 375 px, 640 px, and 1280 px
- [x] 3.2 Keep the account count after the first load and dim the grid while a search reload is pending (design D7); verify in the browser with network throttling that the count never shows "Loading" while typing a query and that the first load still shows skeletons

## 4. Forms and platform manager

- [x] 4.1 Extract `web/src/components/common/VisibilityToggle.tsx` from `UserSettingsForm.tsx`, add `auth.hideField` to `en.json`, `zh-CN.json`, and `zh-TW.json`, and use the toggle in the password-change form, the sign-in password, and the add-account secret (design D5); remove `auth.show` after `grep -rn "auth.show\b"` finds no other use; verify `cd web && npm test` (locales test) and `make lint`, and in the browser that every toggle shows and hides its value, switches its name, keeps focus, and the sign-in form still submits with Enter
- [x] 4.2 Restyle the platform manager's delete button to `btn-secondary` with danger text (design D6); verify in the browser in both themes that Edit and Delete have equal height, border, and radius, and measure the red text contrast ≥4.5:1

## 5. Dialog transitions

- [x] 5.1 Add Headless UI enter and leave transitions to the backdrop and panel in `Modal.tsx` (design D8); verify in the browser that dialogs fade and scale in, leave faster, appear instantly with reduced motion emulated, keep typed input right after opening "Add platform", and still return focus to the trigger, or to the list heading after deleting an account with the keyboard. Apply the D8 fallback if the focus check fails
- [x] 5.2 Keep the delete-confirmation and platform-editor content unchanged during the leave transition by rendering the last non-empty target (design D8, added during implementation); verify in the browser that confirming or cancelling a deletion and closing the editor fade out without the content switching

## 6. Integration acceptance

- [x] 6.1 Run `make lint`, `make test`, and `make build` on the implementation head, and confirm all pass
- [x] 6.2 In an isolated local environment (separate SQLite file, existing `.env` untouched), capture before and after screenshots at 375 px and 1280 px in light and dark themes and in all three languages, and re-check the `account-dashboard-actions` floating-group scenarios (focus order, layering, last-card operability) for regressions

## Workflow follow-up

- Follow the OpenSpec closing sequence in `CLAUDE.local.md`: commit on `feat/polish-dashboard-interactions`, sync with remote `main`, archive with `/openspec-archive-change`, commit the archive separately, rerun final checks, then push and open the PR with acceptance evidence.
