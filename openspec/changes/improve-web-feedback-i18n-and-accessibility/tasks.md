# Tasks

## 1. UI plan

- [x] 1.1 Before editing any component, use the `ui-ux-pro-max` skill to assess the current interface and produce a UI plan covering: error message placement and wording style, the session-expired notice, focus targets for every dialog, tab styling, contrast fixes for every control in both themes (text 4.5:1; icons, borders, and focus indicators 3:1), the shared field styles for the sign-in and settings forms, and the favicon. Verify that the plan lists each control with its measured contrast and is attached to the PR.

## 2. Language

- [x] 2.1 Implement language detection over `navigator.languages` as a pure function, the `languageChanged` handler that sets `<html lang>`, and the `Accept-Language` request header, and add a minimal `document.documentElement` stub to `web/test/auth-harness.cjs`. Verify with web tests for the two `One interface language throughout` scenarios: the detection function for `zh-Hant-TW, en`, the stub's `lang` after a switch, and the header seen by the replaced axios adapter.
- [x] 2.2 Fix the locale content (Traditional Chinese terms, interpolations instead of concatenation), remove unused keys including `common.profile`, and add `web/test/locales.test.cjs` per design decision 3. Verify with `npm --prefix web test` and a review of the zh-TW diff for consistent terms.

## 3. Errors and session feedback

- [x] 3.1 Add `describeApiError()` with the operation/status map per design decision 1, reusing existing keys and adding `errors.updateUsernameFailed` and the other new keys in all three locales, and replace every direct use of `response.data.message` and every English fallback literal. Verify with unit tests for each mapped case, including `('deletePlatform', 409)`, a list `message`, and a network error; with the existing 429 tests in `web/test/auth.test.cjs` passing unchanged; and with `grep -rnE "data\??\.message|'(Login|Password update|Username update) failed'" web/src` returning nothing outside the mapper.
- [x] 3.2 Record the session end reason in the store and in `localStorage` per design decision 4, show `auth.sessionExpired` after a session ends without sign-out, and make sign-out local-first with a background logout request. Verify with web tests of the store for the three `Ending a session is visible` scenarios, using a delayed logout stub and two harness instances sharing storage, and in the browser check of 5.2 that the login page shows or omits the notice.
- [x] 3.3 Show a retry action when the profile fails to load in settings. Verify with a web test that the store's retry loads the profile after a failure, and in the browser check of 5.2.

## 4. Accessibility and theme

- [x] 4.1 Add initial-focus and return-focus handling to `Modal` and its callers per design decision 5, keeping Cancel as the initial focus of delete confirmations. Verify in the browser with the keyboard for the three `Dialogs manage focus` scenarios, because the web test harness has no DOM.
- [x] 4.2 Convert the settings sections to the tab pattern, and give the visibility toggles distinct names, state, and compliant colors per the UI plan. Verify with the two `Controls are named and perceivable` scenarios in the browser, using the keyboard and the browser's accessibility tree, and record measured contrast values.
- [x] 4.3 Replace the theme code with `web/src/theme.ts`, set `color-scheme`, delete `theme.store.ts`, and update the feature line in both READMEs. Verify in the browser that switching the system theme updates the page, native selects, and scrollbars without reload.
- [x] 4.4 Add `web/public/favicon.svg` and reference it. Verify that `/favicon.svg` from `bin/webtotp` returns 200 with content type `image/svg+xml`, not `index.html`, and that the browser shows the icon.
- [x] 4.5 Apply `.field`, `.field-label`, and `.field-error` to the sign-in and settings forms per design decision 9 and the UI plan. Verify in the browser in both themes and at 375 px and desktop widths that their height, borders, focus ring, and error messages match the dashboard dialogs, and that the client-side validation messages still appear next to their fields.

## 5. Integration checks

- [x] 5.1 Run `make lint`, `make test`, `make build`, and `openspec validate improve-web-feedback-i18n-and-accessibility --strict` on the final local head. Verify that all pass and record the head SHA.
- [x] 5.2 Browser acceptance against `bin/webtotp` in all three languages, both themes, and at 375 px and desktop widths, using only the keyboard for: sign-in, adding and deleting an account, renaming and deleting a platform, changing username and password, and signing out. Record the observations.

## Workflow follow-up

- Branch `feat/improve-web-feedback-i18n-and-accessibility` from the verified stable `main` only after `validate-secrets-and-protect-platforms`, `fix-web-session-and-code-refresh`, and `modernize-web-tooling-and-structure` have merged; `validate-secrets-and-protect-platforms` must be archived first because it creates the `web-client` main spec this change modifies.
- The PR body records the background, scope, base and head SHAs, the UI plan, the evidence from groups 2–5, and remaining limitations.
