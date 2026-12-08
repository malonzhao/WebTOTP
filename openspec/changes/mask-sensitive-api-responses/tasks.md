# Tasks

## 0. Baseline

- [x] 0.1 Confirm that `feat/server-side-privacy-mask` starts at `0df2ae98d203b4ecb46f0d8bfa3261e8f08f061d`, that remote `main` has not moved, and that the latest CI and Release runs on it passed. Verify with `git merge-base HEAD origin/main`, `git rev-parse origin/main`, and `gh run list --branch main --limit 2`.

## 1. Grants

- [x] 1.1 Add reveal and card grants to `internal/auth` (design D1): issue with `typ`, `sub`, `sv`, `sp`, optional `bid`, `iat`, and `exp` 5 minutes later, signed with the access secret; verify signature, type, and expiry against an injected clock. Write unit tests for issue and verify, expiry at 5 minutes, wrong type (an access or refresh token used as a grant and the reverse), tampering, and the `sp` digest changing with the hash. Verify with `go test ./internal/auth/...`.

## 2. API

- [x] 2.1 Make `POST /api/users/secondary-password/verify` answer 200 with `revealGrant` and `revealGrantExpiresAt` (design D3), keeping its 400, 403, 409, and 429 behavior, throttling, and failure logging. Update the verify handler tests and the `user-account` scenarios. Verify with `go test ./internal/httpapi/ -run Secondary`.
- [x] 2.2 Add `POST /api/user-platforms/{id}/reveal` with the order of design D2, card grants for `show` with a reveal grant, and the `binding revealed` info log. Write handler tests for every scenario of "Reveal one binding with a grant", "Card grants keep a shown card current", "Grants expire and are revoked", and "Reveals are logged", including no throttling after more than 5 bad grants and a captured log that contains neither the account name nor the code. Verify with `go test ./internal/httpapi/ -run Reveal`.
- [x] 2.3 Drop `accountName` from every binding response, drop `token` from batch items, and delete the single-code route (design D3). Update the binding, batch, and contract tests, declaring the removed keys and the single-code 404 in `contract_test.go`; keep a test that `search` still matches account names. Verify with `go test ./internal/httpapi/...` and `make lint`.

## 3. Client data and state

- [x] 3.1 Update `types`, `services/api` (verify returns the grant, new `reveal`, batch without tokens), and `user-platforms.store.ts` (no `accountName`, `OTPEntry` without `token`, update merges the response without `accountName`). Adjust the tests in `web/test/` that read these fields. Verify with `cd web && npm test`.
- [x] 3.2 Rework `privacy.store.ts` per design D4: `grant` replaces the window timestamp, `plain` holds shown cards' text, card deadlines come from `cardGrantExpiresAt`, and every masking path clears `plain` and the grant. Add `stores/reveal-actions.ts` with `showCard`, `copyCard`, and `refreshShown`, the 403 and 409 handling, and a generation counter that drops late results. Have `useOtpTicker` refresh shown cards when their step ends. Write tests with fake timers for show, copy (not stored), refresh, 403 ending the window, 409 setting the flag, late results after `maskAll` and after a user change, and the cross-tab mask clearing `plain` in `tabs.test.cjs`. Verify with `cd web && npm test`.

## 4. UI

- [x] 4.1 Wire `Dashboard` (reveal request `purpose` adds `copy`; the grant is stored by the auth store's verify action), `RevealDialog`, and `revealGate` (flag before window) per design D5. Route the copy button and code click through one `requestCopy` with the busy state, 300 ms spinner, and `copyCodeAsync` of design D6. Prefill editing and render notices and the delete confirmation from `plain` per design D7. Apply the text of design D8 in all three locales. Update `privacy-display`, `copy`, and locale tests. Verify with `cd web && npm test`, `npm run lint`, and `npx tsc -p tsconfig.app.json --noEmit`.
- [x] 4.2 Update the "Screen privacy" bullet in `README.md` and `README.zh-CN.md`: codes and account names reach the browser only for cards the user shows or copies after verifying, and HTTPS is still needed to protect them in transit. Verify that both READMEs match in meaning.

## 5. Integration acceptance

- [x] 5.1 Run `make lint`, `make test`, and `make build` on the implementation head.
- [x] 5.2 In an isolated environment (separate SQLite file, existing `.env` untouched), record every `/api` response body in the browser and confirm that after sign-in with no card shown no response contains an account name or code, and that showing one card exposes only that card. Then run in both themes, all three languages, and at 375 px and 1280 px:
  - show within and outside the window, plus copy within and outside the window, with the card staying masked after a copy;
  - copy and show without a secondary password while a window is open, which leads to guidance;
  - a shown card keeps its code across a step and masks at its 5-minute limit (browser clock);
  - a grant rejected after the secondary password changes in another tab;
  - the copy busy state, the fetch failure, and the masked clipboard failure;
  - edit, undo deletion, and a search that matches a masked account name.

  Record observations and any untested scenario with its reason.
- [x] 5.3 Start the built server on a copy of a v2.1.0 database and confirm sign-in, listing, reveal, and copy work without a migration. Confirm that `POST /api/user-platforms/{id}/otp` answers 404.

## Workflow follow-up

- Follow the OpenSpec closing sequence in `CLAUDE.local.md` on `feat/server-side-privacy-mask`: commit, sync with remote `main`, archive with the recommended options, commit the archive, run final verification, then push and open the PR titled with `BREAKING (API):` and the acceptance evidence.
- Merging publishes v3.0.0 and needs separate release authorization; recheck the computed version against remote tags before merging.
