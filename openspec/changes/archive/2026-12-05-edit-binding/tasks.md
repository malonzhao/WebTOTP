# Tasks

## 1. Backend

- [x] 1.1 Add `UpdateBinding` to `internal/store/bindings.go` with tests in `internal/store/bindings_test.go` for a rename, a platform move, a conflict, a missing id, and `updatedAt` (design D2); verify with `make test`
- [x] 1.2 Add the `PATCH /api/user-platforms/{id}` route and handler (design D1), with tests in `internal/httpapi/bindings_test.go` for every scenario in the `totp-bindings` delta (rename, move, codes unchanged, empty body, non-string, unknown platform, other user, unknown binding, clash, unchanged values, ignored secret); verify with `make test` and `make lint`

## 2. Frontend data layer

- [x] 2.1 Add `userPlatformsService.update`, the store action `updateUserPlatform`, and the `updateBinding` error mapping and i18n keys (design D3), with tests under `web/test/` for in-place replacement, untouched codes, removal on 404, and the error keys; verify with `cd web && npm test` and `make lint`

## 3. Edit dialog

- [x] 3.1 Add `EditBindingModal.tsx` and the edit validation helper with a unit test, add "Edit binding" above "Delete binding" in the card menu, and wire it in `Dashboard.tsx` (design D4); verify `make lint` and `make build`, and in the browser every `account-dashboard-actions` delta scenario (open, cancel with focus return, save, blank name, duplicate, deleted elsewhere, no change), keyboard-only operation of the menu and dialog, and both themes at 375 px and 1280 px in all three languages

## 4. Integration acceptance

- [x] 4.1 Run `make lint`, `make test`, and `make build` on the implementation head and confirm all pass
- [x] 4.2 In an isolated local environment (separate SQLite file, existing `.env` untouched), exercise the edit flow end to end, including a codes-unchanged check before and after an edit, and re-run the card-menu layering and focus scenarios of `account-dashboard-actions`

## Workflow follow-up

- If `polish-dashboard-interactions` or `unify-web-visual-style` merges first, rebase onto the new `main`, resolve `AccountCard.tsx`, and repeat 4.1 and 4.2.
- Follow the OpenSpec closing sequence in `CLAUDE.local.md` on `feat/edit-binding`.
