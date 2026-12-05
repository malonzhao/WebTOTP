# Proposal

## Why

Most services offer TOTP setup as a QR code, and password managers and other authenticators export it as an `otpauth://totp/...` link. Today the add-account dialog rejects such a link and asks the user to find the bare secret, then type the platform and account name by hand. Accepting the link when it is pasted removes that friction, and the copy step that introduces typos.

## What Changes

- When an `otpauth://totp/` link is pasted or typed into the secret field of the add-account dialog, the dialog parses it in the browser. It replaces the field's value with the secret from the link, fills the account name if that field is empty, and, if no platform is selected, selects the existing platform whose name matches the link's issuer, ignoring letter case and surrounding spaces. If no platform matches, it opens the inline "Add platform" form with the issuer prefilled and does not create it. A short note says what was filled in.
- Only links compatible with WebTOTP's codes are accepted: type `totp`, algorithm SHA1 (or absent), 6 digits (or absent), and a 30-second period (or absent). Other links get a specific message saying they are not supported, and nothing is filled in.
- Malformed links and links without a secret get a specific message.
- The server API is unchanged and still rejects links in `secret`. The client sends only the extracted secret.
- QR-code image scanning is out of scope.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `web-client`: the secret-input feedback requirement changes for pasted links, and new requirements define link parsing and form filling.

## Impact

- Frontend only: a new pure parser `web/src/utils/otpauth.ts` with tests in `web/test/otpauth.test.cjs`, plus `web/src/utils/binding-form.ts` and `web/src/components/dashboard/BindAccountModal.tsx`. The three locale files get new and updated messages.
- No API, data, or dependency changes. No version bump.
- Overlap: `polish-dashboard-interactions` changes the secret field's visibility toggle in `BindAccountModal.tsx`. The later merge rebases and re-verifies.
