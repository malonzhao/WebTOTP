# Design

## Context

See proposal.md for motivation and the delta specs for the behavior contract.

Planning started on `feat/edit-binding`, branched from remote `main` at `61a23bf346355708a22c6fb3b6039a70c631a2ce` (merge of PR #47, CI passed).

Current state:
- Routes in `internal/httpapi/server.go` cover list, create, delete, single code, and batch codes for `/api/user-platforms`. User updates use `PATCH /api/users/...`. Platform rename uses `PUT /api/platforms/{id}` with an optional `name`, and returns the current platform when the field is absent.
- `createBinding` reads strings through `requireStrings`, checks the platform with `platformByID`, pre-checks duplicates with `BindingByAccount`, and maps `store.ErrConflict` (from the unique index `userId, platformId, accountName`) to 409. `ownedBinding` returns 404 or 403.
- `internal/store/bindings.go` has create, read, list, and delete, but no update. `bindingSelect` joins the platform. `updatedAt` exists in the schema and is set on create.
- Frontend: `userPlatformsService` has `findAll`, `create`, `remove`, and the code calls. The store keeps `userPlatforms` and `otpData` keyed by binding id. `describeApiError(operation, error)` maps statuses per operation to i18n keys. `BindAccountModal` holds the select, account-name field, and field-error patterns to mirror.

## Goals / Non-Goals

**Goals:**
- A minimal, conventional update endpoint and a dialog that reuses existing patterns.

**Non-Goals:**
- Editing the secret, or creating a platform inline in the edit dialog. Users create platforms from the platform manager or the add-account dialog.
- Re-sorting or re-filtering the list after an edit. The card stays where it is until the next reload, even if it no longer matches the active search.
- Optimistic UI.

## Decisions

### D1. `PATCH` with optional fields, following `renamePlatform`
`PATCH /api/user-platforms/{id}`, registered beside the other binding routes. The handler:
1. `readJSONBody`. For `accountName` and `platformId`, a field that is present but not a string gives 400 (`"Account name must be a string"` / `"Platform ID must be a string"`). Absent fields are ignored, and unknown fields such as `secret` are ignored.
2. `ownedBinding` gives 404 or 403.
3. With no fields present, it writes the current binding with 200 and no store write.
4. If `platformId` changes, `platformByID` gives 404 for an unknown platform.
5. It computes the resulting `(platformId, accountName)`. If that differs from the current pair, `BindingByAccount` is checked, and a hit with another id gives 409.
6. `store.UpdateBinding(ctx, id, platformID, accountName)` runs `UPDATE ... SET "platformId"=?, "accountName"=?, "updatedAt"=? WHERE "id"=?` in a transaction and re-selects with `bindingSelect`. `ErrConflict` from the unique index maps to 409 for races. A platform deleted between the check and the update maps to 404: the foreign key reports a violation, so `store.ErrNotFound` is checked as in create.
- *Why PATCH over PUT:* the body is partial, which matches the users endpoints. `PUT` on platforms predates this and is not changed.
- *Account name is not trimmed or length-checked on the server,* consistent with create. The client trims.

### D2. Store `UpdateBinding`
Signature `UpdateBinding(ctx, id, platformID, accountName string) (Binding, error)`. It returns `ErrNotFound` when no row is affected and `ErrConflict` on a unique violation. The existing `wrapRowError` and `checkAffected` helpers do the mapping. Tests cover a rename, a platform move, a conflict, a missing id, and `updatedAt` advancing with the injected clock.

### D3. Frontend service and store
- `userPlatformsService.update(id, { platformId, accountName })` sends `PATCH`.
- Store action `updateUserPlatform(id, patch)` calls the service and replaces the matching item in `userPlatforms` with the response, keeping its position. It does not touch `otpData`, so the card's code and countdown continue. On 404 it removes the item locally, as when a refresh reports a missing binding, and rethrows so the dialog can show the message.
- `errors.ts`: a new operation `updateBinding` with fallback key `errors.updateUserPlatformFailed`, mapping 404 to `errors.bindingNotFound`, 409 to `errors.bindingExists`, and platform 404 to `errors.platformNotFound`. The two 404s are told apart by the server message, `User platform not found` or `Platform not found`, using the existing message-matching approach if `errors.ts` has one; otherwise it adds a small check on `message`. New i18n keys in all three locales: `dashboard.editBinding` ("Edit binding" / "编辑绑定" / "編輯綁定") and `errors.updateUserPlatformFailed`.
- Store tests in `web/test/` cover in-place replacement, an untouched `otpData`, and removal on 404.

### D4. `EditBindingModal`
New `web/src/components/dashboard/EditBindingModal.tsx`, built on `Modal`, with the `select` plus account-name input, `FormErrors`, and inline field errors copied from `BindAccountModal`'s patterns. Validation reuses `validateBinding` minus the secret rule, or a small `validateBindingEdit` helper in `utils/binding-form.ts` with a unit test. When nothing changed, it closes without a request. It is opened from `Dashboard.tsx` through a callback passed to `AccountCard`, the same way delete is wired. The card's menu button is recorded as the return-focus target, with the list heading as the fallback when the card was removed (404).
- The platform list comes from `usePlatformsStore`. If platforms failed to load, the dialog shows the existing retry banner.
- The success notice uses `announce(t("common.success"))`.

## Risks / Trade-offs

- [The edited card may no longer match the active search] → Accepted. It is corrected on the next search or reload. This avoids cards jumping away under the user right after saving.
- [A race between the duplicate pre-check and the update] → The unique index is the final guard, and `ErrConflict` maps to 409.
- [Three planned changes edit `AccountCard.tsx`] → The later merge rebases and re-verifies the card's menu and layout.

## Migration Plan

No schema or data migration. The API is additive, so older clients are unaffected. Rollback is reverting the PR. No version bump.
