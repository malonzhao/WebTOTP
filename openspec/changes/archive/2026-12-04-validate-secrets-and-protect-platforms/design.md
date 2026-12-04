# Design

## Context

See `proposal.md` for the motivation and the specs in this change for the required behavior. Facts that shape the approach:

- `internal/totp/totp.go` `Decode` reproduces the base32.js decoder of v1.1.0: case-insensitive, `=` skipped, `0`→`O`, `1`→`I`, and every other unknown character (including space and `-`) written as symbol 0. Non-ASCII runes write as many zero symbols as their UTF-16 length. `testdata/golden.json` pins these results. Its `spaced`, `spaced-lower`, and `illegal-dash` groups (8 vectors each) and the legacy bindings `cmx69b0h2000ay3ecupvgfusy` and `cmx69b0jq000iy3eccpngiuo8`, whose stored secrets contain spaces, record codes that differ from those of the same secret without separators, such as `035672` instead of `324550`. `internal/totp/totp_test.go` and `internal/httpapi/bindings_test.go` (`TestTOTPBindings_SecretDecoding` and the legacy code comparison) check them, and both contain hard-coded old results.
- `createBinding` in `internal/httpapi/bindings_handlers.go` encrypts `secret` exactly as received. The web app strips whitespace before sending (`Dashboard.tsx`), but other clients do not.
- `baseline.sql` declares `user_platforms.platformId` with `ON DELETE CASCADE`; `DeletePlatform` relies on it. The schema stays as it is (v1.1.0 and v1.2.0 must keep working on the database).
- `ListBindings` builds the pattern in Go (`"%" + search + "%"`) and binds it to `LIKE ?` without escaping; `TestBindingSearchOnFreshDatabase` asserts the wildcard behavior.
- `bindingView` includes `EncryptedSecret`; `web/src/types/index.ts` declares it, but no component reads it. The contract replay lists it in `volatileKeys` and `stableForLegacyRecords` of `internal/httpapi/contract_test.go`.
- The contract replay in `internal/httpapi/contract_test.go` runs `testdata/contract.json` in order on a copy of `testdata/legacy.db` and accepts only the differences declared in `expectedDiffs`. `binding-create-empty-secret` was recorded as 201, and `platform-delete-with-bindings` as 204; the exchanges after it, such as `platform-get-deleted` and the following binding lists, observed the cascade.
- The web test harness (`web/test/auth-harness.cjs`) transpiles and loads `.ts` modules only and has no DOM, so it can test `secret.ts` and the stores but not render `Dashboard.tsx`.

## Goals / Non-Goals

**Goals:**

- A secret that the server accepts produces the code its service expects, whichever client entered it.
- No API call deletes a TOTP secret as a side effect.

**Non-Goals:**

- Rewriting stored secrets, or changing the schema's cascade rule.
- Validating that a secret is "real" beyond its encoding and length.

## Decisions

### 1. One normalization and validation function, shared by intent with the web app

`totp.NormalizeSecret(raw string) (string, error)` removes Unicode whitespace and `-`, upper-cases ASCII letters, strips trailing `=`, and then checks: a value starting with `otpauth://` (case-insensitive, before normalization) gives `ErrSecretIsURI`; any character outside `A–Z2–7` gives `ErrSecretAlphabet`; a length outside 16–256 gives `ErrSecretLength`. `createBinding` maps these to 400 with messages naming `secret`. The handler encrypts the normalized value.

16 characters (80 bits) is the shortest secret commonly issued, and RFC 4226 requires at least 128 bits only as a recommendation for issuers; 256 characters bounds the input far above any real secret. Rejecting `0`, `1`, `8`, and `9` follows RFC 4648; earlier lenient reading of `0` and `1` stays only for stored values.

The web app implements the same rules in `web/src/utils/secret.ts` and runs them on input, so the user sees a specific message before submitting. A table of shared test vectors lives in `testdata/secret-normalization.json` and is read by both the Go test and the web test, so the two implementations cannot drift.

### 2. Decoding skips whitespace and hyphens

`Decode` skips ASCII whitespace, Unicode whitespace, and `-` instead of writing a zero symbol. Every other rule stays, so codes for stored secrets made only of Base32 letters, digits, `=`, and other characters are unchanged. The 24 golden vectors of the `spaced`, `spaced-lower`, and `illegal-dash` groups and the recorded codes of the two legacy bindings with spaced secrets change to the codes of the same secret without separators; for `JBSW Y3DP EHPK 3PXP`, `035672` becomes `324550`. The `trailing-newline` group and every other vector stay. The test data records why.

Stored secrets that contained spaces were entered through the API or through v1.1.0; their codes never matched the real service, so the change repairs them. The PR marks this as a behavior change, so the generated release notes show it.

Alternative: a migration that decrypts, normalizes, and re-encrypts every stored secret. Rejected: it would need the key during migration, rewrite user data, and produce the same codes as skipping at decode time.

### 3. Platform deletion checks for bindings in the same transaction

`DeletePlatform` runs `SELECT EXISTS (SELECT 1 FROM user_platforms WHERE platformId = ?)` and the `DELETE` in one transaction; when a binding exists it returns `ErrInUse`, mapped to 409 with the message "Platform is in use by one or more accounts". The single database connection serializes writers, so a binding created concurrently cannot slip in between. The cascade rule remains in the schema for v1.1.0 and v1.2.0, but the API path never triggers it.

The message does not include a count because platforms are shared and the count would reveal other users' bindings.

In the contract replay, `platform-delete-with-bindings` now answers 409. It and the later exchanges whose results depended on the cascade are declared in `expectedDiffs`, and `binding-create-empty-secret` is declared with 400.

### 4. Literal search

`ListBindings` escapes `\`, `%`, and `_` with `\` in the search term and adds `ESCAPE '\'` to both `LIKE` conditions. ASCII case-insensitivity is SQLite's default `LIKE` behavior and stays.

### 5. Response shape

`bindingView` drops `EncryptedSecret`; `web/src/types/index.ts` drops the field. The contract replay records the intentional difference, and `encryptedSecret` leaves `volatileKeys` and `stableForLegacyRecords`.

### 6. Web form

- The secret input becomes `type="text"` with `autocomplete="off"`, `spellcheck="false"`, `autocapitalize="off"`, and `data-1p-ignore`/`data-lpignore` hints. Visual masking, if kept, uses CSS (`-webkit-text-security`) where supported rather than `type="password"`, so password managers do not treat it as a credential. The UI plan in task 1.1 decides whether masking stays.
- Validation messages come from new keys under `validation.secret.*` in all three locales.
- The platform delete dialog states that only unused platforms can be deleted; a 409 shows `platforms.inUse` in the dialog and keeps it open.
- Web tests cover `secret.ts` and the platforms store's handling of a 409; the field and dialog behavior is checked in the browser, because the web test harness cannot render components.

## Risks / Trade-offs

- [Scripts that post unusual secrets now get 400] → The message names the rule; the only bundled client validates first.
- [Codes change for stored secrets that contained spaces or hyphens] → They change from wrong to right; the PR and the generated release notes say so.
- [Users who relied on deleting a platform to remove many accounts at once must delete accounts first] → Explained in the dialog; a bulk-delete feature can be specified separately if requested.
- [CSS masking is not supported in every browser] → The UI plan decides; an unmasked secret on the user's own screen is acceptable compared with having it saved as a password.
