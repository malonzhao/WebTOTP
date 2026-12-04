# Validation

## Baseline

- Branch: `feat/dashboard-floating-actions`
- Base: `16eb8bf926353f16be79f4ea80720738b090bd91` (`git merge-base HEAD origin/main` matches `origin/main`)
- GitHub CI status of the baseline is handled by the user outside this workflow.
- On 2026-12-04 the branch was rebased onto `432a5297b611403c6749587fa2c94626735dda50` and revalidated; see "Revalidation on `432a529`" at the end. The sections before it record the original run on `16eb8bf`.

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

## Revalidation on `432a529`

The branch was rebased from `16eb8bf` onto `432a5297b611403c6749587fa2c94626735dda50`, which is remote `main` after PR #18 with CI passing on that merge commit. The only conflict was the location of the new `FloatingActionButton.tsx`: the web app had moved from `apps/web` to `web`, so the file moved with it and its content is unchanged. Between the two bases, `Dashboard.tsx` and the user-platforms store differ only in one import path.

Tested code: `c118168` (tree `18248fc`), identical to a trial merge of the original commit into `432a529`. The commit that adds this section changes only this change's proposal, design, tasks, and validation files.

### Automated Checks on `c118168`

| Command | Result |
| --- | --- |
| `make lint` | 0 errors, 1 warning (`UserSettingsForm.tsx:60`, unchanged on `main`) |
| `make test` | 9 Go packages `ok`; web tests 22 passed, 0 failed |
| `make build` | web build, bundle copy, and `go build` succeeded |
| `git diff --check` | clean |
| `openspec validate dashboard-floating-actions --strict` | valid |
| `openspec validate --specs` | 8 passed, 0 failed |

### Environment

- `bin/webtotp` from the branch, with the embedded web app, ran as two instances with their own data directories under `/tmp`, generated secrets, and `ADMIN_PASSWORD`. No `.env` file was read or written.
- Instance A: `admin` with 26 bindings across 4 platforms (`hasMore=true` after 20). Instance B: `admin` with no bindings.
- Browser: Chromium through Playwright MCP at `http://127.0.0.1`, at 1280×800, 375×740, and 1280×280, with light and dark themes through `prefers-color-scheme` emulation.
- Screenshots are stored locally in `.validation/dashboard-floating-actions/rebase-432a529/` and are not committed.

### Browser Acceptance

| Spec scenario | Result | Evidence |
| --- | --- | --- |
| Group stays visible while scrolling | Pass | `position: fixed`, `z-index: 10`. At 1280, refresh (48px) sits above add (56px), 12px apart and 24px from the right and bottom. |
| Group present in loading, empty, no-results, and list-error states | Pass | Loading: 6 skeleton blocks while the list response was delayed 6s. Empty: instance B. No-results: search `zzz-no-match`. List error: the list request answered 500, showing "Internal server error" with Retry. In each state the group was visible and "Add account" opened the dialog. |
| Open the add-account dialog with an empty form | Pass | Enter and Space each open it with platform, account name, and secret empty. Escape returns focus to the button. |
| Successful add keeps existing outcome | Pass | With search `user2`, submitting closed the dialog, cleared the search, reloaded the list (27 accounts), and announced "Account added". The account was deleted afterwards. |
| Heading area has no add button | Pass | The heading block has no button. The page has one "Add account" button, inside the group. |
| Empty state shows guidance only | Pass | "Add your first account" and its hint. `main` has no button outside the group. |
| No-results keeps "Clear search" | Pass | Buttons in `main`: the two group buttons and "Clear search", which clears the query. |
| Expired codes refresh together | Pass | Auto-sync was paused by overriding `document.visibilityState` and the codes expired. One click sent one `otp/batch` request with 26 ids, answered 200, and all 26 codes were replaced. |
| Valid codes are left unchanged | Pass | A click with 13s left sent 0 requests, and the codes stayed identical. |
| Accounts from later pages are included | Pass | The 26 ids above include the 6 accounts from the "Load more" page. |
| Refresh failure keeps existing handling | Pass | The batch request was aborted as disconnected, which showed "Failed to generate OTP" with Retry. A second click within 5s sent no request. After the network returned, the codes recovered within 6.3s without a click. |
| No accounts loaded | Pass | On instance B, while loading, and after the list error: `aria-disabled="true"`, no `disabled` attribute, and disabled in the accessibility tree. Enter, Space, and click sent 0 requests, and focus stayed on the button. |
| Busy while user-started refresh is pending | Pass | With the response delayed 3s, Enter, Enter, and Space sent 1 request. The button had `aria-disabled="true"`, a spinner, and opacity 0.5, and kept focus. These cleared after the response. |
| Reduced motion | Pass | Emulating `prefers-reduced-motion: reduce` while busy changed the spinner's `animation-name` from `spin` to `none`. |
| Card menu without refresh | Pass | Items: "Delete Binding" and "Bound at: 12/4/2026". |
| Copy remains available on the card | Pass | The clipboard matched the displayed code, and "Copied code for user26@example.com" was announced. |
| Codes rotate without manual refresh | Pass | With no input, the first card changed from `119 586` (9s left) to `280 464` (30s). |
| Screen reader names follow the language | Pass | The en, zh-CN, and zh-TW group label, button names, and tooltips match the original run. |
| Tooltip on keyboard focus | Pass | Opacity 1, with a `solid 2px` focus outline. |
| Escape dismisses the tooltip | Pass | With focus: opacity 0 and focus stays. Hover only: opacity 0 and focus is unchanged. |
| Tooltip hoverable (WCAG 1.4.13) | Pass | 21 pointer samples from the button to the tooltip all kept it visible. |
| Keyboard order | Pass | Switch Language → Settings → Refresh all codes → Add account → search → first card actions → copy. |
| No trailing placeholder | Pass | The last grid item is the last card. |
| Page ends without reserved space | Pass | 375: `main` padding-bottom 24px, 24px below "Load more", 92px below the last card. 1280: 32 / 32 / 100px. Both are identical to the original baseline. |
| Last card stays operable | Pass | Worst cases: 1280 with search `user0` (last card in the right column), and 375 with all 26 loaded. 25 of the copy button's 44px are clickable. The code, the countdown text, the menu button, and "Load more" are uncovered. Copy works by Enter and by clicking its left part. |
| Focused control scrolled clear | Pass | At 375, tabbing to a copy button below the viewport scrolled it to y=352. The group starts at y=608, and 98% of the button was hit-testable. |
| Menus layer above the group | Pass | A bottom-right card menu (`z-index: 20`) wins the hit test over refresh, and its "Delete Binding" item opens the dialog. At 1280×280, the user menu's "Logout" item overlaps refresh and wins the hit test. |
| Dialog covers the group | Pass | Add, delete, Platform Management, and User Settings dialogs: neither group button is hit-testable. |
| Touch targets on mobile | Pass | 48×48 and 56×56, 12px apart, and 16px from the right and bottom at 375, with no horizontal scroll. |
| Both themes | Pass | Contrast matches the original run: icons 10.31 / 5.17 (light) and 11.86 / 6.70 (dark), tooltips 17.74 / 16.12, and focus ring 4.95 / 9.84. |

The console showed no Content Security Policy messages under the web CSP added on `main`. The only errors were the induced failures: the aborted batch request, an unauthenticated probe request, and two 500 list responses.

The regression checks covered add, delete, copy, search, "Load more", Platform Management, User Settings, automatic rotation, and session persistence across reloads.

During the layering check, a first script clicked the first user-menu item that overlapped the group. At 1280×280 that item is "Logout", so the session ended with a logout request answered 200. This also showed that the item can be activated over the group. The check was then repeated without activating it.

### Limitations of the Revalidation

- Only Chromium was tested. A real background tab was not exercised; visibility was overridden in the page.
- The countdown line is a full-width block, so at the end of the page its box extends under the refresh button. The text "Valid for Ns" ends well before the button. Longer status texts, such as the retrying message, were not measured at the end of the page.
- The limitations of the original run still apply.
