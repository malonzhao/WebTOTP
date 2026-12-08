# Proposal

## Why

The dashboard shows every one-time code and every account name in plain text as soon as the user signs in, so anyone who glances at the screen, or picks up a signed-in device for a moment, sees them. Users want the codes and account names hidden by default and shown only after a second, separate check. Separately, the platform manager grows taller than the viewport once there are many platforms, so the whole overlay scrolls and the dialog's title and close button leave the screen.

## What Changes

- **Dialogs fit the viewport.** Every dialog is limited to the viewport height. Its title bar stays in place and its content scrolls inside the dialog. In the platform manager, the "Add platform" button and alerts stay in place and only the platform list scrolls.
- **Masked by default.** After sign-in, each card shows its code as asterisks (`*** ***`) and its account name as a fixed run of asterisks. Platform names, avatars, the countdown text and bar stay visible. Account names are also masked everywhere else the dashboard shows them: notices in the toast, the deletion notice, and the delete confirmation.
- **Copy while masked.** The copy button and a click on the masked code still copy the real code, so everyday use needs no extra step. The copy notice does not name the account while its card is masked.
- **Show/hide on each card.** Each card gets an eye button left of its actions menu that shows or hides only that card's code and account name. Showing a card asks for the secondary password unless a verification in the last 5 minutes opened a verification window; within that window other cards are shown without asking again. Hiding a card needs nothing. The floating group keeps its two buttons.
- **Plain text ends on its own.** Each shown card returns to masked 5 minutes after it was shown. Every card is masked at once, and the verification window ends, when the page becomes hidden, on sign-out or session end, and when the secondary password changes; this also masks every card in other open tabs. Hiding one card or one card's time limit affects only its tab. A reload or new tab starts masked. Showing never spreads to other tabs.
- **Edit asks first.** Choosing "Edit binding" on a masked card asks for the secondary password unless the verification window is open, then shows that card and opens the editor.
- **No secondary password yet.** When the user has not set one, a card's eye button opens a short explanation with a button that goes straight to the new secondary-password section of the settings dialog. The card stays masked.
- **Secondary password in user settings.** The settings dialog gets a third section, "Secondary password". Setting it the first time requires the sign-in password. Changing it accepts either the current secondary password or the sign-in password, which is also the path for a forgotten secondary password. Clearing it requires the sign-in password. It must be 6 characters to 72 bytes long, and when the sign-in password is used for the check it must differ from it; changing with the current secondary password does not compare the new value with the sign-in password, so the route cannot be used to test sign-in passwords.
- **New API.** `PUT /api/users/secondary-password` sets or changes it, `DELETE /api/users/secondary-password` clears it, and `POST /api/users/secondary-password/verify` checks it. The profile gains `hasSecondaryPassword`. Wrong passwords on these routes answer 403, and repeated failures are throttled per user with `Retry-After`. Existing routes and responses are otherwise unchanged; the list and code endpoints still return account names and codes.
- **Storage.** A startup migration adds a nullable `secondaryPassword` column (bcrypt hash) to `users`. v1.2.0 can still start on the upgraded database.

The masking is a screen-privacy control: it keeps codes and account names off the screen, but anyone who can use the signed-in browser's developer tools can still read API responses. This is recorded as a non-goal in design.md.

## Capabilities

### New Capabilities

- `privacy-mask`: how the web app masks codes and account names by default, shows them card by card after the secondary password is verified, returns cards to masked on their own, and guides the user when no secondary password is set.

### Modified Capabilities

- `user-account`: the profile reports `hasSecondaryPassword`, and new requirements cover setting, changing, clearing, verifying, and throttling the secondary password.
- `data-persistence`: a new requirement for how the secondary password is stored and added to existing databases while v1.2.0 stays able to use them.
- `account-dashboard-actions`: clicking or selecting a code, editing a binding, and the deletion notice follow the card's mask.
- `web-client`: dialogs fit the viewport with internal scrolling, the hidden-value toggle covers the secondary-password fields, and manual selection of a code yields digits only when it is shown.

## Impact

- Backend: `internal/store` (migration 3, `User.SecondaryPasswordHash`, set and clear queries), `internal/httpapi` (three routes, profile field, a per-user verification limiter, failure logging), tests in both packages and `testdata/contract.json` if it lists routes.
- Frontend: `web/src/components/common/Modal.tsx`, `PlatformManager.tsx`, a shared tooltip taken out of `FloatingActionButton.tsx`, `AccountCard.tsx`, `ConfirmDeleteModal.tsx`, `UserSettingsForm.tsx`, `DashboardHeader.tsx`, `pages/Dashboard.tsx`, a new privacy store and unlock and guidance dialogs, `services/api/auth.ts`, `auth.store.ts` and `session-reset.ts`, error descriptions, and the three locale files. Tests under `web/test/`.
- No new dependencies. Merging a `feat/` PR publishes a minor version.
