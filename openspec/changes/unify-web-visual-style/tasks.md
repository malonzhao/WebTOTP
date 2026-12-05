# Tasks

## 1. Tokens, focus model, and CSS tidy-up

- [x] 1.1 Merge the two `@layer components` blocks in `web/src/index.css`, switch the body font to the system stack (design D7), and replace hard-coded outline colors with theme tokens; verify `make lint` and `make build` pass
- [x] 1.2 Replace raw `blue-*`/`red-*`/`green-*` classes with `primary-*`/`danger-*`/`success-*` in `web/src` and align the floating add button's dark colors with `btn-primary` (design D1); verify the D1 `grep` returns nothing and that light and dark screenshots of the dashboard, the dialogs, and the sign-in page match before and after, except for the floating add button in dark mode
- [x] 1.3 Apply the single focus model (design D2) to `.btn-*`, `.header-control`, and the global `:focus-visible` rule; verify in the browser that mouse clicks on dialog buttons show no ring, Tab shows exactly one outline on buttons, header controls, and the language select, fields show focus on click, and focus indicators measure ≥3:1 in both themes

## 2. Header and settings menu

- [x] 2.1 Rewrite `UserSettingsDropdown.tsx` on the Headless UI v2 Menu API with `.menu-action` items and a divider before Logout (design D3); verify in the browser that items are ≥44 px, the order and divider match the spec, keyboard arrow and Escape behavior works, the menu still layers above the floating group, and focus returns to the settings button after "Platform management" closes
- [x] 2.2 Collapse the language select to an icon-only control below `sm` (design D4); verify at 375 px in all three languages that the header is one row with no horizontal scroll, that choosing a language from the globe works with mouse and keyboard and its options are legible in both themes, and that at 1280 px the control looks as before and switching language does not move neighbors

## 3. Sign-in page and placeholders

- [x] 3.1 Add the app icon above the app name on the sign-in and server-unavailable screens, remove the card heading in `LoginForm.tsx`, and drop label-duplicating placeholders from `LoginForm.tsx` and `UserSettingsForm.tsx` (design D5); verify at 375 px and 1280 px in both themes against the sign-in spec scenarios, and that the expired-session notice still appears inside the card

## 4. Platform avatar

- [x] 4.1 Add `web/src/utils/avatar.ts` and `web/test/avatar.test.cjs`, and add `ES2022.Intl` to `tsconfig.app.json` (design D6); verify with `cd web && npm test` and `make build`
- [x] 4.2 Render the avatar in `AccountCard.tsx` (design D6); verify in the browser for a Latin name, a CJK name, an emoji-leading name, an unknown platform, and a very long name, in both themes and at 375 px, and measure initial contrast ≥4.5:1 on every palette color

## 5. Integration acceptance

- [x] 5.1 Run `make lint`, `make test`, and `make build` on the implementation head and confirm all pass
- [x] 5.2 In an isolated local environment (separate SQLite file, existing `.env` untouched), capture before and after screenshots of the sign-in page, the dashboard, each dialog, and each menu at 375 px and 1280 px in light and dark themes and all three languages, and re-run the `account-dashboard-actions` floating-group keyboard and layering scenarios

## Workflow follow-up

- If `polish-dashboard-interactions` merges first, rebase this branch onto the new `main`, resolve the shared files, and repeat 5.1 and 5.2 before merging.
- Follow the OpenSpec closing sequence in `CLAUDE.local.md` on `feat/unify-web-visual-style`.
