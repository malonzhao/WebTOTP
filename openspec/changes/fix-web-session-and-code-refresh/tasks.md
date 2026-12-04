# Tasks

## 1. UI plan

- [x] 1.1 Before editing any component, use the `ui-ux-pro-max` skill to produce a short UI plan for the visible parts of this change: the server-unavailable state with retry, per-operation error placement and retry actions, the per-card "unavailable" state, and the two-span code display. Verify that the plan is attached to the PR and that later tasks follow it.

## 2. Batch code API

- [x] 2.1 Add `BindingsByIDs` to `internal/store` (one query scoped to the user, joined with platforms). Verify with store tests for own, missing, and foreign ids.
- [x] 2.2 Change `POST /api/user-platforms/otp/batch` to return `items` and `unavailable` per design decision 4, keeping the single-code endpoint's statuses, and log undecryptable bindings at warning level. Verify with httpapi tests for the four scenarios of the `totp-bindings` delta and an unchanged single-code test, and update the contract fixtures with the intentional difference noted.

## 3. Session handling

- [x] 3.1 Rework the client interceptor and `refreshTokens()` per design decision 1, introducing `ServerUnavailableError`. Replace the `web/test/auth.test.cjs` case that expected sign-out on a second 401 with cases for: second 401 after a successful refresh keeps the session; refresh rejected with 401 ends it; network error and 503 during refresh keep it. Verify with `npm --prefix web test`.
- [x] 3.2 Make `initializeAuthState()` keep tokens on `ServerUnavailableError`, expose an `unavailable` state, and show it with a retry action in the app shell. Verify with a web test for startup with an unreachable server followed by a successful retry.
- [x] 3.3 Implement cross-tab sharing per design decision 2 (`authGeneration`, `storage` listener, adopt-on-401). Extend `web/test/auth-harness.cjs` so two instances can share one `localStorage` stub that dispatches `storage` events to the other instance. Verify with web tests that simulate two tabs through it: sign-out propagates, concurrent refreshes leave both tabs signed in, and a password change in one tab leaves the other signed in.
- [x] 3.4 Load the profile in `login()` and narrow the reset condition in `main.tsx` per design decision 3. Verify with a web test that signing in and then loading the profile does not reset the bindings store.
- [x] 3.5 Add `reportError()` and replace every `console.error`, `console.warn`, or `console.log` that receives a raw error, including the startup warning in `App.tsx`. Verify with `grep -rnE "console\.(error|warn|log)" web/src` showing only `reportError`, and with a web test that a failed login logs no password or token.

## 4. Bindings, codes, and errors

- [x] 4.1 Split the bindings store errors into `listError`, `loadMoreError`, and `codesError`, return create and delete errors to callers, and do the same for the platforms store; update the Dashboard banners and dialogs so each retry repeats its own operation. Verify with web tests for the two `Errors are shown where they occur` scenarios.
- [x] 4.2 Handle `unavailable` in code refreshes (remove `not_found`, mark `undecryptable`), move expiry to `performance.now()`, and add `refreshOTPs(ids, { force: true })` per design decision 6 for the floating "Refresh all codes" button. Verify with web tests for the two `Codes stay current and recover from failures` scenarios, using a fake monotonic clock and a wall clock moved back by one minute, and for the `account-dashboard-actions` scenarios `Activation during the back-off`, `Undecryptable accounts are not requested`, and `Valid codes are left unchanged`.
- [x] 4.3 Fix pagination per design decision 7 (initial `hasMore`, de-duplication, platform pages of 100, new platform first). Verify with web tests for the two `Each binding appears once` scenarios and the platform order.

## 5. Copy and forms

- [x] 5.1 Implement the clipboard fallback in a `.ts` module and the two-span code display per design decision 8. Verify with a web test of the module that stubs a missing `navigator.clipboard`, and in the browser check of 6.2.
- [x] 5.2 Move login and password validation into a `.ts` module per design decision 9, relax the login form to non-empty checks, and fix the password form's special-character rule and equal-password check. Verify with web tests of the module for the two `Client-side validation accepts what the API accepts` scenarios.
- [x] 5.3 Reset the settings dialog's success and error state whenever it opens, and block resubmission while a request is pending or after success, with the state kept in the auth store per design decision 9. Verify with web tests of the store for the two `The settings dialog starts clean` scenarios, and in the browser check of 6.2.

## 6. Integration checks

- [ ] 6.1 Run `make lint`, `make test`, `make build`, and `openspec validate fix-web-session-and-code-refresh --strict` on the final local head. Verify that all pass and record the head SHA.
- [ ] 6.2 Browser acceptance against `bin/webtotp` over the LAN IP on plain HTTP, in light and dark themes and at a narrow (375 px) and wide viewport, using the keyboard for each flow: wrong current password keeps the session; opening settings after sign-in keeps the list; stopping and restarting the server during a page load shows the retry and recovers; after a code refresh fails while the server is stopped and the server is restarted, activating "Refresh all codes" within five seconds requests codes at once; sign-out in one tab signs out the second; deleting a binding with `curl` makes only that card disappear; copy works and pastes six digits. Record the observations, and list as not validated any scenario that a visible browser tab cannot exercise, such as background-tab suspension.

## Workflow follow-up

- The PR body records the background, scope, base and head SHAs, the UI plan, the evidence from groups 2–6, and remaining limitations.
