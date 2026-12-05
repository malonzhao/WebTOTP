# Tasks

## 0. Prerequisite

- [x] 0.1 Confirm `polish-dashboard-interactions` is merged into `main` with passing checks (PR #48, archived), base `feat/undo-binding-deletion` on the latest verified `main` (`e91a1883fad31488827ba5d150336f7b719b77e4`, PR #51, CI passed), and verify `web/src/components/common/Toast.tsx` exists

## 1. Store

- [x] 1.1 Add pending-deletion state and the `scheduleDeletion`, `undoDeletion`, `commitDeletion`, `settleDeletion`, and `retryDeletion` actions, list and load-more filtering, and `deleteError` to `user-platforms.store.ts`, remove `deleteUserPlatform`, and add `deleteKeepalive` in `services/api/user-platforms.ts` (design D1, D4), with the store tests listed in design D6 and `pagination.test.cjs` rewritten against the new actions; verify with `cd web && npm test` and `make lint`
- [x] 1.2 Add the `beforeLogout` hook in `auth.store.ts` and register it from the user-platforms store (design D4), with a test that a pending deletion triggers `deleteKeepalive` before the tokens are cleared; verify with `cd web && npm test`

## 2. UI

- [x] 2.1 Extend `Toast.tsx` with an optional action and hold reporting, add `announceUndoable` with the pausable 8 s budget in `Dashboard.tsx`, commit the pending deletion and hide the undoable toast when any dashboard dialog opens, and add `onDialogOpen` to `DashboardHeader.tsx` for the settings dialog (design D2); verify in the browser that hover and focus pause the window, that leaving resumes it, that Tab reaches "Undo" right after the search field, and that opening each dialog sends the deletion
- [x] 2.2 Switch binding deletion in `ConfirmDeleteModal.tsx` to `scheduleDeletion`, await `settleDeletion` before sending in `BindAccountModal.tsx`, `EditBindingModal.tsx`, and platform deletion, add the `pagehide` send, render `deleteError` with Retry and Dismiss in `ListAlerts.tsx`, add the i18n keys `dashboard.deletedUndoable` and `common.undo`, keeping `dashboard.deleted` for platform deletion (design D3–D5); verify `make lint`, the locales test, and in the browser every scenario of the delta spec (completion, search while pending, undo by pointer and keyboard with focus on the restored card, second deletion, re-adding the same account, dialog cancelled during the window, notice replaced, reload, logout, server error with retry, already deleted), observing requests in the network panel

## 3. Integration acceptance

- [x] 3.1 Run `make lint`, `make test`, and `make build` on the implementation head and confirm all pass
- [x] 3.2 In an isolated local environment (separate SQLite file, existing `.env` untouched), verify the full flow at 375 px and 1280 px in both themes and all three languages, and re-run the toast scenarios in `account-dashboard-actions`, the edit-binding scenarios, adding an account from an otpauth link, and the delete-confirmation focus scenarios in `web-client`

## Workflow follow-up

- Follow the OpenSpec closing sequence in `CLAUDE.local.md` on `feat/undo-binding-deletion`.
