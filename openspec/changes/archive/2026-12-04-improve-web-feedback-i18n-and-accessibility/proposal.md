## Why

The interface switches between languages and has accessibility gaps:

- Server messages such as `Platform already exists` and `Password is too weak` are shown verbatim in Chinese interfaces. Several fallbacks are hard-coded English although translations exist. A `message` that is a list of strings is shown as one run-on string.
- The app never tells the server its interface language, so even the three messages the server localizes (invalid credentials and too many attempts on login, and an invalid token) follow the browser setting instead.
- `<html lang>` stays `en` after switching language, so the page declares the wrong language for its text. `zh-Hant` browser locales are detected as Simplified Chinese. `en.json` contains a Chinese string in the unused `common.profile` key, 46 keys are never referenced, and the Traditional Chinese wording is inconsistent.
- After a forced sign-out the user lands on the login page without explanation, and signing out can hang for up to 10 seconds with no feedback.
- The password visibility buttons have about 2.5:1 contrast and identical names. The settings tabs are toggle buttons, not tabs. Dialogs focus the close button first, and focus is lost when the item that opened a dialog is deleted. The sign-in and settings inputs are styled differently from the inputs in the dashboard dialogs.
- In dark mode native controls and scrollbars stay light. The theme logic is duplicated four times, and README claims "theme support" while the app only follows the system.
- The favicon link points to a file that does not exist.

## What Changes

- API errors are shown through localized messages chosen by status and operation; errors without a specific message use the operation's localized failure message. A list `message` is never shown raw. The login messages the server localizes keep being shown, and a throttled login keeps its wait time.
- Every API request sends `Accept-Language` with the current interface language.
- `<html lang>` follows the interface language. Detection walks `navigator.languages` and maps `zh-Hant`, `zh-TW`, `zh-HK`, and `zh-MO` to Traditional Chinese.
- Locale fixes: consistent Traditional Chinese terms (使用者, 金鑰, 目前, 設定), interpolated strings instead of concatenation, and removal of unused keys, including `common.profile`. A test keeps the three locales in sync and keys in use.
- A session that ends without the user signing out shows "session expired" on the login page in every tab. Sign-out clears the local session immediately and tells the server in the background. A failed profile load in settings offers a retry.
- Accessibility: visibility toggles meet the contrast thresholds and have distinct names and state; the settings tabs use the tab pattern with arrow keys; dialogs focus their first field, destructive confirmations keep focusing Cancel, and focus returns to a stable element when the trigger no longer exists.
- The sign-in and settings forms use the shared `.field`, `.field-label`, and `.field-error` styles of the dashboard dialogs. This visible change moved here from `modernize-web-tooling-and-structure`, which changes nothing the user sees.
- Dark mode sets `color-scheme`. The theme code becomes one module, and README states that the theme follows the system setting.
- A real favicon is added.

## Non-goals

- Translating server messages on the server. The client maps them, and the API stays English except for the three messages it already localizes.
- A manual theme switch.
- Session, pagination, and copy behavior, which `fix-web-session-and-code-refresh` changes.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `web-client`: requirements for interface language, localized errors, session-end feedback, dialog focus, accessible controls, and theme presentation. The main spec is created by `validate-secrets-and-protect-platforms`, and `fix-web-session-and-code-refresh` adds its requirements before this change; both are archived first.

## Impact

- **Code**: `web/src/i18n/*`, `web/src/services/api/client.ts` (header), a new error-message mapper next to the API services, `web/src/stores/*` (error mapping, session end reason, local-first sign-out, profile retry), `web/src/App.tsx` and `web/src/components/*` (including the components split out of `Dashboard.tsx` by `modernize-web-tooling-and-structure`), `web/src/pages/Dashboard.tsx`, `web/src/stores/theme.store.ts` (removed), `web/public/theme-init.js`, `web/index.html`, `web/src/index.css`, `web/public/` (favicon), and both READMEs' feature list.
- **Tests**: locale parity and usage test, error mapping tests, language and session-end tests in `web/test`, and a minimal `document.documentElement` stub in `web/test/auth-harness.cjs`. Focus and rendering are checked in the browser, because the harness has no DOM.
- **Order**: seventh and last of the planned changes. It starts after `modernize-web-tooling-and-structure` merges, whose split components it edits. It relies on `align-specs-and-backend-maintenance` for the three localized server messages, on `validate-secrets-and-protect-platforms` for the `platforms.inUse` message that the mapper uses for `('deletePlatform', 409)` and the `validation.secret.*` keys the locale test must keep, and on `fix-web-session-and-code-refresh` for the per-operation error states, the rules for when a session ends, the settings dialog's state in the auth store, and its new locale keys.
