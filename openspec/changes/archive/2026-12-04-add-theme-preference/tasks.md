# Tasks

## 1. Theme mode logic

- [x] 1.1 Add `parseThemeMode`, `resolveTheme`, `getThemeMode`, `setThemeMode`, and `subscribeThemeMode` to `web/src/theme.ts` with the `webtotp-theme` key per design ("Store only an explicit light or dark choice" and "Keep the running theme in `theme.ts`"), make `startThemeSync` re-apply on system changes only in system mode and follow the `storage` event, and tolerate a `localStorage` that throws. Add `web/test/theme.test.cjs` covering: no value, `light`, `dark`, an unknown value, and each mode against a light and a dark system. Verify with `npm --prefix web test`.
- [x] 1.2 Update `web/public/theme-init.js` to apply a saved `light` or `dark` mode before the system setting, and add a test that reads the script and checks it uses the same key and values as `theme.ts`. Verify with `npm --prefix web test`, and that changing the key in only one file makes the test fail.
- [x] 1.3 Confirm with `grep` that sign-out and session reset do not remove `webtotp-theme`. Verify by recording the `grep` output in the PR.

## 2. Header controls

- [x] 2.1 Add the `.header-control` class to `web/src/index.css` per design ("Keep the native select for language") and apply it to the settings menu button, keeping its menu items unchanged. Verify in the browser that the button is 44 px high and its border and focus ring reach 3:1 against the header background in both themes.
- [x] 2.2 Restyle `LanguageSwitcher` with `.header-control`, a leading `GlobeAltIcon` and a fixed width that fits the longest option. Verify with `npm --prefix web run lint` and `npm --prefix web run build`, and in the browser that switching between English and 繁體中文 does not move the neighboring controls.
- [x] 2.3 Add a `ThemeSwitcher` component using Headless UI `Listbox` per design ("Use a Headless UI `Listbox`"), with the chosen-mode icon, a translated `aria-label` "Theme", option labels "System / Light / Dark" in `en.json`, "跟随系统 / 浅色 / 深色" in `zh-CN.json`, and "跟隨系統 / 淺色 / 深色" in `zh-TW.json` (with "Theme / 主题 / 主題" for the `aria-label`), and a check mark on the chosen option. Verify with `npm --prefix web test` (the locale key test) and `npm --prefix web run lint`.
- [x] 2.4 Place `ThemeSwitcher` next to `LanguageSwitcher` in `DashboardHeader`, and move both controls on the sign-in page into a right-aligned top row above the centered title per design ("Sign-in layout"). Verify with `npm --prefix web run build`, and in the browser at 375 px and desktop widths that the title is centered and nothing scrolls horizontally.

## 3. Integration checks

- [x] 3.1 Run `make lint`, `make test`, `make build`, and `openspec validate add-theme-preference --strict` on the final local head. Verify that all pass and record the head SHA.
- [x] 3.2 Browser acceptance against `bin/webtotp`, using the keyboard, for every scenario in `specs/web-client/spec.md`: light and dark modes on a system set to the opposite theme (sign-in, dashboard, every dialog, the native select menu, and scrollbars), returning to system mode, reload without a flash, sign-out keeping the mode, a second tab following the change, an invalid stored value, the theme list's keyboard operation, the system icon on a dark system, and the sign-in layout at 375 px. Repeat a quick pass in each interface language. Verify by recording the observations; screen readers are out of scope.

## Workflow follow-up

- Branch `feat/add-theme-preference` from the verified stable remote `main` and record the base SHA before implementing.
- After merge, start `restructure-app-navigation` (platform page, account page, account menu, top navigation) from the new `main`.
- Finish with the archive and PR sequence in the local workflow rules.
