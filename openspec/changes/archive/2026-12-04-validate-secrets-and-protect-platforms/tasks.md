# Tasks

## 1. UI plan

- [x] 1.1 Before editing any component, use the `ui-ux-pro-max` skill to produce a short UI plan for the secret field (input type, masking, inline messages) and the platform delete dialog (pre-confirmation note and in-use message). Verify that the plan is attached to the PR and that later tasks follow it.

## 2. Secret normalization and decoding

- [x] 2.1 Add `testdata/secret-normalization.json` with vectors for grouped, lowercase, hyphenated, padded, URI, non-Base32, too short, and too long inputs, and implement `totp.NormalizeSecret` per design decision 1. Verify with `go test ./internal/totp/...` reading the vectors.
- [x] 2.2 Make `Decode` skip whitespace and hyphens. In `testdata/golden.json`, update the `spaced`, `spaced-lower`, and `illegal-dash` groups and the codes of the legacy bindings `cmx69b0h2000ay3ecupvgfusy` and `cmx69b0jq000iy3eccpngiuo8` with a note explaining the change, and keep every other vector unchanged; update the hard-coded old results in `internal/totp/totp_test.go` and `TestTOTPBindings_SecretDecoding`. Verify with `go test ./internal/totp/... ./internal/httpapi/... ./cmd/webtotp/...`, including the legacy database code comparison.
- [x] 2.3 Use `NormalizeSecret` in `createBinding`, mapping each error to a 400 message naming `secret`, and declare `binding-create-empty-secret` with 400 in the `expectedDiffs` of `contract_test.go`. Verify with httpapi tests for the four `Secret input is validated` scenarios and the `Binding secret that is not Base32` scenario.

## 3. Platforms, search, and responses

- [x] 3.1 Refuse deleting a platform that has bindings, in one transaction, with a 409 that does not reveal counts. Replace `TestPlatformDeleteCascadesToBindingsOfAllUsers` and `TestPlatformCatalog_DeleteWithBindings`, and declare `platform-delete-with-bindings` and the later replay exchanges that depended on the cascade in `expectedDiffs`. Verify with store and httpapi tests for the three platform deletion scenarios, including a binding owned by another user, and with `TestContractReplay`.
- [x] 3.2 Escape `\`, `%`, and `_` in the search term with `ESCAPE '\'`, replacing the wildcard assertions of `TestBindingSearchOnFreshDatabase`. Verify with the `Search characters are literal` scenario in store and httpapi tests.
- [x] 3.3 Remove `encryptedSecret` from `bindingView` and from `web/src/types/index.ts`, remove it from `volatileKeys` and `stableForLegacyRecords` in `contract_test.go`, and declare the intentional difference. Verify with `go test ./internal/httpapi/...` and `npm --prefix web run build`.

## 4. Web form

- [x] 4.1 Add `web/src/utils/secret.ts` with the same rules, tested against `testdata/secret-normalization.json` from `web/test`. Verify with `npm --prefix web test`.
- [x] 4.2 Apply live validation and the new field attributes to the secret input, add `validation.secret.*` messages in all three locales, and send the normalized value. Verify with the `secret.ts` tests of 4.1 for the URI and grouped inputs and, for the field itself, with the browser check of 5.2.
- [x] 4.3 Add the pre-confirmation note and the in-use message to the platform delete dialog with `platforms.inUse` in all three locales. Verify with a web test that the platforms store reports the 409 as an in-use error and keeps the platform listed, and in the browser check of 5.2 that the dialog stays open with the message.

## 5. Integration checks

- [x] 5.1 Run `make lint`, `make test`, `make build`, and `openspec validate validate-secrets-and-protect-platforms --strict` on the final local head. Verify that all pass and record the head SHA.
- [x] 5.2 Browser acceptance against `bin/webtotp`, using the keyboard, in light and dark themes and at 375 px and desktop widths: a grouped lowercase secret creates a binding whose code matches an independent TOTP tool; a pasted `otpauth://` URI shows its message; Chrome and Safari do not offer to save the secret; deleting a platform with accounts is refused with the message, and deleting an unused one succeeds. Record the observations, and list any browser not available for testing as not validated.

## Workflow follow-up

- The PR body records the background, scope, base and head SHAs, the UI plan, the evidence from groups 2–5, and remaining limitations.
- The PR title and body mark the stricter secret input, the refused platform deletion, and the corrected codes for stored secrets with spaces as breaking or behavior changes, so the generated release notes show them.
