# Proposal

## Why

The privacy mask added in v2.1.0 only hides codes and account names on screen. The list and code endpoints still return every account name and every current code in plain text, so anyone who opens the browser's developer tools on a signed-in session, or captures the traffic, reads all of them without the secondary password. Plain text should leave the server only for the card the user chose to show or copy, after the secondary password was verified.

## What Changes

- **BREAKING** `GET /api/user-platforms`, `POST /api/user-platforms`, and `PATCH /api/user-platforms/{id}` no longer return `accountName`. Search still matches account names on the server.
- **BREAKING** `POST /api/user-platforms/otp/batch` no longer returns `token`; `items` keep the `id` of every available binding, and `unavailable`, `serverTime`, and `expiresAt` stay, so the dashboard can keep its countdown and its unavailable states.
- **BREAKING** `POST /api/user-platforms/{id}/otp` is removed and answers 404.
- **BREAKING** `POST /api/users/secondary-password/verify` answers 200 with a reveal grant that is valid for 5 minutes, instead of 204.
- New `POST /api/user-platforms/{id}/reveal` returns one binding's account name and current code for a valid reveal grant, or for a card grant of that binding issued when the card was shown. Each card grant ends 5 minutes after its card was shown. Grants stop working when the user signs out, changes the sign-in password, or sets, changes, or clears the secondary password. Every successful reveal is logged without the account name or the code.
- Copying a masked card's code asks for the secondary password like showing it, unless the verification window is open, and the card stays masked. Without a secondary password, showing and copying both lead to settings, whether or not a window is open.
- The dashboard keeps plain text only for shown cards, in memory, and drops it with their mask. Button names of masked cards use the platform name, because the account name is no longer available.
- Merging publishes v3.0.0.

Not in scope: HTTPS. Without it, the plain text of a shown or copied card and the typed secondary password can still be captured in transit. This change narrows what is exposed to the cards the user chooses.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `totp-bindings`: binding responses drop `accountName`, batch codes drop `token`, the single-code route is removed, and the reveal route is added.
- `user-account`: verification returns a reveal grant.
- `privacy-mask`: showing and copying fetch plain text from the reveal route, copying while masked asks first, the window is the grant's lifetime, no secondary password always leads to settings, and masked button names use the platform name.
- `account-dashboard-actions`: clicking a masked code asks as copying does.
- `web-client`: copying a masked code over plain HTTP still works after it is fetched.

## Impact

- Backend: `internal/auth` (reveal and card grants), `internal/httpapi` (bindings handlers, the reveal route, verify, `respond.go`, routes, reveal logging), and their tests, including the recorded contract replay in `contract_test.go`.
- Frontend: `services/api`, `types`, the user-platforms, privacy, and auth stores, `useOtpTicker`, `AccountCard`, `RevealDialog`, `ConfirmDeleteModal`, `EditBindingModal`, `Dashboard`, `utils/privacy.ts` and `copy-code.ts`, the three locale files, and tests under `web/test/`.
- API clients other than this web app that read `accountName`, batch `token`, the single-code route, or a 204 from verify break; this is a major release.
- No database migration and no new dependency. README feature lists describe the change.
