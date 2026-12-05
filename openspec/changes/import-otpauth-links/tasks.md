# Tasks

## 1. Parser

- [ ] 1.1 Add `web/src/utils/otpauth.ts` (`parseOtpauth`, design D1) and `web/test/otpauth.test.cjs` covering every case listed in design D1; verify with `cd web && npm test`

## 2. Form integration

- [ ] 2.1 Map unsupported and unreadable links to separate message keys in `binding-form.ts` and add or reword the keys in all three locales (design D2), extending `web/test/binding-form.test.cjs`; verify with `cd web && npm test` (including the locales test) and `make lint`
- [ ] 2.2 Fill the form from a parsed link in `BindAccountModal.tsx` and show the import note (design D3); verify `make build`, and in the browser every scenario of the delta spec (known issuer, case-insensitive match, unknown issuer opening inline creation without creating, pre-filled fields untouched, label-only issuer, no issuer, HOTP, 8 digits, SHA256, missing secret, invalid secret), then submit one imported binding and confirm its first code matches the reference code for its secret

## 3. Integration acceptance

- [ ] 3.1 Run `make lint`, `make test`, and `make build` on the implementation head and confirm all pass
- [ ] 3.2 In an isolated local environment (separate SQLite file, existing `.env` untouched), check the add-account dialog with keyboard-only operation, at 375 px and 1280 px in both themes and all three languages, and confirm that a typed bare secret still behaves exactly as before

## Workflow follow-up

- If `polish-dashboard-interactions` merges first, rebase onto the new `main`, resolve `BindAccountModal.tsx`, and repeat 3.1 and 3.2.
- Follow the OpenSpec closing sequence in `CLAUDE.local.md` on `feat/import-otpauth-links`.
