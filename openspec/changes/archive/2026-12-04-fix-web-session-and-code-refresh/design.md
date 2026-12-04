# Design

## Context

See `proposal.md` for the motivation and the specs in this change for the required behavior. Facts that shape the approach:

- `web/src/services/api/client.ts` wraps axios. Its response interceptor refreshes on a 401 from any URL not containing `/auth`, retries once, and calls `expireAuthentication()` on a second 401 (`_retry`). Before refreshing, it retries with the stored access token when that differs from the one the request sent. `refreshTokens()` calls `expireAuthentication()` on any failure, including network errors. Refreshes within one tab are coalesced through `refreshRequest`.
- `web/src/stores/auth.store.ts` persists `tokens` and `isAuthenticated` under `auth-storage`; tokens are also stored as `accessToken` and `refreshToken` in `localStorage`. `login()` does not set `user`. `initializeAuthState()` calls `handleTokenExpired()` on any error.
- The server answers a wrong current password with 401. Logging out ends every session of the user, and a password change ends the other sessions and returns a new token pair, which `updatePassword()` stores.
- `web/src/main.tsx` resets the bindings store when `isAuthenticated` turns false or `user?.id` changes, including the change from `null` to the first loaded id.
- `web/src/stores/user-platforms.store.ts` keeps one `error` for list, load more, create, delete, and codes; `refreshOTPs` clears it on every run. Codes are requested in batches of up to 200 for bindings whose `localExpiresAt` (based on `Date.now()`) has passed; failures set `retryAt` 5 seconds ahead.
- `web/src/pages/Dashboard.tsx` has a floating "Refresh all codes" button whose `refreshAll()` passes every loaded binding to `refreshOTPs` and shows a busy state until it settles; the card menu has no refresh item. During the backoff `refreshOTPs` returns without a request, so the button has no effect after a failure.
- `internal/httpapi/bindings_handlers.go` `codes()` loads each binding with its own query, returns 404 or 403 for the first unknown or foreign id, and 500 when any secret fails to decrypt. The single-code endpoint uses the same function.
- The Web Locks API is only available in secure contexts, and many deployments are served over plain HTTP on a LAN, so cross-tab coordination cannot rely on it.
- The web tests in `web/test/*.test.cjs` load the stores, client, and services through `web/test/auth-harness.cjs`, which transpiles `.ts` modules only, replaces the axios adapter, and has no DOM; they run with `node --test`. Each `setup()` creates its own `localStorage` stub, so two instances cannot share storage or receive `storage` events. Form validation lives in `LoginForm.tsx` and `UserSettingsForm.tsx`, and copying in `Dashboard.tsx`, where the harness cannot reach them.
- `web/src/App.tsx` logs a startup failure with `console.warn` and the raw error.

## Goals / Non-Goals

**Goals:**

- Sessions end only for an authoritative reason, in every tab at once.
- One bad binding never hides the codes of the others.
- Every visible error belongs to one operation and can be retried there.

**Non-Goals:**

- Moving tokens out of `localStorage`.
- Changing the single-code endpoint or its error statuses.
- Restructuring components beyond what these fixes need; that is `modernize-web-tooling-and-structure`.

## Decisions

### 1. When the client ends a session

The response interceptor keeps one retry per request. The session ends only in two cases: `refreshTokens()` receives a 401 from `/auth/refresh`, or no refresh token is stored. A retried request that fails again, with 401 or otherwise, is rejected to its caller and the session stays. Errors without a response (network, timeout) and 5xx responses from refresh or from startup validation are rethrown as a `ServerUnavailableError` and never clear tokens. `initializeAuthState()` sets an `unavailable` state instead of signing out, and the app shell shows a retry action that runs the validation again.

This alone fixes the wrong-password sign-out: the refresh succeeds, the retried `PATCH /users/password` fails with 401, and the error reaches the settings dialog. The dialog shows it as an incorrect current password.

Alternative: change the API to answer a wrong current password with 400. Rejected: `harden-authentication-and-secrets` kept 401 for this case in the `user-account` spec, and the client must not treat business errors as session expiry anyway.

### 2. Cross-tab session sharing without locks

- Every write of tokens, including the pair returned by a password change, also stores a monotonically increasing `authGeneration` in `localStorage`. Other tabs receive the `storage` event: new tokens replace the in-memory copy; removed tokens sign the tab out immediately.
- `refreshTokens()` remembers the refresh token it sent. If the refresh fails with 401 and `localStorage` now holds a different refresh token, another tab won the race: the tab adopts the stored tokens, resolves the refresh with them, and keeps the session. Because the losing tab can receive its 401 before the winning tab has stored the new pair, a 401 with the stored refresh token still unchanged waits up to two seconds for a token change from another tab before ending the session.
- Sign-out removes the tokens, which the other tabs see through the `storage` event. A refresh that succeeds after the stored tokens were removed does not store its pair and revokes it with a best-effort logout.
- When a tab adopts tokens whose subject differs from the subject of its previous access token, another user signed in: the tab clears and reloads the account list and loads the new profile.
- A password change in one tab ends the server sessions of the other tabs' old tokens, so those tabs must use the new pair: they receive it through the `storage` event, and a request already sent with the old token retries with the stored one instead of refreshing.

Alternative: the Web Locks API (`navigator.locks`) to serialize refreshes across tabs. Rejected as the primary mechanism because it is unavailable over plain HTTP. The adopt-on-401 rule covers the race in all contexts.

### 3. User identity from the start

`login()` fetches the profile after storing the tokens and sets `user` before `isAuthenticated` becomes true. The subscription in `main.tsx` resets the bindings store only when `isAuthenticated` turns false or when both the previous and the next `user.id` are non-null and differ.

### 4. Batch codes with partial results

The store gets `BindingsByIDs(ctx, userID, ids)`, one query with `WHERE "id" IN (...) AND "userId" = ?`, joined with platforms. The batch handler builds `items` for bindings it found and decrypted, and `unavailable` for the rest, both in request order: `not_found` for ids missing from the result, which includes other users' bindings, and `undecryptable` for decryption failures. A decryption failure is logged at warning level with the binding id. All codes use one clock sample, as before.

The single-code endpoint keeps its current behavior (404, 403, or 500) through its own path, so its contract does not change.

The client handles `unavailable`: `not_found` ids are removed from the list and `total` is decremented; `undecryptable` ids get a per-card "unavailable" state that is not retried until the list reloads.

### 5. Scoped error state

The bindings store keeps `listError`, `loadMoreError`, and `codesError`; create and delete return their errors to the calling dialog instead of storing them. The platforms store keeps `loadError` only; create, rename, and delete return errors to the caller. Each banner's retry action calls the operation it reports. Starting a code refresh no longer clears list errors.

### 6. Code timing on a monotonic clock

`localExpiresAt` becomes a `performance.now()` deadline: `receivedAt + (expiresAt − serverTime) − rtt/2`, with `receivedAt` and the round trip measured with `performance.now()`. The ticker compares against `performance.now()`. Because `performance.now()` can stop while the device sleeps, each code also keeps a wall-clock deadline computed the same way from `Date.now()`, and a code counts as expired when either deadline has passed; a wall clock moved backwards only lengthens the wall-clock deadline, so the monotonic one still applies. The visibility and `online` handlers that already trigger a refresh stay. `refreshOTPs(ids, { force: true })` ignores the backoff and keeps every other rule: it joins an in-flight request first, requests only bindings whose code has expired or is missing, skips bindings marked undecryptable until the list reloads, and sets a new backoff when it fails. The floating "Refresh all codes" button calls it with every loaded binding; automatic refreshes never force.

### 7. Pagination

`hasMore` starts as `false` and `nextPage` as `null` until the first page succeeds. Appending a page skips ids already in the list. The platforms store requests pages of 100 (the API maximum) and stops when a page is empty or the total is reached. A newly created platform is inserted at the start, matching the API's newest-first order.

### 8. Copy and display

`copyCode()` uses `navigator.clipboard.writeText` when available; otherwise it fills an off-screen `textarea`, selects it, and calls `document.execCommand('copy')`, reporting failure when that returns `false`. `copyCode()` lives in a `.ts` module under `web/src/utils/` so the web tests can call it with a stubbed `navigator` and `document`. The code is rendered as two spans with a CSS gap instead of a literal space, so a manual selection copies six digits.

### 9. Validation and diagnostics

The login form checks only that both fields are non-empty. The password form's special-character rule becomes "any character that is not a letter or digit", and it rejects a new password equal to the current one. Both validation functions move into a `.ts` module, and the settings dialog's reset and resubmission guard move into the auth store, so the web tests can exercise them. A `reportError(context, error)` helper logs `context`, the request method, path, and status, and the error class name, and replaces each `console.error`, `console.warn`, or `console.log` call that passed a raw error.

## Risks / Trade-offs

- [The batch API change breaks clients that expect 404 or 403] → The only client is the bundled web app, updated in the same change. The single-code endpoint keeps its statuses.
- [Adopting another tab's tokens after a 401 could mask a real revocation] → It happens only when the stored refresh token changed after the request was sent, which means another tab obtained it after this one started; a revocation removes tokens and signs every tab out.
- [`document.execCommand('copy')` is deprecated] → Used only as a fallback where the Clipboard API is missing, and failure is reported to the user.
- [A forced refresh bypasses the backoff during an outage] → The button stays busy until its request settles, so presses never overlap and each press sends at most one batch; automatic retries still back off.
- [Session kept during a long outage shows stale data] → Codes stop refreshing, are hidden when they expire, and the unavailable banner offers retry.
