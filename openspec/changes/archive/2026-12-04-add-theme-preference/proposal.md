## Why

The web app always follows the operating system's light or dark setting, so a user who wants a different theme in this app than elsewhere has no way to choose it. The header controls are also uneven: the language select is a white outlined field 44 px high, the settings button is a filled gray button about 36 px high, and on the sign-in page the language select sits next to the title and pushes it off center.

## What Changes

- Add a theme preference with three modes: follow the system, light, and dark. Without a saved choice the app follows the system as it does today. The choice is stored on the device, applies before the first paint, survives signing out, and is applied in every open tab.
- Add a theme control to the header of the sign-in page and the dashboard: an icon button that opens a list of the three modes, shows the icon of the selected mode, and marks the selected mode.
- Restyle the language select to match the header controls: a globe icon, and a fixed minimum width so switching language does not move the neighboring controls. It stays a native select.
- Restyle the settings menu button as an outlined control of the same height as the language and theme controls. Its menu items are unchanged.
- On the sign-in page, place the language and theme controls together at the top right, and center the title.

## Non-goals

- Changing the accent color or adding other color themes.
- Restructuring the settings menu, platform management, or user settings into separate pages and an account menu. That is planned as a separate change, `restructure-app-navigation`, which starts after this one is merged.
- Adding the controls to the loading and server-unavailable screens.
- Storing the preference on the server or syncing it across devices.
- Screen-reader-specific behavior such as option language marking or announcement wording. Existing accessible-name requirements still apply.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `web-client`: the theme requirement changes from always following the system to following a saved preference that defaults to the system, and new requirements cover the theme control and the placement and labeling of the header language and theme controls.

## Impact

- Web app only: `web/public/theme-init.js`, `web/src/theme.ts`, the language switcher, a new theme control, `DashboardHeader`, the settings menu button, the sign-in layout in `App.tsx`, and the three locale files for new labels.
- New unit tests under `web/test/` for resolving the stored preference.
- No API, server, or dependency changes. The control uses the existing Headless UI and Heroicons packages.
