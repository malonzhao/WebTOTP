# Proposal

## Why

Copying a code is the dashboard's core task, but today the only copy target is a 44 px icon, and the confirmation appears in a status line above the grid that scrolls out of view. The countdown is text only, so users cannot tell at a glance whether a code is about to rotate. A UI/UX review also found smaller inconsistencies in the same flows: visibility toggles look different on each form and the sign-in form has none, the platform manager's delete button is styled unlike its edit button, the account count flickers while searching, and dialogs appear and disappear without a transition while menus animate.

## What Changes

- Clicking a card's displayed code copies it. The copy button stays the keyboard control. Manual text selection of the code still works and still yields six digits without a space.
- After a successful copy, the card's copy icon briefly changes to a check mark.
- Each card shows a thin countdown bar under the code that shrinks with the remaining validity and uses the expiring color in the last five seconds. The existing countdown text stays.
- Dashboard action notices (copied, copy failed, account added, deleted, saved) appear in a toast near the bottom of the viewport. The toast stays visible while scrolling and while a dialog is open, does not overlap the floating action group, and disappears after five seconds. The status line above the grid is removed.
- The add-account secret field, the three password-change fields, and the sign-in password field use the same eye-icon visibility toggle. The sign-in form gains this toggle.
- The platform manager's delete button uses the same button shape as its edit button, with danger-colored text.
- While a search request is pending after the first load, the account count keeps its previous value and the current cards are dimmed instead of the count switching to "Loading".
- Dialogs fade and scale in, and fade out faster than they enter. These transitions are suppressed when the user prefers reduced motion.

Out of scope, by decision during planning: reserved bottom space for the floating group, an add button in the empty state, and moving "Refresh all codes" out of the floating group. The decisions recorded in `account-dashboard-actions` stay as they are. Editing a binding, undoing a deletion, and importing `otpauth://` links are new features and need separate changes.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `account-dashboard-actions`: the per-account card requirement changes. The code area becomes a pointer copy target with in-card confirmation and a countdown bar. A new requirement places action notices in a toast.
- `web-client`: adds requirements for consistent visibility toggles (including the sign-in password), stable search feedback, and dialog transitions.

## Impact

- Code: `web/src/components/dashboard/AccountCard.tsx`, `web/src/pages/Dashboard.tsx`, `web/src/components/common/Modal.tsx`, `web/src/components/dashboard/BindAccountModal.tsx`, `web/src/components/dashboard/PlatformManager.tsx`, `web/src/components/auth/LoginForm.tsx`, `web/src/components/auth/UserSettingsForm.tsx`, `web/src/utils/otp-display.ts`, and a new toast component and shared visibility toggle under `web/src/components/common/`. Also `web/src/i18n/locales/*.json` (a "Hide {{field}}" label, and removal of the unused "Show" text if nothing else references it).
- Tests: `web/test/otp-display.test.cjs` gains coverage for the countdown fraction. No component test runner is added.
- No API, store-contract, data, or dependency changes. No version bump.
