# Validation

## Baseline

- Branch: `feat/dashboard-floating-actions`
- Base: `16eb8bf926353f16be79f4ea80720738b090bd91` (`git merge-base HEAD origin/main` matches `origin/main`)
- GitHub CI status of the baseline is handled by the user outside this workflow.

## Isolated Environment

- API: `apps/api` `pnpm dev` on port 3000 with shell-exported variables (`NODE_ENV=development`, local-only keys) and `DATABASE_URL=file:/tmp/webotp-fab/otp.db`. No `apps/api/.env` was created or overwritten.
- Web: Vite on port 5173 proxying `/api` to port 3000.
- Data: seeded `admin` user plus 26 bindings across 4 platforms (`hasMore=true` after the first 20); a second user `empty` with no bindings for the empty state.
- Browser: Chrome DevTools MCP, isolated contexts `webotp-fab` (admin) and `webotp-fab-empty` (empty user).
- Screenshots are stored locally in `.validation/dashboard-floating-actions/` (excluded via `.git/info/exclude`, not committed).

## Before Evidence (base `16eb8bf`)

| State | Screenshot |
| --- | --- |
| Desktop 1280 light, top | `before-desktop-light-top.png` |
| Desktop 1280 light, full page | `before-desktop-light-full.png` |
| Desktop 1280 light, bottom | `before-desktop-light-bottom.png` |
| Desktop 1280 light, card menu open (shows "Refresh OTP") | `before-desktop-light-card-menu.png` |
| Desktop 1280 dark, top / full page | `before-desktop-dark-top.png`, `before-desktop-dark-full.png` |
| Mobile 375 light, top / bottom | `before-mobile-light-top.png`, `before-mobile-light-bottom.png` |
| Mobile 375 dark, top | `before-mobile-dark-top.png` |
| No-results (search `zzz-no-match`) | `before-desktop-light-no-results.png` |
| Empty account list (`empty` user) | `before-desktop-light-empty.png` |

Baseline bottom spacing (scrolled to the end):

| Viewport | `main` padding-bottom | Gap below "Load more" | Gap below last card |
| --- | --- | --- | --- |
| 375 | 24px | 24px | 92px |
| 1280 | 32px | 32px | 100px |

## Tested Content

- Working tree on top of `16eb8bf`, with the code changes in `Dashboard.tsx`, `FloatingActionButton.tsx` (new), `UserSettingsDropdown.tsx`, `index.css`, and the three locale files.
- Includes the review follow-up: single-sentence comments, plus `pointer-events-none` on the group container and `pointer-events-auto` on each button wrapper.
- The commit that adds this file contains exactly this tested content.

## Automated Checks

| Command | Result |
| --- | --- |
| `pnpm -F @webotp/web test` | 18 passed, 0 failed |
| `pnpm -F @webotp/web lint` | 0 errors, 1 pre-existing warning (`UserSettingsForm.tsx:60`, unchanged from baseline) |
| `pnpm -F @webotp/web build` | `tsc` and `vite build` succeeded |
| `git diff --check` | clean |
| `openspec validate dashboard-floating-actions --strict` | valid |
| Diff scope | exactly the 7 files listed in task 5.1, plus this change's files |

## Code Review

A fresh-context reviewer compared the diff against the proposal, design, spec, and tasks.

- **Blocking issues:** none.
- **Fixed after review:**
  - A comment that enumerated props.
  - Click interception by the group container's transparent area, including the 12px gap between buttons. The container now uses `pointer-events-none`.
- **Accepted observations (see Limitations):**
  - Headless UI menu scroll-lock padding.
  - Keyboard-opened menus near the bottom scroll because of `scroll-padding`.
  - The tooltip can linger under the dialog backdrop until the pointer moves.
  - A redundant ref guard.

## Browser Acceptance (Chrome DevTools MCP)

| Spec scenario | Result | Evidence |
| --- | --- | --- |
| Group stays visible while scrolling (refresh above add, bottom-right) | Pass | `after-desktop-light-top.png`, `after-mobile-light-top.png`; group `position: fixed`, `z-index: 10` |
| Group present in loading, empty, no-results, and list-error states; add can be activated | Pass | `after-desktop-light-empty.png`, `after-desktop-light-no-results.png`, `after-desktop-light-list-error.png` |
| Open the add-account dialog (keyboard Enter) with an empty form | Pass | `after-desktop-light-add-dialog.png` |
| Successful add closes the dialog, clears search (`user2` → ""), reloads (27 accounts), announces "Account added" | Pass | measured via script; the test account was deleted afterwards |
| Heading area has no add button | Pass | before/after `*-top.png` |
| Empty state shows title and hint only (0 buttons) | Pass | `before-` / `after-desktop-light-empty.png` |
| No-results keeps "Clear search", which clears the query | Pass | `after-desktop-light-no-results.png` |
| Expired codes refresh together, including the "Load more" page | Pass | auto-sync paused in-page by overriding `document.visibilityState` and waiting past expiry; one click → one `otp/batch` request with 26 ids, HTTP 200, all 26 codes and countdowns replaced |
| Valid codes left unchanged | Pass | click with ≥8s remaining → 0 batch requests, codes identical |
| Accounts from later pages included | Pass | the batch above covered user01–user06 from page 2 |
| Refresh failure keeps existing handling | Pass | offline → one failed request (status 0), "Failed to generate OTP" with Retry; a second click within 5s sent no request; after reconnecting, auto-sync recovered without a click (`after-desktop-light-refresh-offline-error.png`) |
| No accounts loaded → unavailable | Pass | `empty` user: a11y tree reports "Refresh all codes" disabled (`aria-disabled="true"`, no `disabled` attribute), click sent 0 requests, focus stayed |
| Busy while user-started refresh is pending | Pass | Slow 3G: Enter, Enter, Space → one request, `aria-disabled="true"` plus spinner during the request, focus kept on the button, cleared afterwards (`after-1440-dark-refresh-busy-focus.png`) |
| Card menu without refresh | Pass | menu items: "Delete Binding" plus the bound date (`before-desktop-light-card-menu.png` vs `after-desktop-light-card-menu-over-fab.png`) |
| Copy remains available on the card | Pass | "Copied code for user01@example.com" announced, including on the partly covered last card |
| Codes rotate without manual refresh | Pass | observed rotation and post-offline recovery with no clicks |
| Screen reader names follow the language | Pass | en: Page actions / Refresh all codes / Add account; zh-CN: 页面操作 / 刷新全部验证码 / 添加账户; zh-TW: 頁面操作 / 重新整理全部驗證碼 / 新增帳戶 (tooltips match) (`after-desktop-light-zh-CN.png`) |
| Tooltip on keyboard focus with visible focus ring | Pass | `after-desktop-light-keyboard-focus-tooltip.png` |
| Escape dismisses the tooltip | Pass | with focus: opacity 0, focus stays on the button; hover only: opacity 0, focus unchanged |
| Tooltip hoverable (WCAG 1.4.13) | Pass | 67 hit-test samples from tooltip to button all stay within the hover wrapper |
| Keyboard order | Pass | Switch Language → Settings → Refresh all codes → Add account → Search → first card actions |
| No trailing placeholder | Pass | no element after the last card |
| Page ends without reserved space | Pass | 375: `main` pb 24px, gap below "Load more" 24px, below last card 92px; 1280: 32 / 32 / 100px. Identical to baseline. |
| Last card stays operable (worst case) | Pass | 1280 (search `user0`, last card in right column) and 375 (all loaded): the copy button has 19px of 44px intercepted and 25px clickable; code, countdown, and menu button uncovered; "Load more" uncovered (`after-desktop-light-bottom-rightcol-overlap.png`, `after-mobile-light-bottom-all-loaded-overlap.png`) |
| Focused control scrolled clear | Pass | Tab to a covered copy button mid-page → Chrome scrolled 24px and the control cleared the group. The D7 fallback was not needed. |
| Menus layer above the group | Pass | card menu (`z-20`) and header user menu at 1280×280 both win hit-tests in the overlap (`after-desktop-light-card-menu-over-fab.png`, `after-short-viewport-user-menu-over-fab.png`) |
| Dialog covers the group | Pass | add, delete, platform management, and user settings dialogs: hit-tests cannot reach either button |
| Touch targets on mobile | Pass | 48×48 and 56×56, 12px apart, 16px from the edges at 375; no horizontal scroll |
| Both themes | Pass | contrast: icons 10.31 / 5.17 (light) and 11.86 / 6.70 (dark); tooltips 17.74 / 16.12; focus ring 4.95 / 9.84 (`after-desktop-dark-*.png`, `after-mobile-dark-top.png`) |

Regression checks: delete binding, platform management, user settings, search, "Load more", and automatic rotation behave as before.

## After Evidence

All before states have after counterparts:

- `after-desktop-light-top.png`, `-full.png`, `-bottom.png`
- `after-desktop-light-card-menu-over-fab.png`
- `after-desktop-dark-top.png`, `-full.png`
- `after-mobile-light-top.png`, `-bottom.png`
- `after-mobile-dark-top.png`
- `after-desktop-light-no-results.png`, `after-desktop-light-empty.png`

Additional: overlap, busy, error, keyboard tooltip, add dialog, short-viewport menu, and zh-CN screenshots.

## Limitations

- No component test runner exists; the UI behavior is covered by browser acceptance, not automated tests. Adding one requires new dependencies.
- Reduced motion was verified statically: the spin rule only exists under `(prefers-reduced-motion: no-preference)`. The DevTools MCP cannot emulate the preference live.
- Background-tab suspension and recovery were not exercised with a real hidden tab. The paused-auto-sync test overrode `visibilityState` in-page, and a visible page does not validate real background behavior.
- Clicking refresh while every code is valid sends no request, as accepted during planning. The button still shows a brief (~0.1s) busy state, because React applies the completion update in a later task.
- With no reserved bottom space, the refresh button intercepts 19px of the last card's copy button at the page end on 375 and 1280 widths. This was accepted by the user. Widths of 1440px and up showed no overlap.
- Headless UI menus lock scrolling and pad `<html>` for the scrollbar width. On systems with always-visible scrollbars, the fixed group may shift by that width while a menu is open. This is pre-existing library behavior, outside this change, and not observed on macOS overlay scrollbars.
- After a mouse click on "Add account", the tooltip can stay rendered under the dialog backdrop until the pointer moves. It has no functional effect.
- Only Chrome was tested.
