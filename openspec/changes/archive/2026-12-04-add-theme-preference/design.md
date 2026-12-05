## Context

The theme is applied in two places today. `web/public/theme-init.js` is a plain script loaded from `index.html` before the bundle; it sets the `dark` class and `color-scheme` on `<html>` from `prefers-color-scheme` so the first paint is correct. `web/src/theme.ts` does the same after startup and follows changes of the system setting. Tailwind uses `darkMode: 'class'`, so every component already has both themes and only the class decides which one shows.

The language choice already lives in `localStorage` (`i18nextLng`) and is read before rendering. The web tests run with `node --test` and no DOM library, so logic is tested as plain functions and component behavior is checked in the browser.

## Goals / Non-Goals

**Goals:**

- One rule for turning the saved mode and the system setting into a theme, shared by the first paint and the running app.
- A theme control and a language control that look like one set and keep the native accessibility of the existing select.

**Non-Goals:**

- A design-token or color-system refactor. The change toggles the existing `dark` class only.
- A shared state store for preferences. The language and theme each keep their own small storage.

## Decisions

### Store only an explicit light or dark choice

The mode is stored under `webtotp-theme` as `light` or `dark`. Choosing system mode removes the key, and any other value is read as system mode.

- Alternative: store `system` as a value. Rejected because absence already means system, and a third stored value only adds a case that behaves the same as no value.
- The key is kept on sign-out because the session reset clears only token and session keys.

### Duplicate the small resolve rule in `theme-init.js`, guarded by a test

`theme-init.js` must run before the bundle, so it cannot import `theme.ts`. It repeats the rule in a few lines: read the key, use it when it is `light` or `dark`, otherwise use `prefers-color-scheme`. A unit test reads `theme-init.js` and checks that it uses the same key and values as `theme.ts`, so the two cannot drift silently.

- Alternative: inline the script into `index.html` through a Vite plugin built from `theme.ts`. Rejected as more build machinery than a five-line rule needs.

### Keep the running theme in `theme.ts` and expose it with `useSyncExternalStore`

`theme.ts` exports pure functions `parseThemeMode(value)` and `resolveTheme(mode, systemDark)` for tests, plus `getThemeMode`, `setThemeMode`, and `subscribeThemeMode` for the app. `startThemeSync` keeps listening to `prefers-color-scheme` but re-applies only in system mode, and also listens to the `storage` event for `webtotp-theme` so other tabs follow. The control reads the mode with React's `useSyncExternalStore`.

- Alternative: a zustand store. Rejected because the state is one value already owned by `localStorage`, and a second copy would need its own synchronization.
- Storage access is wrapped so that a browser that refuses `localStorage` still switches the theme for the current page and falls back to system mode on reload.

### Use a Headless UI `Listbox` for the theme control

The control is a single-choice selection, so it uses `Listbox`: the button opens a list of options, tracks the chosen one, and handles arrow keys, Enter, and Escape as the spec requires. The button shows only the icon of the chosen mode (`ComputerDesktopIcon`, `SunIcon`, `MoonIcon`) and carries a translated `aria-label` "Theme" to satisfy the existing named-controls requirement. Each option shows its icon, label, and a `CheckIcon` when chosen.

- Alternative: Headless UI `Menu`. Rejected because menu items are commands without a chosen value.
- Alternative: a three-segment control. Rejected in exploration because it is about three times as wide and forces the mobile header to wrap.

### Keep the native select for language, restyle it with the other controls

The language select keeps its native element for keyboard and mobile behavior and its dark native menu. It gets a leading `GlobeAltIcon` and a fixed width that fits the longest option. A shared `.header-control` class in `index.css` gives the select, the theme button, and the settings button the same height (`min-h-11`), border, background, and focus ring in both themes, using the border color the select already has so the 3:1 non-text contrast requirement keeps holding.

### Sign-in layout

The sign-in page gets a top row aligned to the right that holds the two controls, above the existing centered column, in normal flow rather than absolutely positioned, so the controls can never overlap the title or the form on narrow or zoomed screens.

## Risks / Trade-offs

- [`theme-init.js` and `theme.ts` disagree after a later edit] → the unit test compares the key and values in both files.
- [A forced light or dark theme exposes a component that was only checked in one theme] → browser acceptance covers sign-in, dashboard, every dialog, and the native select menu in both forced modes on a system set to the opposite theme.
- [The fixed language width is too narrow if a longer language is added later] → the width is set in one place next to the language list.
- [`useSyncExternalStore` and the `storage` event fire for a change made in the same tab] → the `storage` event fires only in other tabs; in the same tab `setThemeMode` notifies subscribers directly.

## Migration Plan

No data migration. Users without a saved mode keep today's behavior. Reverting the change leaves an unused `webtotp-theme` key that the old code ignores.
