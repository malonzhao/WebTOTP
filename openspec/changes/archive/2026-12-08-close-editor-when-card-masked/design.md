# Design

## Context

Base: `main` at `bacb4591241ba42864e4753a6252c89c85f82994` (v3.0.1, CI and Release passed). See proposal.md for the motivation.

- `Dashboard` owns the edit dialog through `editTarget` and opens it only for a shown card (`openEditor`, reached directly on a shown card or after `showCard`).
- `EditBindingModal` copies the account name from `usePrivacyStore().plain` into its own `draft` state when it opens. `draft` keeps that copy after `plain` is cleared, which is the leak.
- Every masking path removes the card from `usePrivacyStore().revealed`:
  - `hide`;
  - the card's own deadline in `expireDue`;
  - `maskAll`, from the page becoming hidden, a cross-tab storage event, session end or user change, and secondary-password changes;
  - a refresh rejected with 403 or 409.
- `registerPrivacyEvents` calls `maskAll` from `visibilitychange` when the page becomes hidden.
- Notices use `announce`, whose 5-second timer runs regardless of visibility.
- `Modal` blocks user dismissal while `busy`, but setting `open` to false closes it and returns focus through `returnFocus`, falling back to `fallbackFocus`.
- A save in `EditBindingModal` keeps running after the dialog closes, because the component stays mounted with `item = null`. On failure it writes `formError` into the closed form, where nobody sees it.

## Goals / Non-Goals

**Goals:**
- One rule covers every masking path: the edited card leaving `revealed` while the same session continues closes the editor.
- The user always learns why the dialog closed, including after returning to a hidden page.

**Non-Goals:**
- Keeping or restoring unsaved edits across masking. The user chose to discard them.
- Changing any other dialog's behavior on masking.
- Screen-reader work.

## Decisions

### D1. Detect masking from `revealed`, in `Dashboard`
While `editTarget` is set, `Dashboard` subscribes to `usePrivacyStore`. When `editTarget.id` leaves `revealed`, it closes the editor (`setEditTarget(null)`). Focus then returns through the existing `returnFocus`/`fallbackFocus` path to the card's actions menu button, or to the list heading when that button is gone.
- *Alternative:* hooks in each masking path (`hide`, `expireDue`, `maskAll`, refresh failures). Rejected: there are several paths, and a future one would be missed.
- *Alternative:* `EditBindingModal` closes itself when `plain` loses its entry. Rejected: `Dashboard` owns the open state, focus targets, and notices.

### D2. Session end gets no notice
`Dashboard` records the signed-in user id when the editor opens. On close, if `useAuthStore` is no longer authenticated or its user id differs, it closes without a notice. In those cases the dashboard is leaving anyway.

### D3. Notice timing
The closing notice is `dashboard.editClosedMasked`.
- If `document.visibilityState` is `hidden` at close, `Dashboard` stores the notice as pending and announces it on the next `visibilitychange` to `visible`.
- Any notice announced in between replaces the pending one, as notices replace each other today.
- Focus is returned at close through the normal path. The browser keeps `document.activeElement` while the page is hidden, and acceptance checks it after the return.

### D4. A save in progress reports its own result
`EditBindingModal` reports its busy state to `Dashboard` through a new `onSavingChange(saving)` callback.
- **Closing while saving:** if a save is in progress when D1 closes the editor, `Dashboard` skips the closing notice.
- **Success:** the existing `onSaved` shows `common.success`, which names no account. `updatePlain` does nothing for the now masked card.
- **Failure:** if the save fails after the dialog closed (`item` is null when the request settles), `EditBindingModal` calls a new `onSaveError(message)` instead of setting `formError`, and `Dashboard` announces that message.
- **Binding not found:** the store already removes the card on `errors.bindingNotFound`.

### D5. Text
New key `dashboard.editClosedMasked`:

| en | zh-CN | zh-TW |
|---|---|---|
| "The card was hidden, so editing closed without saving." | "卡片已隐藏，编辑已关闭，修改未保存。" | "卡片已隱藏，編輯已關閉，修改未儲存。" |

### D6. Testable decision
Put the close decision in a pure function in `web/src/utils/` and test it in `web/test/`. Its inputs are whether the editor is open for that id, whether the id is still revealed, the session match, the saving flag, and the visibility. Its result is `none`, `close`, `closeAndNotify`, or `closeAndNotifyLater`. React wiring stays thin.

### D7. No account name during the closing transition
`Modal` fades out over 150 ms, and a hidden page does not advance that transition, so after returning the closing dialog would still show the account name for a few frames. Acceptance found this (O1). Once the card being edited is no longer in `revealed`, `EditBindingModal` renders the account name field empty. Normal saves and cancels keep their unchanged fade-out, because the card is still shown.

## Risks / Trade-offs

- **[Trade-off]** Switching away briefly while editing loses unsaved changes. The user chose privacy over keeping the draft. The notice says the changes were not saved.
- **[Risk]** Headless browsers always report `visible`, so hidden-page acceptance needs a headed browser, or a dispatched `visibilitychange` that is recorded as a simulation. **Mitigation:** record which one was used.
- **[Risk]** A failed save after closing shows only a notice, with no form to retry. **Mitigation:** the message is the same as the in-dialog one. The user can show the card and edit again.

## Migration Plan

Frontend only. No data or API change. Rollback is reverting the PR. Merging a `fix/` PR publishes a patch release.
