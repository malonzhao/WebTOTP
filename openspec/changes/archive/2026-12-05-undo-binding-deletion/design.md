# Design

## Context

See proposal.md for motivation and the delta spec for the behavior contract.

`feat/undo-binding-deletion` is based on remote `main` at `e91a1883fad31488827ba5d150336f7b719b77e4` (merge of PR #51, CI passed). The prerequisite `polish-dashboard-interactions` merged in PR #48 and is archived, so its `Toast` component exists: a fixed `z-40`, `pointer-events-none`, `role="status"` container fed by `Dashboard`'s `announce(message)` with a 5 s timer. Since planning started, `main` also gained editing a binding (#50, `EditBindingModal`, `updateUserPlatform`) and importing otpauth links in the add-account dialog (#51); both can conflict with a binding that is hidden but not yet deleted on the server.

Current state on `main`:
- `ConfirmDeleteModal` calls `deleteUserPlatform(id)`, which sends `DELETE` and then reloads the list, then `clearOTPData(id)`, closes, and calls `onDeleted()`, which announces "Deleted". Errors stay in the dialog. Focus returns to the card's menu button, or to the list heading when that button is gone.
- `user-platforms.store.ts` holds `userPlatforms`, `total`, `otpData`, and the request generation guards. `refreshOTPs(ids)` is driven by `useOtpTicker` with `userPlatforms` ids. `session-reset.ts` calls `resetUserPlatforms` when the session ends or the user changes.
- Tokens are in `localStorage` (`accessToken`, `refreshToken`). The axios client adds the bearer header and refreshes on 401. `logout()` clears the session immediately and calls the server in the background.
- `Modal` uses Headless UI 2.2 `Dialog`, which makes everything outside the open dialog inert. A toast action is therefore unreachable while any dialog is open.
- The server answers 409 when a binding with the same platform and account name exists, and refuses to delete a platform that still has bindings.

## Goals / Non-Goals

**Goals:**
- Deferred, undoable deletion with no server change, failing safe (the binding remains) whenever the deferred request cannot be made.

**Non-Goals:**
- Cross-tab or cross-device undo. Other tabs keep showing the binding until it is deleted and their next refresh reports it missing.
- Undo for platform deletion. That is refused while in use, and an empty platform holds no secret.
- Persisting pending deletions across reloads, beyond the unload send.
- Keeping the undo available while a dialog is open.

## Decisions

### D1. Pending deletion lives in the user-platforms store
State: `pendingDeletion: { item: UserPlatformWithPlatform; index: number } | null`. Actions:
- `scheduleDeletion(item)`: if another deletion is pending, `commitDeletion()` it first without awaiting the UI. Record the item and its index, remove it from `userPlatforms`, and decrement `total`.
- `undoDeletion()`: re-insert the item at `min(index, length)`, increment `total`, and clear the pending state.
- `commitDeletion()`: clear the pending state first, then `await userPlatformsService.delete(id)`, keeping that promise as `inflightDeletion` until it settles. On success or 404, call `clearOTPData(id)`. On any other error, re-insert as in undo and set `deleteError: { message, item }`.
- `settleDeletion()`: resolves once no `inflightDeletion` remains, never rejecting. `BindAccountModal` and `EditBindingModal` await it before sending, and so does platform deletion, so a request cannot reach the server before the deletion it depends on.
- `retryDeletion()`: remove the item again and delete immediately, with no window.
- `loadUserPlatforms` and `loadMoreUserPlatforms` filter `pendingDeletion.item.id` out of `data` and subtract it from `total` when it was present in the response. `useOtpTicker` reads `userPlatforms`, so the item is excluded from refreshes automatically.
- `resetUserPlatforms`, used on user change or logout, discards the pending state after the logout send (D4).
- `deleteUserPlatform` is removed; nothing calls it once binding deletion goes through the actions above.
- *Why the store:* filtering list responses, the logout send, and the dialogs' settle all need it outside the dashboard component.

### D2. Window timer and pause in `Dashboard` and `Toast`
`Toast` gains an optional `action: { label, onActivate }` and reports pointer-enter or leave and focus-in or out through `onHoldChange(held)`. With an action, the container's inner card gets `pointer-events-auto`, and the action is a `btn-secondary`-styled button at least 44 px tall.
`Dashboard` replaces the plain `announce` for deletions with `announceUndoable(message, onUndo)`. It manages one remaining-time budget (8000 ms): it starts a timeout, and on hold stores the remaining time and clears it; on release it restarts with the remainder. When the budget expires, it hides the toast and calls `commitDeletion()`. A new notice of any kind replaces the toast. When an undoable toast is replaced, for example by a copied notice, its pending deletion is committed immediately, because "Undo" is no longer offered. When the store has no pending deletion, for example after a session reset, an undoable toast is hidden.
- *Dialogs:* when any dashboard dialog opens (add account, edit binding, delete confirmation, platform manager, platform editor, and the settings dialog, which `DashboardHeader` reports through a new `onDialogOpen` callback), `Dashboard` commits the pending deletion and hides the undoable toast. Dialogs make the toast inert, and this also prevents the 409 conflicts from re-adding the same account, renaming another binding to it, or deleting its now-empty platform. Committing on opening the delete confirmation replaces committing on confirming it; `scheduleDeletion` keeps its own commit as a safeguard.
- *DOM position:* `Toast` is rendered where the old notice line was (after the search field, the count, and list alerts, before the grid), so its action is the next Tab stop after the search field and any list alert buttons, as the spec requires. It is `fixed`, so its visual position is unaffected.

### D3. Confirm dialog closes without a request
For bindings, `ConfirmDeleteModal.confirmDelete` calls `scheduleDeletion(item)`, closes, and calls `onDeleted(item)`, which shows the undoable notice (`dashboard.deletedUndoable`: "Deleted {{account}}" / "已删除 {{account}}" / "已刪除 {{account}}", plus `common.undo`). Platform deletion awaits `settleDeletion()` and is otherwise unchanged; it keeps the existing `dashboard.deleted` notice. Focus return is unchanged: the card's menu button is gone, so focus falls back to the list heading.

### D4. Early sends
- **Unload:** `Dashboard` adds a `pagehide` listener. If a deletion is pending, it calls `userPlatformsService.deleteKeepalive(id)`, a `fetch(baseURL + /user-platforms/{id}, { method: 'DELETE', keepalive: true, headers: { Authorization: Bearer <stored accessToken> } })`. The store state is cleared afterwards. There is no 401 refresh, because nothing can be awaited during unload; if the access token has expired, the binding remains (safe).
  - `visibilitychange` to hidden is not used. It would cut the window whenever the user switches tabs, and the page usually survives that.
- **Logout:** `auth.store.logout` calls a registered `beforeLogout` hook, which the user-platforms store sets, before clearing tokens. The hook fires `deleteKeepalive` for a pending deletion. Using keepalive here too avoids delaying the logout, which `web-client` requires to complete within one second. The hook registry lives in a dependency-free `stores/logout-hook.ts`, because `auth.store` already imports the user-platforms store and the reverse import would be circular.
- **Dialog opened or second deletion:** handled in D2 and D1, using the normal authenticated client.

### D5. Error display
`ListAlerts` renders `deleteError` as an `error-message` with "Retry" (calls `retryDeletion`) and "Dismiss", following the load-more error pattern. The message uses `describeApiError("deleteBinding", error)`. This keeps the error next to the list where the card reappeared, consistent with "Errors are shown where they occur".

### D6. Tests
Store tests under `web/test/` with the existing harness and fake timers where needed: schedule removes and decrements; undo restores the position and count; commit success; commit 404 counts as success; commit failure restores and sets the error; a second schedule commits the first; `settleDeletion` waits for an in-flight deletion and resolves after its failure too; list and load-more responses filter the pending id and adjust `total`; the logout hook triggers the keepalive call; and `deleteKeepalive` builds the expected request. `web/test/pagination.test.cjs`, which calls `deleteUserPlatform`, is rewritten against the new actions.

## Risks / Trade-offs

- [The page is killed without `pagehide`, for example a mobile OS reclaiming memory] → The deletion is never sent and the binding remains. That is the safe direction, and the user can delete again.
- [The keepalive request carries an expired access token] → It gets a 401 and the binding remains, as above.
- [The session ends without a logout, for example token expiry, sign-out in another tab, or a user switch] → `resetUserPlatforms` discards the pending deletion and the toast hides. The binding remains (safe).
- [The user opens a dialog during the window and cancels it] → The deletion was already sent and the undo is lost. Accepted, because the undo is unreachable while the dialog is open and committing early avoids the conflicts described in D2.
- [The user deletes, then closes the dashboard quickly] → The unload send covers it, and the undo opportunity is intentionally lost.

## Migration Plan

Frontend only. Rollback is reverting the PR, which restores immediate deletion. No version bump.
