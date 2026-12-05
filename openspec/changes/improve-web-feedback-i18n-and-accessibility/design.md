# Design

## Context

See `proposal.md` for the motivation and `specs/web-client/spec.md` for the required behavior. Facts that shape the approach:

- The server's error body is `{ statusCode, message, error }`, where `message` is a string or a list of strings (`internal/httpapi/errors.go`). Three messages are localized by `Accept-Language` among `en`, `zh-CN`, and `zh-TW`: invalid credentials (login 401), too many attempts (login 429), and an invalid token (401 from refresh or from a request whose session ended), as `align-specs-and-backend-maintenance` specifies. All other messages are fixed English strings defined in the handlers.
- Stores set `error: error.response?.data?.message || <fallback>`. Three fallbacks in `auth.store.ts` are English literals (`'Login failed'`, `'Password update failed'`, `'Username update failed'`); the others use existing keys. A login 429 with a valid `Retry-After` shows the client key `auth.tooManyAttempts` with the wait, and otherwise the server message; `web/test/auth.test.cjs` pins both. After `fix-web-session-and-code-refresh`, each operation keeps its own error state and create and delete errors return to the calling dialog; a 401 that reaches the password dialog means the current password was wrong, because a rejected refresh ends the session first.
- `web/src/i18n/index.ts` reads `navigator.language` only, maps `zh-TW`, `zh-HK`, and `zh-MO` to `zh-TW` and every other `zh*` to `zh-CN`, so `zh-Hant-TW` becomes `zh-CN`; `LanguageSwitcher` writes `i18nextLng` to `localStorage`. Nothing updates `document.documentElement.lang`.
- On `bfd5986` the locales hold 140 (en) and 138 (zh) keys; the zh files lack only the `_one`/`_other` plural forms. A literal search finds 46 keys unreferenced in `web/src`, among them `common.profile`, whose English value is Chinese. `auth.sessionExpired`, `auth.loginFailed`, `errors.networkError`, and `errors.updatePasswordFailed` exist but are unused. Earlier planned changes add keys such as `platforms.inUse`, `validation.secret.*`, and the server-unreachable and card-unavailable messages.
- `Modal` wraps Headless UI `Dialog` without `initialFocus`. The delete confirmation puts `autoFocus` on Cancel. Settings tabs are buttons with `aria-pressed`, and the three password visibility toggles are text buttons named "Show" or "Hide" (`UserSettingsForm.tsx`).
- The sign-in and settings inputs use their own utility classes; the dashboard dialogs use `.field`, `.field-label`, and `.field-error` from `index.css`.
- The web test harness transpiles `.ts` modules only, has no DOM, and replaces the axios adapter, so tests can inspect request headers and store state but cannot render components or move focus. It already loads `web/src/i18n`.
- Theme handling exists in `web/public/theme-init.js` (moved out of `index.html` by `harden-authentication-and-secrets`, because the CSP forbids inline scripts) and three functions in `theme.store.ts`; `useThemeStore` is not used by any component.
- Global CLAUDE.md requires a `ui-ux-pro-max` assessment before UI changes.

## Goals / Non-Goals

**Goals:**

- A user who reads only one language sees only that language.
- Every flow can be completed with a keyboard.

**Non-Goals:**

- Server-side translation of all messages.
- A visual redesign beyond the contrast and focus fixes.

## Decisions

### 1. Error messages come from a client-side map

A new `describeApiError(operation, error)` returns an i18n key and parameters:

- no response → `errors.networkError`;
- 401 on login → the server's message, which is localized and now requested in the interface language;
- 429 on login → `auth.tooManyAttempts` with the wait when `Retry-After` is valid, otherwise the server's localized message, as today;
- other known `(operation, status)` pairs → a specific key, for example `('createPlatform', 409)` → `errors.platformExists`, `('deletePlatform', 409)` → `platforms.inUse`, and `('changePassword', 401)` → the existing `auth.currentPasswordIncorrect`;
- everything else → the operation's own failure key, reusing existing ones such as `errors.createPlatformFailed`, `errors.updatePasswordFailed`, and `auth.loginFailed`, with a new `errors.updateUsernameFailed` in place of the `'Username update failed'` literal. Operations form a closed TypeScript union, so each has a key.

The mapper reads only the response status, the `Retry-After` header, and, for the two login cases, the server `message`; for every other case it ignores `message`, so a list is never shown. A 401 from refresh ends the session and is reported by decision 4, not by the mapper. Components call it instead of reading `message`. New keys are added in all three locales. The map lives next to the API services, so a new endpoint adds its cases in one place.

Alternative: localize all messages on the server. Rejected; the client knows the context of an error better than a status code, and the API stays stable for other clients.

### 2. One language source

`i18n.on('languageChanged')` sets `document.documentElement.lang`; only an explicit choice in the language switcher is stored, so a detected language never becomes a saved choice. The axios client reads `i18n.language` in its request interceptor and sets `Accept-Language`. Detection iterates `navigator.languages`, checking each tag: `zh-Hant*`, `zh-TW`, `zh-HK`, `zh-MO` → `zh-TW`; `zh*` → `zh-CN`; `en*` → `en`; the first match wins, defaulting to `en`. A saved choice still wins. Detection is a pure function of the saved choice and the language list, so the web tests call it directly; the `lang` test uses a minimal `document.documentElement` stub added to the harness.

### 3. Locale hygiene enforced by a test

`web/test/locales.test.cjs` loads the three files and fails when key sets differ (allowing plural suffixes) or when a key is not referenced in `web/src` (searching for the literal key and for an allow-list of dynamically built prefixes such as `errors.` and `validation.secret.`). Unused keys are removed, including `common.profile`; concatenations become interpolations (`common.editNamed: "Edit {{name}}"`). Traditional Chinese uses 使用者, 金鑰, 目前, 設定 consistently.

### 4. Session-end feedback

The auth store records `endReason: 'expired' | 'signedOut'`. A session that ends by the rules of `fix-web-session-and-code-refresh` (refresh rejected with 401, or no refresh token stored) is `expired`; a sign-out by the user is `signedOut`. The reason is written to `localStorage` together with the token removal, so tabs that learn of the end through the `storage` event show the same notice. The login page shows `auth.sessionExpired` when the reason is `expired`. `logout()` reads the refresh token, clears local state, then sends `POST /auth/logout` with that token and a 5-second timeout and ignores its result. The tokens are gone from the browser either way; when the request fails, the server-side session ends at token expiry, which matches the behavior when the browser is closed.

### 5. Focus and tabs

`Modal` accepts an `initialFocus` ref and defaults to the first focusable form field inside its body, then the primary button. A confirmation of a destructive action (deleting an account or a platform) passes its Cancel button, keeping today's behavior, so a stray Enter does not delete. Callers pass a `returnFocus` callback; when the trigger element is no longer in the document, focus moves to a stable target (the account list heading with `tabIndex={-1}`). The settings tabs use Headless UI `Tab.Group`, which provides `tablist`, `tab`, `tabpanel`, and arrow-key behavior. Focus behavior is checked in the browser, because the harness has no DOM.

### 6. Contrast and names

The thresholds follow WCAG 2.2 AA: text of controls needs 4.5:1, and icons, input borders, and focus indicators need 3:1 against adjacent colors. Disabled controls are exempt. Visibility toggles use `text-gray-700`/`dark:text-gray-200` (≥ 4.5:1 on their backgrounds), carry `aria-pressed`, `aria-controls`, and names built from the field label ("Show current password"). Every other control is measured against these thresholds in both themes during the UI plan.

### 7. Theme module

One `web/src/theme.ts` applies the `dark` class, sets `color-scheme` on the root element, and listens to `prefers-color-scheme` changes; `theme-init.js` contains the same three lines for the first paint. `theme.store.ts` is deleted. README's feature list says the theme follows the system's light or dark setting.

### 8. Favicon

An SVG favicon in `web/public/favicon.svg`, referenced from `index.html` in place of the missing `/src/assets/favicon.ico`. Only a missing file under `/assets/` returns 404; a missing `/favicon.svg` is answered with `index.html` and status 200 by the client-side routing fallback, so the check must look at the content type, not only the status.

### 9. Shared form field styles

The sign-in and settings forms use `.field`, `.field-label`, and `.field-error`, so every form in the app has the same height, borders, focus ring, and error color. An invalid field keeps a visible border change in addition to its message. The UI plan settles the details and any adjustment `.field` needs for the sign-in card.

## Risks / Trade-offs

- [The error map can miss a new server error] → It falls back to the operation's generic message, which is still localized; the map's unit tests list every status each operation can return per the specs.
- [Background logout may fail silently] → Local sign-out is immediate; the server-side session ends at expiry. This matches closing the browser.
- [Removing "unused" keys that are built dynamically] → The test's allow-list of prefixes covers dynamic keys; the build and the browser check would show a missing translation.
- [Restyling the sign-in form changes the first screen every user sees] → The UI plan covers it, and the browser check compares both themes and widths with the dashboard dialogs.
- [The end reason in `localStorage` outlives the session] → It is cleared on the next successful sign-in.
