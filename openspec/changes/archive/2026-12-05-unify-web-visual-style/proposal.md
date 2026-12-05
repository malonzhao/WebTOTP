# Proposal

## Why

The UI/UX review found that the web client's visual layer has drifted. Components mix the `primary-*` palette with raw `blue-*` classes. Buttons and fields show a focus ring on mouse click as well as the global keyboard outline. The header's settings menu uses shorter items than every other menu and puts "Logout" directly next to ordinary actions. On a 375 px screen the dashboard header wraps to two rows. The sign-in page repeats its title, and its fields repeat their labels as placeholders. Account cards all look alike, which slows scanning once a user has many accounts. The base font names `Inter`, which is never loaded, so the declared typeface differs from what users see.

## What Changes

- Use the `primary-*` tokens wherever components use the brand blue, and give the floating add button and `btn-primary` the same dark-theme colors. Use `danger-*` and `success-*` where raw red and green classes stand for those roles. The rendered colors stay the same, because the `primary` palette has the same values as Tailwind's blue.
- Show one focus indicator, for keyboard focus only, on buttons, links, and menu triggers. Text fields and selects keep a visible focus state on any focus.
- In the header settings menu, make items at least 44 px tall and use the shared menu-item style, and separate "Logout" from the other items with a divider.
- On narrow screens the language control collapses to a globe-icon button that still opens the native language list, so the header fits in one row at 375 px.
- The sign-in page shows the app icon and name above a form card that has no heading of its own. Form fields drop placeholders that only repeat their label. Example placeholders, such as `name@example.com`, stay.
- Each account card shows a small avatar with the first character of the platform name, on a color chosen consistently from the name.
- Remove `Inter` from the font stack and use the system UI font stack.
- Merge the duplicated `@layer components` blocks in `index.css` and remove the duplicated button radius.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `web-client`: adds requirements for keyboard-only focus indicators, the settings menu layout, a one-row header on narrow screens, and the sign-in identity and label-only fields.
- `account-dashboard-actions`: adds the platform avatar on account cards.

## Impact

- Code: `web/src/index.css`, `web/tailwind.config.js`, `web/src/App.tsx`, `web/src/components/auth/LoginForm.tsx`, `web/src/components/auth/UserSettingsForm.tsx`, `web/src/components/common/{UserSettingsDropdown,LanguageSwitcher,FloatingActionButton,ThemeSwitcher,Modal}.tsx`, `web/src/components/dashboard/*.tsx`, and a new pure helper for avatar initials and colors with tests under `web/test/`.
- Overlap: `polish-dashboard-interactions` (planned on `feat/polish-dashboard-interactions`) edits several of the same files (`AccountCard.tsx`, `Modal.tsx`, `index.css`, the forms). The two changes are independent in behavior. Whichever merges second must rebase and re-verify the shared files.
- No API, store, data, or dependency changes. No version bump.
