# Design

## Context

See proposal.md for motivation and the delta spec for the behavior contract.

Planning started on `feat/import-otpauth-links`, branched from remote `main` at `61a23bf346355708a22c6fb3b6039a70c631a2ce` (merge of PR #47, CI passed). Before implementation it was rebased onto `8cc35d0efaa23b2d437966fe403bfec71c03b9c1` (merge of PR #50, CI passed), which includes `polish-dashboard-interactions` (PR #48).

Current state:
- `web/src/utils/secret.ts` `checkSecret(raw)` mirrors the server's `totp.NormalizeSecret`. It returns `error: "uri"` when the trimmed input starts with `otpauth://` (case-insensitive). `binding-form.ts` maps that to `validation.secret.uri` ("This is a setup link, not the key...").
- `BindAccountModal.tsx` keeps `binding` (`platformId`, `accountName`, `secret`) in state, updates it through `changeBinding`, and has inline platform creation (`showInlinePlatform`, `inlinePlatformName`). Platforms come from `usePlatformsStore`.
- The server (`totp-bindings`, "Secret input is validated") rejects links in `secret` with 400. That stays as it is.
- Codes are RFC 6238, HMAC-SHA-1, 30 s, 6 digits (`totp-bindings`).

## Goals / Non-Goals

**Goals:**
- Robust, pure parsing with unit tests, and minimal, predictable form filling.

**Non-Goals:**
- QR-code image decoding or camera access.
- Supporting other algorithms, digit counts, or periods. That would need server-side storage of parameters.
- Bulk import such as `otpauth-migration://` from other authenticator apps.
- Auto-creating platforms.

## Decisions

### D1. Pure parser `parseOtpauth(raw)`
`web/src/utils/otpauth.ts` exports `parseOtpauth(raw: string): OtpauthResult`, where the result is one of:
- `{ kind: "ok", secret, issuer?, account? }`
- `{ kind: "unsupported" }` for type, algorithm, digits, or period
- `{ kind: "invalid" }` for an unparsable link or a missing or empty secret

Parsing:
1. Trim the input with the same whitespace class as `secret.ts`, and require the prefix `otpauth://` case-insensitively.
2. Parse with `new URL()`. For the non-special `otpauth:` scheme, `host` is the type and `pathname` is `/label`. A `TypeError` gives `invalid`.
3. If the type, lower-cased, is not `totp`, return `unsupported`. If `algorithm` is present and its upper-case form is not `SHA1`, or `digits` is present and not `"6"`, or `period` is present and not `"30"`, return `unsupported`.
4. `secret` comes from `searchParams.get("secret")`. When empty or absent, return `invalid`. It is passed through raw, and `checkSecret` validates it later.
5. Label: `decodeURIComponent(pathname.slice(1))`, with malformed escapes giving `invalid`. Split at the first `:`. With a colon, the prefix is the label issuer and the rest is the account; without one, the whole label is the account. Both are trimmed, and empty strings are treated as absent.
6. The issuer comes from the `issuer` parameter when non-empty (URLSearchParams decodes `+` as a space), otherwise from the label issuer.

Tests in `web/test/otpauth.test.cjs` cover the spec scenarios, mixed-case scheme and type, `%3A` in the label, `+` and `%20` in the issuer, a missing label, trailing spaces, and the `invalid` and `unsupported` cases.

### D2. Integration in `secret.ts` and `binding-form.ts`
`checkSecret` keeps returning `"uri"` for any `otpauth://` input, which the server contract requires. The form layer decides what to do: `secretErrorKey` maps a link that `parseOtpauth` reports as `unsupported` to `validation.secret.uriUnsupported`, and anything else to the reworded `validation.secret.uri` ("Couldn't read this setup link. Check that it was copied completely, or enter the setup key itself."). A successfully parsed link never stays in the field, because D3 replaces it. New and reworded keys go into all three locales.

### D3. Filling in `BindAccountModal`
In the secret field's `onChange`, if `parseOtpauth(value)` returns `ok`:
- Set `secret` to the extracted secret. The existing validation then runs on it, and `secretBlurred` stays false.
- If `accountName.trim()` is empty and an account exists, set it.
- If `platformId` is empty and an issuer exists, find a platform with `name.trim().toLowerCase() === issuer.toLowerCase()`. If found, select it; otherwise set `inlinePlatformName = issuer` and `showInlinePlatform = true`, without calling `createPlatform`.
- Set `importNote` to a message listing what was filled: `dashboard.importedFromLink` with the fields as an interpolated list, for example "Filled from the link: secret, account name, platform." The note is rendered as a `text-sm` paragraph under the secret hint, uses the existing `info-message` style, and is cleared on the next edit to any field or when the dialog closes.
- Any other result leaves the fields untouched, and the error from D2 shows.
- Pasting and typing both go through `onChange`. A link typed character by character shows the "could not read" message until it is complete, which is acceptable.

## Risks / Trade-offs

- [`new URL` behavior for custom schemes differs between engines] → It is standardized by the WHATWG URL spec, which all supported browsers follow. Tests run under Node's WHATWG `URL`, which is the same algorithm.
- [The issuer matches a different platform with the same name in another case] → Platform names are unique case-sensitively, and a case-insensitive match picks the first in list order. This is rare in a shared catalog and visible to the user before submitting.
- [The secret field briefly holds the link, which a browser extension could read] → It is the user's own paste in their own browser, and it is replaced in the same event.

## Migration Plan

Frontend only. Rollback is reverting the PR, which restores the outright link rejection. No version bump.
