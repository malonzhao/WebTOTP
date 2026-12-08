# Proposal

## Why

The edit dialog prefills a shown card's account name. If that card is masked while the dialog is open (its 5-minute limit, the page becoming hidden, masking from another tab, or a secondary-password change), the dialog stays open and keeps showing the account name. This contradicts the v3.0.0 rule that plain text is kept only while its card is shown. The behavior dates back to v2.1.0.

## What Changes

- When the card being edited is masked, the edit dialog closes without saving unsaved changes. Focus returns to that card's actions menu button, and the notice "The card was hidden, so editing closed without saving." appears in the current interface language.
- When the masking happened while the page was hidden, the notice appears once the page is visible again, so its timer does not run out unseen.
- When a save is already in progress, the dialog still closes. The request completes, and its result is shown as a notice: the usual success notice, which does not name the account, or the save error.
- When the session ends or another user signs in, the dialog closes with the dashboard and no notice is shown.
- The rule "Masking SHALL NOT close an open dialog" gets this one exception. Other dialogs, including the verification dialog and the delete confirmation, are unchanged.
- No API, data, or dependency change. Merging a `fix/` PR publishes a patch release.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `privacy-mask`: masking closes the edit dialog of the masked card (new requirement), and the "Masking SHALL NOT close an open dialog" rule names that exception.
- `account-dashboard-actions`: a save failure after the dialog was closed by masking is shown as a notice instead of in the dialog.

## Impact

- Frontend only: `web/src/pages/Dashboard.tsx` (closing the editor when its card leaves `revealed`, deferring the notice while hidden), `web/src/components/dashboard/EditBindingModal.tsx` (reporting a save result after it was closed), the three locale files, and tests under `web/test/`.
- No backend, API, or database change.
