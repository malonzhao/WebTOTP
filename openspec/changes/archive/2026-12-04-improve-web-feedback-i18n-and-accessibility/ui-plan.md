# UI plan

Assessment of the web client on base `bd51e7d`, produced with the `ui-ux-pro-max` skill (Quick Reference §1 Accessibility, §2 Interaction, §6 Color, §8 Forms & Feedback). It settles the visible details that `design.md` leaves to this plan. Everything not listed here keeps its current look.

## Measurement method

Contrast ratios follow WCAG 2.x relative luminance, computed from the Tailwind 3.4.19 palette that the app compiles. Translucent backgrounds are composited over the surface below (for example `red-900/20` over `gray-800`). Thresholds: text of enabled controls and messages 4.5:1; icons that carry meaning, input borders, and focus indicators 3:1 against adjacent colors. Disabled controls, decorative borders of messages, and icons that sit beside a text label with the same meaning are exempt and are marked as such.

Surfaces: page `gray-50` / dark `gray-900`; cards, header, and dialogs `white` / dark `gray-800`; fields `white` / dark `gray-700`.

## 1. Error messages

- **Placement.** Client-side validation keeps its two layers: the linked `FormErrors` summary at the top of the form, and a `.field-error` line directly under the field, referenced by `aria-describedby`. An API error is shown once, as an `.error-message` block with `role="alert"`, where each form shows it today: above the submit button in the sign-in and settings forms, at the top of the form in the dashboard dialogs. A wrong current password stays a field error on the current-password field. A load failure that can be retried shows the message followed by an underlined "Retry" button (`min-h-11`), as the platform list already does.
- **Wording.** Every message comes from a locale key in the interface language; server text is shown only for the login 401 and 429 messages that the server localizes. A message is one sentence that names what failed and, when the user can act, what to do ("The platform name is already in use."). No status codes, no raw server text, no joined lists. English uses sentence case and a final period for full sentences; Chinese uses full-width punctuation.
- **Styling.** The sign-in and settings forms drop their own `danger-*` boxes and field error colors in favor of `.error-message` and `.field-error`, which have higher contrast (see §5).

## 2. Session-expired notice

- A new `.info-message` component class beside `.error-message`: `rounded-lg border border-blue-200 bg-blue-50 p-3 text-sm text-blue-800 dark:border-blue-800 dark:bg-blue-950 dark:text-blue-100`.
- Shown inside the sign-in card, between the "Login" heading and the first field. Text: `auth.sessionExpired`. It is informational, not an error, so it uses the blue palette, not red.
- It disappears when the user signs in successfully. A sign-in error while it is visible is shown below it in the usual place.
- The sign-in card heading becomes an `h2` (the page's `h1` is the app name), so the notice sits under a correct heading hierarchy.

## 3. Dialog focus

| Dialog | Initial focus | Return focus | Fallback when the trigger is gone |
| --- | --- | --- | --- |
| Add account (`BindAccountModal`) | Platform select `#platformId` | "Add account" floating button | — |
| Platform manager (`PlatformManager`) | "Add platform" button (no input) | "Settings" menu button | — |
| Platform editor, new or rename (`PlatformEditor`) | Name field `#platformName` | The "Add platform" or "Edit" button in the manager | Manager title |
| Delete account confirmation (`ConfirmDeleteModal`) | Cancel | The card's actions menu button | Account list heading "Bound platforms" (`tabIndex={-1}`) |
| Delete platform confirmation (`ConfirmDeleteModal`) | Cancel | The platform's "Delete" button in the manager | Manager title (`tabIndex={-1}`) |
| User settings (`DashboardHeader`) | Field of the selected tab: "New username" by default | "Settings" menu button | — |

Focus stays trapped in the topmost dialog (Headless UI). Fallback targets get `tabIndex={-1}` and no visible outline change beyond the global focus style, so a keyboard user sees where focus landed.

## 4. Settings tabs

- Headless UI `TabGroup` / `TabList` / `Tab` / `TabPanels`. Arrow keys move and select (automatic activation), Home and End go to the ends, Tab moves into the panel.
- `TabList`: `flex gap-x-4 border-b border-gray-200 dark:border-gray-700`, labelled by `auth.userSettings`.
- `Tab`: `-mb-px min-h-11 whitespace-nowrap border-b-2 px-1 text-sm font-medium`.
  - selected: `border-blue-700 text-blue-700 dark:border-blue-300 dark:text-blue-300`;
  - unselected: `border-transparent text-gray-600 hover:border-gray-300 hover:text-gray-800 dark:text-gray-300 dark:hover:border-gray-500 dark:hover:text-gray-100`.
- The global `button:focus-visible` outline remains the focus indicator; the panel keeps its default `tabIndex` from Headless UI.

## 5. Contrast inventory

"Current" is the state on `bd51e7d`; "Planned" is the state after this change. Rows without a planned value already pass and do not change.

### Text (4.5:1)

| Control | Theme | Current | Ratio | Planned | Ratio |
| --- | --- | --- | --- | --- | --- |
| Password visibility toggles | light | `gray-400` on white | **2.54** | icon `gray-700` on white | 10.31 |
| Password visibility toggles | dark | `gray-400` on `gray-700` | **4.06** | icon `gray-200` on `gray-700` | 8.33 |
| Settings tab, unselected | light / dark | `gray-500` on white / `gray-400` on `gray-800` | 4.83 / 5.78 | `gray-600` / `gray-300` | 7.56 / 9.96 |
| Settings tab, selected | light / dark | `blue-600` / `blue-400` | 5.17 / 5.77 | `blue-700` / `blue-300` | 6.70 / 8.14 |
| Field labels (sign-in, settings → `.field-label`) | light / dark | `gray-700` / `gray-300` | 10.31 / 9.96 | `gray-700` / `gray-200` | 10.31 / 11.86 |
| Helper text under settings fields | light / dark | `gray-500` / `gray-400` | 4.83 / 5.78 | `gray-600` / `gray-300` | 7.56 / 9.96 |
| Field errors (sign-in, settings → `.field-error`) | light / dark | `red-600` / `red-400` | 4.83 / 5.31 | `red-700` / `red-300` | 6.47 / 7.73 |
| API error box (sign-in, settings → `.error-message`) | light / dark | `red-800` on `red-50` / `red-200` on `red-900/20` | 7.60 / 9.86 | `red-800` on `red-50` / `red-200` on `red-950` | 7.60 / 11.16 |
| Retry button inside `.error-message` | light / dark | — | — | `red-800` / `red-200` | 7.60 / 11.16 |
| Session-expired notice (`.info-message`) | light / dark | — | — | `blue-800` on `blue-50` / `blue-100` on `blue-950` | 8.01 / 12.04 |
| Success box (settings) | light / dark | `green-800` on `green-50` / `green-200` on `green-900/20` | 6.81 / 11.23 | | |
| Placeholder (sign-in, dark) | dark | `gray-400` on `gray-700` | **4.06** | `.field`: `gray-300` | 7.00 |
| Placeholder (`.field`) | light | `gray-500` on white | 4.83 | | |
| Field text | light / dark | `gray-900` / `gray-100` on `gray-700` | 17.74 / 9.37 | | |
| `.btn-primary` and sign-in/settings submit | light / dark | white on `blue-600` / `blue-700` | 5.17 / 6.70 | | |
| `.btn-danger` | light / dark | white on `red-600` / `red-700` | 4.83 / 6.47 | | |
| `.btn-secondary` | light / dark | `gray-700` / `gray-200` on `gray-800` | 10.31 / 11.86 | | |
| "Settings" menu button | light / dark | white on `gray-600` / `gray-700` | 7.56 / 10.31 | | |
| Menu items | light / dark | `gray-700` / `gray-300` on `gray-800` (active `gray-100` on `gray-700`) | 10.31 / 9.96 (9.37) | | |
| Delete actions (card menu, platform list) | light / dark | `red-700` / `red-300` (active on `red-950`) | 6.47 / 7.73 (8.51) | | |
| Language select text | light / dark | `gray-900` / white on `gray-800` | 17.74 / 14.68 | | |
| Link-style buttons (create platform inline, show secret) | light / dark | `blue-700` / `blue-300` (on `gray-700` inside the field) | 6.70 / 8.14 (5.72) | | |
| OTP code | light / dark | `blue-700` on `gray-50` / `blue-300` on `gray-900` | 6.41 / 9.84 | | |
| Countdown and secondary text | light / dark | `gray-600` / `gray-300` | 7.56 / 9.96 | | |
| Expiring countdown | light / dark | `amber-800` / `amber-300` | 7.09 / 10.18 | | |
| Notices under the search field | light / dark | `blue-800` on `gray-50` / `blue-200` on `gray-900` | 8.35 / 12.48 | | |
| Floating button tooltip | light / dark | white on `gray-900` / `gray-900` on `gray-100` | 17.74 / 16.12 | | |
| Loading text | light / dark | `gray-600` on `gray-50` / `gray-400` on `gray-900` | 7.23 / 6.99 | | |

### Icons, borders, and focus indicators (3:1)

| Control | Theme | Current | Ratio | Planned | Ratio |
| --- | --- | --- | --- | --- | --- |
| `.field` border (dialogs, search; sign-in and settings after 4.5) | light | `gray-300` on white / `gray-50` | **1.47 / 1.41** | `gray-500` | 4.83 / 4.63 |
| `.field` border | dark | `gray-600` on `gray-800` / `gray-700` / `gray-900` | **1.94 / 1.36 / 2.35** | `gray-400` | 5.78 / 4.06 / 6.99 |
| Invalid `.field` border (`aria-invalid="true"`) | light / dark | none in `.field`; sign-in `red-500` | — | `red-600` / `red-400` (on `gray-700`: 3.73) | 4.83 / 5.31 |
| Language select border | light | `gray-300` on white / `gray-50` | **1.47 / 1.41** | `gray-500` | 4.83 / 4.63 |
| Language select border | dark | `gray-600` on `gray-800` / `gray-900` | **1.94 / 2.35** | `gray-400` | 5.78 / 6.99 |
| Language select chevron | light / dark | `gray-700` / `gray-300` | 10.31 / 9.96 | | |
| Password visibility toggle icon | light / dark | text, see above | — | `gray-700` / `gray-200`, hover `gray-900` / white | 10.31 / 8.33 |
| "Settings" menu button chevron | light | `gray-400` on `gray-600` | **2.98** | white | 7.56 |
| "Settings" menu button chevron | dark | `gray-400` on `gray-700` | 4.06 | white | 10.31 |
| Menu item icons (beside text; exempt, fixed for consistency) | light | `gray-400` on white | 2.54 | `gray-500` (active on `gray-100`: 4.39) | 4.83 |
| Menu item icons | dark | `gray-400` on `gray-800` / `gray-700` | 5.78 / 4.06 | `gray-300` | 9.96 / 7.00 |
| Search icon | light | `gray-500` on white | 4.83 | | |
| Search icon | dark | `gray-500` on `gray-700` | **2.13** | `gray-300` | 7.00 |
| Primary floating button, shape against page | dark | `blue-700` on `gray-900` | **2.65** | `blue-600` (icon white on it: 5.17; hover `blue-700`) | 3.43 |
| Primary floating button, shape against page | light | `blue-600` on `gray-50` | 4.95 | | |
| Primary floating button icon | light | white on `blue-600` | 5.17 | | |
| Secondary floating button icon | light / dark | `gray-700` / `gray-200` | 10.31 / 11.86 | | |
| `.icon-button` (close, card menu) | light / dark | `gray-600` / `gray-300` | 7.56 / 9.96 | | |
| Copy button | light / dark | `blue-700` on `gray-50` / `blue-300` on `gray-900` | 6.41 / 9.84 | | |
| Settings tab indicator | light / dark | `blue-500` / `blue-400` | 3.68 / 5.77 | `blue-700` / `blue-300` | 6.70 / 8.14 |
| Global focus outline (`button`, `a`, `[tabindex]`) | light | `#2563eb` on white / `gray-50` | 5.17 / 4.95 | | |
| Global focus outline | dark | `#93c5fd` on `gray-800` / `gray-900` | 8.14 / 9.84 | | |
| `.field` focus ring | light / dark | `blue-500` on white / `gray-800` / `gray-900` | 3.68 / 3.99 / 4.82 | | |
| `.btn-*` focus ring | light / dark | `blue-500` with white offset; dark: white offset on `gray-800` | 3.68 / 14.68 | | |

### Exempt

- Disabled controls (`opacity-40`/`opacity-50`).
- Message box borders (`red-200`, `blue-200`, `blue-800` on dark): decorative; the message is identified by its text and background.
- Secondary button and secondary floating button borders: the buttons are identified by their text or icon, which pass.
- The dark field fill (`gray-700` on `gray-800`, 1.42) is not used to identify fields; the planned border is.

## 6. Shared field styles

- Sign-in and settings inputs use `.field`, labels `.field-label`, field errors `.field-error`; the sign-in and settings submit buttons use `.btn-primary w-full`. Their own utility class strings and the unused `.input-error` class are removed.
- `.field` changes, applied to every form in the app: border `gray-500` / dark `gray-400`; invalid state `.field[aria-invalid="true"]` with border `red-600` / dark `red-400` and focus ring `red-600` / dark `red-400`, so an invalid field keeps a border change in addition to its message.
- Password fields with a visibility toggle add `pr-12`. The toggle is an icon button inside the field's right edge: `absolute inset-y-0 right-0 flex min-w-11 items-center justify-center rounded-r-lg text-gray-700 hover:text-gray-900 dark:text-gray-200 dark:hover:text-white`, with `EyeIcon` when hidden and `EyeSlashIcon` when shown (`h-5 w-5`, `aria-hidden`). Its accessible name is constant ("Show current password", "Show new password", "Show password confirmation", built by interpolation from the field label), `aria-pressed` reports whether the password is visible, and `aria-controls` points to the input. The add-account dialog's secret toggle follows the same name-and-state rule ("Show secret key"); it keeps its text style, which already passes, and shows a constant "Show" label so that its visible text stays part of its name.
- The language select uses the planned `.field` border colors and keeps its compact size.
- At 375 px the sign-in card keeps `p-6` and full-width fields; no other layout change.

## 7. Profile retry in settings

When the profile fails to load, the username tab shows an `.error-message` ("Could not load your profile.") with a "Retry" button in place of the current-username box. While retrying, the button reads "Loading…" and is disabled.

## 8. Theme

`color-scheme` is `light` or `dark` on `<html>`, set together with the `dark` class at first paint and on every system change, so native selects, date pickers, and scrollbars follow. No manual theme switch.

## 9. Favicon

`web/public/favicon.svg`, 32×32 viewBox: a rounded square (`rx` 7) filled `#2563eb` with a white countdown ring (a 3/4 arc, stroke 3) and a white dot at its center, echoing the time-based codes. It carries its own background, so it stays visible on light and dark browser chrome. Referenced as `<link rel="icon" type="image/svg+xml" href="/favicon.svg">`.

## Out of scope

- Moving error placements in the dashboard dialogs, changing spacing or typography, or any other visual redesign.
- `.btn-*` focus ring offset color in dark mode (passes as measured).
