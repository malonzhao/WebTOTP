# Proposal

## Why

A binding's account name and platform cannot be changed after creation. A typo in the account name, or a binding filed under the wrong platform, can only be fixed by deleting it and adding it again with the original secret. Users often no longer have that secret, so the mistake becomes permanent.

## What Changes

- New API `PATCH /api/user-platforms/{id}` changes the account name, the platform, or both, for a binding the user owns. The secret and creation time stay unchanged, so the codes stay the same. The uniqueness rule for platform and account name per user applies, and a clash returns status 409.
- Each account card's actions menu gains "Edit binding", above "Delete binding". It opens a dialog with the platform select and the account name prefilled. Saving updates the card in place and shows the success notice. Errors appear in the dialog.
- The secret is not editable. A changed secret is a different authenticator and is handled by deleting the binding and adding a new one.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `totp-bindings`: adds the requirement to update one's own binding.
- `account-dashboard-actions`: adds editing a binding from the card's actions menu.

## Impact

- Backend: `internal/httpapi/server.go` (route), `internal/httpapi/bindings_handlers.go` (handler), `internal/store/bindings.go` (`UpdateBinding`), with tests in `internal/httpapi/bindings_test.go` and `internal/store/bindings_test.go`. No schema change, since the `updatedAt` column already exists.
- Frontend: `web/src/services/api/user-platforms.ts`, `web/src/stores/user-platforms.store.ts`, `web/src/components/dashboard/AccountCard.tsx`, a new `EditBindingModal.tsx`, `web/src/pages/Dashboard.tsx`, `web/src/services/api/errors.ts` (error mapping for the new operation), and the three locale files. Store tests are under `web/test/`.
- API: one new endpoint; existing endpoints are unchanged. No dependency changes. No version bump.
- Overlap: `polish-dashboard-interactions` and `unify-web-visual-style` also edit `AccountCard.tsx`. The branch that merges later rebases and re-verifies.
