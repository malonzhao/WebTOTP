# Tasks

## 0. Prerequisite

- [ ] 0.1 Confirm `polish-dashboard-interactions` is merged into `main` with passing checks, then rebase `feat/undo-binding-deletion` onto the latest verified `main` and record the new base SHA; verify `web/src/components/common/Toast.tsx` exists and `make test` passes on the rebased branch

## 1. Store

- [ ] 1.1 Add pending-deletion state and the `scheduleDeletion`, `undoDeletion`, `commitDeletion`, and `retryDeletion` actions, list and load-more filtering, and `deleteError` to `user-platforms.store.ts`, plus `deleteKeepalive` in `services/api/user-platforms.ts` (design D1, D4), with the store tests listed in design D6; verify with `cd web && npm test` and `make lint`
- [ ] 1.2 Add the `beforeLogout` hook in `auth.store.ts` and register it from the user-platforms store (design D4), with a test that a pending deletion triggers `deleteKeepalive` before the tokens are cleared; verify with `cd web && npm test`

## 2. UI

- [ ] 2.1 Extend `Toast.tsx` with an optional action and hold reporting, and add `announceUndoable` with the pausable 8 s budget in `Dashboard.tsx` (design D2); verify in the browser that hover and focus pause the window, that leaving resumes it, and that Tab reaches "Undo" right after the search field
- [ ] 2.2 Switch binding deletion in `ConfirmDeleteModal.tsx` to `scheduleDeletion`, add the `pagehide` send, render `deleteError` with Retry and Dismiss in `ListAlerts.tsx`, and add the i18n keys `dashboard.deletedUndoable` and `common.undo` (design D3–D5); verify `make lint`, the locales test, and in the browser every scenario of the delta spec (completion, search while pending, undo by pointer and keyboard with focus on the restored card, second deletion, reload, logout, server error with retry, already deleted), observing requests in the network panel

## 3. Integration acceptance

- [ ] 3.1 Run `make lint`, `make test`, and `make build` on the implementation head and confirm all pass
- [ ] 3.2 In an isolated local environment (separate SQLite file, existing `.env` untouched), verify the full flow at 375 px and 1280 px in both themes and all three languages, and re-run the toast scenarios inherited from `polish-dashboard-interactions` and the delete-confirmation focus scenarios in `web-client`

## Workflow follow-up

- Archive only after `polish-dashboard-interactions` has been archived into `openspec/specs/`, otherwise the MODIFIED toast requirements cannot apply.
- Follow the OpenSpec closing sequence in `CLAUDE.local.md` on `feat/undo-binding-deletion`.
