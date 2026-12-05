# Proposal

## Why

Deleting a binding destroys the only stored copy of a TOTP secret. If the user confirms by mistake, they can lose access to that account's second factor. The confirmation dialog stays, but a short undo window after confirming catches the mistakes the dialog does not.

## What Changes

- After the user confirms "Delete binding", the card disappears immediately and the account count drops, but the server deletion is held for an undo window of 8 seconds.
- The deletion notice in the dashboard toast names the account and offers an "Undo" button. Undo restores the card at its position with its live code, and nothing is sent to the server.
- The window pauses while the pointer is over the toast or keyboard focus is inside it, and resumes when they leave.
- When the window ends, the deletion is sent. If it fails, the card comes back and an error with a retry appears above the list. A response saying the binding no longer exists counts as success.
- Only one deletion waits at a time. Opening any dialog on the dashboard (including another delete confirmation) or showing another notice sends the pending deletion immediately and withdraws "Undo". Adding or editing a binding waits until that deletion has finished, so re-adding the same account does not fail as a duplicate.
- When the page is being closed, reloaded, or navigated away, a pending deletion is sent immediately with a request that outlives the page. Logging out sends it before the session ends. If such a request cannot complete, the binding remains, which is the safe outcome.
- The delete-confirmation dialog stays unchanged. The server API is unchanged.

**Dependency:** this change extends the dashboard toast introduced by `polish-dashboard-interactions`. That change merged in PR #48 and is archived, and this branch is based on `main` after it, so the dependency is satisfied.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `account-dashboard-actions`: the toast requirements change so that a notice can carry an action and pause its timer, and new requirements describe the deferred, undoable binding deletion.

## Impact

- Frontend only: `web/src/stores/user-platforms.store.ts` (pending deletion state, filtering, commit, settle, and undo), `web/src/services/api/user-platforms.ts` (a keepalive delete), `web/src/components/dashboard/ConfirmDeleteModal.tsx`, `BindAccountModal.tsx` and `EditBindingModal.tsx` (wait for the deletion before sending), `DashboardHeader.tsx` (report the settings dialog opening), `web/src/components/common/Toast.tsx`, `web/src/pages/Dashboard.tsx`, `web/src/components/dashboard/ListAlerts.tsx`, `web/src/stores/auth.store.ts` (send before logout), and the three locale files. Store tests are under `web/test/`, including an update to `pagination.test.cjs`.
- No API, data, or dependency changes. No version bump.
