## Why

The web app loses sessions and data in everyday situations:
- Entering a wrong current password in the settings dialog signs the user out. The 401 triggers a token refresh, the retry gets 401 again, and the client clears the session; a web test pins this behavior.
- Opening the settings dialog right after signing in empties the account list until reload. `login()` never sets `user`, so loading the profile changes `user.id` and resets the list.
- Network errors and 5xx responses during startup or refresh clear the session.
- Two tabs refreshing at once can sign each other out.
- Once one binding is deleted elsewhere, every card shows "code unavailable" forever: the batch code endpoint fails as a whole on one missing id, and the client retries the same batch every 5 seconds.

Errors from different operations also share one state, so messages appear in the wrong place with the wrong retry action. Pagination can repeat rows. Copying fails on plain-HTTP deployments. `console.error` prints request bodies that contain passwords. None of this is covered by a spec, so nothing prevents it from regressing.

## What Changes

- The API client treats a 401 as an expired session only when the refresh itself is rejected. A request that still fails after a successful refresh returns its error to the caller, so a wrong current password is reported in the dialog. Network errors and 5xx responses never clear the session.
- Tabs share the session: sign-out and token refreshes in one tab apply to the others, and a refresh that loses a race adopts the token another tab stored instead of signing out.
- Login loads the profile, so the user identity is known from the start; the account list resets only when the signed-in user actually changes or the session ends.
- **BREAKING (API)**: `POST /api/user-platforms/otp/batch` returns codes for the available bindings and lists the others in `unavailable` with a reason (`not_found` or `undecryptable`), instead of failing the whole request. Bindings of other users are reported as `not_found`. The client removes missing bindings from the list and marks undecryptable ones on their card.
- Errors are scoped to the operation that failed (list, load more, codes, and each dialog), each with a retry that repeats that operation. The floating "Refresh all codes" button requests codes at once even while automatic retries are backing off after a failure; codes still within their validity window stay unchanged.
- The settings dialog opens with no leftover success or error state from an earlier visit, and its forms cannot be submitted again while a request is pending or after a success.
- Pagination never shows a binding twice, the "Load more" button appears only when another page exists, platforms are loaded in pages of 100 and kept in API order, and code expiry uses a monotonic clock.
- Copying a code falls back to a selection-based copy when the Clipboard API is unavailable, and the displayed grouping no longer inserts a space into a manual copy.
- Login form validation no longer rejects credentials the API accepts. The password rule counts any non-alphanumeric character as special and rejects a new password equal to the current one.
- Diagnostics log the request method, path, and status, never bodies or headers.
- Requirements for these behaviors are added to the `web-client` capability, which `validate-secrets-and-protect-platforms` creates.

## Non-goals

- Visual redesign, localization of server messages, and accessibility fixes. Those are in `improve-web-feedback-i18n-and-accessibility`.
- Splitting `Dashboard.tsx` and the tooling upgrades. Those are in `modernize-web-tooling-and-structure`; this change keeps its edits local to reduce conflicts.
- Token storage location, which is unchanged.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `web-client`: how the browser app keeps and shares a session, loads and refreshes bindings and codes, reports errors, and handles copying and input validation. The main spec is created by `validate-secrets-and-protect-platforms`, which is archived first.
- `totp-bindings`: the batch code endpoint returns partial results with per-id unavailability instead of failing as a whole.
- `account-dashboard-actions`: "Refresh all codes" requests codes immediately during the back-off that follows a failed refresh instead of having no effect until it ends.

## Impact

- **API**: the batch response gains `unavailable`; a request containing unknown or foreign ids now returns 200. The single-code endpoint is unchanged.
- **Code**: `internal/httpapi/bindings_handlers.go`, the `batchView` in `internal/httpapi/respond.go`, and a store query that loads several bindings at once; `web/src/services/api/client.ts`, `web/src/services/api/user-platforms.ts` (the `unavailable` list), `web/src/services/api/platforms.ts` (pages of 100), `web/src/stores/*`, `web/src/main.tsx`, `web/src/App.tsx` (the server-unavailable state with retry), `web/src/components/auth/*`, `web/src/pages/Dashboard.tsx`, new `.ts` modules for copying and form validation, and the three locale files (server unreachable, card unavailable, new password equal to the current one); `web/test/*`, including the case that pinned the sign-out on a second 401 and a harness extension for two tabs.
- **Related changes**: `harden-authentication-and-secrets` (merged in PR #17) already changed the web auth client and store; this plan describes the state after it. Order: fifth of the planned changes. It follows `validate-secrets-and-protect-platforms`, which also edits `Dashboard.tsx`, the locale files, and the platforms store, and creates the `web-client` main spec; this change rebases on it. `modernize-web-tooling-and-structure` should start after this change merges. `dashboard-floating-actions` (merged in PR #19) replaced the card-menu refresh entry with the floating "Refresh all codes" button, which this change extends.
