# Tasks

## 1. Baseline and Before-State Evidence

- [x] 1.1 Confirm `feat/dashboard-floating-actions` is based on `16eb8bf926353f16be79f4ea80720738b090bd91` and record it in `validation.md`. Verify with `git merge-base HEAD origin/main`. The user handles GitHub CI status for the baseline outside this workflow.
- [x] 1.2 Start an isolated local environment (`pnpm dev`) backed by its own SQLite file, without overwriting an existing `apps/api/.env`. Seed enough bindings to need "Load more" (more than 20) and to scroll. Capture before screenshots with Chrome DevTools MCP for: list, card menu open, empty state, no-results, 375 px and 1280 px widths, light and dark themes. Verify that the screenshots exist and are referenced in `validation.md`.

## 2. Floating Action Button Component

- [x] 2.1 Create `apps/web/src/components/common/FloatingActionButton.tsx` per design D1, D2, D4, and D5:
  - circular primary/secondary variants and 56/48 px sizes;
  - `aria-label`;
  - an `aria-hidden` tooltip shown on hover and focus, hoverable, and dismissed by Escape without moving focus;
  - `aria-disabled` with a no-op handler for unavailable and busy states;
  - a `motion-safe:animate-spin` spinner slot.

  Verify that `pnpm -F @webotp/web lint` and `pnpm -F @webotp/web build` pass.

## 3. Dashboard Integration

- [x] 3.1 Render the `role="group"` floating group (refresh, then add) directly after the heading block in `<main>`, with the fixed bottom-right classes from D3, and wire "Add account" to the existing `openBinding`. Verify in the browser that the dialog opens empty and that a successful add still closes it, clears search, reloads the list, and announces "Account added".
- [x] 3.2 Wire "Refresh all codes" to `refreshOTPs` over all loaded IDs, with the `manualRefreshPending` busy flag and the "no accounts loaded" unavailable state (D5). Verify via DevTools network observation:
  - expired codes, including on a "Load more" page, refresh in one activation;
  - all-valid codes send no request;
  - repeated activation while pending sends nothing extra and keeps focus;
  - an offline failure shows the existing error and back-off;
  - the button is announced unavailable with no accounts.
- [x] 3.3 Remove the heading "Add account" button, the empty-state "Add account" button (keep "Clear search" for no-results), and the card menu refresh item (D8). Verify with an a11y snapshot that the heading, empty state, and card menu match the spec, and that copy and delete still work.
- [x] 3.4 In `en.json`, `zh-CN.json`, and `zh-TW.json`, add `dashboard.pageActions` and `dashboard.refreshAllCodes`, and remove `dashboard.refreshOTP`. Verify with `grep -rn "refreshOTP\"" apps/web/src` (no hits) and a valid JSON parse of each file. Switching languages must change the group label, both button names, and the tooltips.

## 4. Layering and Focus Visibility

- [x] 4.1 Raise the card `Menu.Items` and `UserSettingsDropdown` `Menu.Items` from `z-10` to `z-20`, keeping the FAB group at `z-10` and `Modal` at `z-30` (D6). Verify in the browser that a bottom-right card menu and the header user menu on a short viewport render above the group and are clickable, and that every dashboard dialog's backdrop covers the group.
- [x] 4.2 Add `html { scroll-padding-bottom: 10rem; }` to `index.css`, with no extra bottom padding on `<main>` and no placeholder grid item (D7). At 375 px and 1280 px, scroll to the end and verify:
  - the page ends with its existing bottom spacing and no blank area;
  - the last card's code, countdown, and menu button and "Load more" are uncovered;
  - the last card's copy button is at least partly visible and works by click and keyboard;
  - a screenshot records the overlap.

  Tab to a control on a card above the last row that sits behind the group and verify that it scrolls clear. If Chrome does not honor `scroll-padding` for focus navigation, apply the D7 fallback and re-verify.

## 5. Integration Acceptance

- [x] 5.1 Run `pnpm -F @webotp/web test`, `pnpm -F @webotp/web lint`, `pnpm -F @webotp/web build`, `git diff --check`, and `openspec validate dashboard-floating-actions --strict`. Verify that all pass and that the diff touches only `Dashboard.tsx`, `FloatingActionButton.tsx`, `UserSettingsDropdown.tsx`, `index.css`, the three locale files, and this change's files.
- [x] 5.2 Browser acceptance against the spec in the isolated environment:
  - after screenshots matching every before state from 1.2;
  - keyboard order (header → refresh → add → search → cards), visible focus, tooltip on focus and Escape, Enter and Space activation;
  - 44 px targets and spacing at 375 px;
  - light and dark themes;
  - three languages;
  - reduced-motion emulation (static busy icon);
  - regressions: automatic code rotation, copy, delete, search, "Load more", platform management, and user settings.

  Verify that each spec scenario is marked pass or fail with evidence.
- [x] 5.3 Record in `validation.md`:
  - tested head SHA;
  - acceptance criteria results;
  - automated check output;
  - before and after screenshot pairs;
  - limitations: no component test runner, background-tab behavior not covered by a visible page, and refresh with all-valid codes intentionally has no visible effect.

  Verify that the file is complete before requesting review.

## Workflow follow-up

- Commit with an English message on `feat/dashboard-floating-actions`. The user handles push, PR, CI, and merge on GitHub.
- After the user merges, archive this change, which creates `openspec/specs/account-dashboard-actions/spec.md`.
