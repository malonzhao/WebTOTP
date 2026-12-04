## Why

WebTOTP can silently produce wrong codes, and it can silently destroy secrets:

- Secret input is not validated. The decoder reads every character outside the Base32 alphabet as zero bits, so a pasted `otpauth://` URI, a hex key, or a secret with `8` or `9` is saved and then yields codes that never match. A secret entered with Google-style spaces through the API gives `035672` where the real service expects `324550`. The web app strips whitespace before sending, so the same secret gives different codes depending on how it was entered.
- Platforms are shared by every user, and deleting one cascades to every user's bindings on it. The confirmation dialog only says the action cannot be undone, so one click can remove TOTP secrets, possibly other users' secrets, and lock people out of their accounts.
- Binding responses still include `encryptedSecret`, which no client uses and which helps an offline attack on a weak `ENCRYPTION_KEY`.
- Search treats `%` and `_` as wildcards, contrary to the spec's "contains" wording.

The decision for this change is to fix correctness only: no `otpauth://` import, no new algorithms. Deleting a platform that is still in use is refused rather than cascaded.

## What Changes

- **BREAKING (API)**: `POST /api/user-platforms` normalizes `secret` (removes whitespace and hyphens, upper-cases, drops `=` padding) and rejects it with 400 unless the result is 16 to 256 characters of the Base32 alphabet `A–Z2–7`. An `otpauth://` URI is rejected with a message that asks for the secret itself. The normalized form is stored.
- Decoding of stored secrets skips whitespace and hyphens instead of reading them as zero bits. Codes of stored secrets without those characters do not change; secrets stored with spaces start producing the codes their service expects.
- **BREAKING (API)**: `DELETE /api/platforms/{id}` answers 409 and deletes nothing while any binding refers to the platform. The web app explains that the accounts using the platform must be deleted first.
- **BREAKING (API)**: binding responses no longer contain `encryptedSecret`.
- Search matches `%`, `_`, and `\` literally.
- The web form applies the same normalization and validation while typing, shows a specific message for a URI or invalid characters, and keeps the secret out of password managers.

## Non-goals

- Importing `otpauth://` URIs or QR codes; SHA-256/SHA-512, 8-digit codes, or other periods.
- Making platforms private per user (data-model change, decided against).
- Rewriting stored secrets. Stored values stay as they are; only their decoding of whitespace and hyphens changes.

## Capabilities

### New Capabilities

- `web-client`: secret input feedback and the refused platform deletion. This change is the first planned web change to be archived, so it creates the main spec with the capability's full Purpose; `fix-web-session-and-code-refresh` and `improve-web-feedback-i18n-and-accessibility` add their requirements to it.

### Modified Capabilities

- `totp-bindings`: secret validation and normalization on create, response fields, literal search, decoding of whitespace and hyphens (the decoding requirement is renamed because it no longer matches earlier releases for those characters), encrypted-format scenario.
- `platform-catalog`: deleting a platform that has bindings is refused.
- `data-persistence`: referential integrity no longer promises that deleting a platform deletes its bindings through the system.
- `account-dashboard-actions`: "Add account from the floating group" no longer says the dialog's fields and validation behave as before, since the secret field changes here.
- `api-conventions`: the "requests that succeeded in earlier releases" rule gains the secret-format exception, next to the non-JSON body exception that `align-specs-and-backend-maintenance` adds.

## Impact

- **Code**: `internal/totp` (normalization, validation, decoding), `internal/httpapi` (create binding, delete platform, binding view), `internal/store` (literal `LIKE` with `ESCAPE`, an existence check for bindings of a platform), `web/src/pages/Dashboard.tsx`, `web/src/utils/secret.ts`, `web/src/types/index.ts`, and the three locale files.
- **Test data**: `testdata/golden.json` (24 TOTP vectors and the codes of 2 legacy bindings change), the replay expectations for `testdata/contract.json` in `internal/httpapi/contract_test.go`, and new `testdata/secret-normalization.json`.
- **API clients**: only the bundled web app, updated here. Scripts that post non-Base32 secrets or rely on platform cascade deletion get 400 or 409.
- **Data**: no migration. v1.2.0 decodes normalized secrets to the same codes, so rollback is unaffected.
- **Order**: fourth of the planned changes. It follows `align-specs-and-backend-maintenance`, whose non-JSON exception its `api-conventions` block keeps. `fix-web-session-and-code-refresh`, `modernize-web-tooling-and-structure`, and `improve-web-feedback-i18n-and-accessibility` follow and rebase on it: all three edit `Dashboard.tsx` and the locale files; `modernize` splits the add-account form, the delete dialog, and platform management changed here and rewrites `web/src/types/index.ts`; `improve-web-feedback` maps the 409 of a platform deletion to `platforms.inUse`.
