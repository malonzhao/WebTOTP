# Design

## Context

See proposal.md for motivation and specs/account-dashboard-actions/spec.md for the behavior contract.

Planning started on `feat/dashboard-floating-actions`, branched from remote `main` at `16eb8bf926353f16be79f4ea80720738b090bd91`, whose application code matched the accepted dashboard UX of PR #5. Before the PR, the branch was rebased onto `432a5297b611403c6749587fa2c94626735dda50`, which rewrote the backend in Go and moved the web app from `apps/web` to `web`. Between the two bases, `Dashboard.tsx` and the user-platforms store changed only an import path, so the state below still holds.

Current state (`web/src/pages/Dashboard.tsx`):
- The heading block renders a `btn-primary` "Add account" button. The empty state renders either "Add account" or "Clear search", depending on the search query.
- Each card's Headless UI `Menu` contains "Refresh OTP", which calls `refreshOTPs([item.id])` and is disabled while `refreshingPlatforms` contains the item. It also contains "Delete binding" and the bound date.
- An effect calls `refreshOTPs(allLoadedIds)` every 250 ms and on `visibilitychange`, `pageshow`, and `online`. `refreshOTPs` fetches only codes whose `localExpiresAt` has passed, shares an in-flight request, backs off 5 s after a failure, and batches by 200. A manual refresh of a still-valid code is therefore a no-op today. The user accepted keeping that semantic.
- Layers: card menu `z-10`, header `UserSettingsDropdown` menu `z-10`, `Modal` `z-30` (portaled). `index.html` has no `viewport-fit=cover`, and no `scroll-padding` is set.
- Web tests (`node --test test/*.test.cjs`) cover stores through a CommonJS harness. There is no DOM/component test runner.

The UI approach was evaluated with `ui-ux-pro-max` against these rules: icon-button labels, z-index scale, fixed-element offsets, WCAG 2.2 focus-not-obscured, disabled states, and reduced motion. Its dataset has no floating-action-button pattern (no match after one retry), so FAB sizing and placement follow general Material conventions.

## Goals / Non-Goals

**Goals:**
- Implement the floating group with no store, API, or dependency changes.
- Keep keyboard users' path to "Add account" as short as today.
- Keep the focus and layering guarantees in the spec without reserving blank space, at 375 px and desktop widths, in both themes.

**Non-Goals:**
- Changing refresh semantics (forced regeneration of valid codes, reloading the account list) or adding new success notices.
- A speed-dial, extended (labelled) FAB, or hide-on-scroll behavior.
- Introducing a component test runner, a tooltip library, or Phosphor icons.
- Rewording the empty-state copy, or a version bump or release.

## Decisions

### D1. A small reusable `FloatingActionButton` component
Add `web/src/components/common/FloatingActionButton.tsx`. It renders one circular icon button plus its tooltip. Props: label, icon, `variant` (`primary` | `secondary`, which sets both size and colors), `unavailable`, `busy`, and `onActivate`. `Dashboard.tsx` renders the group and wires the actions.
- *Why:* `Dashboard.tsx` is already about 870 lines, and the tooltip needs local state for hover, focus, and Escape. Isolating it keeps the dashboard diff to layout and wiring.
- *Alternative:* inline JSX in `Dashboard.tsx`. Rejected because it would duplicate tooltip state for two buttons.

### D2. Tooltip implemented with local state, `aria-hidden`
The button gets `aria-label` from i18n. The tooltip is a sibling `<span aria-hidden="true">` positioned to the left of the button and vertically centered. It is shown while the pointer is over the wrapper or the button has keyboard (`:focus-visible`) focus. It is hidden on blur, on pointer leave, and on Escape. While the tooltip is visible, Escape is caught by a document-level listener, so it also works when the tooltip is open only because of hover. Escape does not move focus or stop propagation, so dialogs and menus still receive it. The tooltip sits inside the hover wrapper, with spacing created by padding rather than margin, so the pointer can move onto it (WCAG 1.4.13). The accessible name comes only from `aria-label`, so screen readers do not announce the name twice.
- *Alternative:* native `title`. Rejected because it does not show on keyboard focus or touch and its delay is user-agent dependent.
- *Alternative:* CSS-only `group-hover` / `group-focus-visible`. Rejected because it cannot be dismissed with Escape.

### D3. DOM placement for focus order; fixed position for layout
Render `<div role="group" aria-label={t("dashboard.pageActions")} class="fixed bottom-4 right-4 sm:bottom-6 sm:right-6 z-10 flex flex-col items-center gap-3">` directly after the heading block in `<main>`, where the removed button was. Children: refresh first, add second, so DOM order matches top-to-bottom visual order.
- *Why:* placing the group at the end of the DOM would put 2 focus stops per loaded card (20+ cards per page) between the header and "Add account". That is a keyboard regression compared with today's heading button.
- *Alternative:* render last in `<main>`. Rejected for that reason.

### D4. Sizes, colors, and icons
- Add: 56 px (`h-14 w-14`), `PlusIcon` 24 px. Colors follow the `btn-primary` tokens (`bg-primary-600 hover:bg-primary-700`, dark `bg-primary-700 hover:bg-primary-800`), white icon, `shadow-lg`.
- Refresh: 48 px (`h-12 w-12`), `ArrowPathIcon` 20 px. Uses a neutral surface (`bg-white border-gray-200 text-gray-700 hover:bg-gray-100`, dark `bg-gray-800 border-gray-600 text-gray-200 hover:bg-gray-700`) and `shadow-lg`.
- Gap 12 px, offsets 16 px on mobile and 24 px from `sm` up. Both targets exceed 44 px. The global `:focus-visible` outline (blue, 3 px offset, light blue in dark mode) is reused.
- Icons stay on Heroicons outline, the project's existing set. Adding Phosphor would introduce a dependency and mix icon styles.

### D5. Refresh wiring and busy state
`onActivate` calls `refreshOTPs(userPlatforms.map(item => item.id))`. The store is unchanged, so the coalescing, skip-valid, back-off, and batching rules apply as-is.
- Busy: a local `manualRefreshPending` flag set before the call and cleared in `finally`. It is not derived from `refreshingPlatforms.size`, because that set fills on every automatic rotation, about once per 30 s window, and would make the button flash. A refresh that finds nothing to fetch resolves immediately and shows no spinner. A click during an automatic in-flight request awaits it and shows the spinner.
- Unavailable: `userPlatforms.length === 0`.
- Both states use `aria-disabled="true"` plus a no-op handler, not the `disabled` attribute. A focused button that becomes `disabled` loses focus to `<body>`. Visual treatment: `opacity-50 cursor-not-allowed`. The spinner uses `motion-safe:animate-spin`, so reduced-motion users see a static, dimmed icon. The global reduced-motion rule already shortens animations.

### D6. Layering scale
FAB group `z-10` < dropdown menus `z-20` (card `Menu.Items` and `UserSettingsDropdown` `Menu.Items`, both raised from `z-10`) < `Modal` `z-30` (unchanged). This avoids relying on DOM order and arbitrary values. The card `<article>` and the `relative` menu wrappers set no z-index, so they create no stacking contexts that would trap the menu.
- *Alternative:* FAB `z-20` with menus `z-30`. Rejected because menus would tie with the modal layer.

### D7. No reserved bottom space; focus visibility through scroll padding
At the user's request, `<main>` keeps its existing `py-6 sm:py-8` with no extra bottom padding, and the grid gets no placeholder item.
- **Overlap at the end of the page:** the group occupies at most 116 px (48 + 12 + 56) plus its offset. Computed from the current paddings, at both 375 px and 1280 px widths the 48 px refresh button covers the right ~20 px of the last card's 44 px copy button. The code, countdown, menu button, and "Load more" (centered) stay uncovered. From 1440 px up, the group sits outside the `max-w-7xl` content and does not overlap.
- **Focus visibility:** `index.css` adds `html { scroll-padding-bottom: 10rem; }`. It adds no visible space. It makes sequential focus navigation scroll a newly focused control above the group whenever the page can still scroll (WCAG 2.4.11). At the page end, the partly visible copy button still satisfies 2.4.11, which only requires that the control is not entirely hidden.
- The login page has no fixed footer, so the global rule has no visible effect there.
- *Alternative:* `pb-40` bottom clearance. Rejected by the user: no blank space at the end of the list.
- *Alternative:* hide the group on scroll. Rejected because it was not requested and makes the actions disappear while browsing.

### D8. Removals and i18n
- Remove the heading button (the heading block keeps title and subtitle).
- In the empty state, render the button only when `search` is set (Clear search).
- Remove the card menu's refresh `Menu.Item`.
- Keep `ArrowPathIcon` and `PlusIcon` imports for the group.
- i18n in `en.json`, `zh-CN.json`, `zh-TW.json`: add `dashboard.pageActions` ("Page actions" / "页面操作" / "頁面操作") and `dashboard.refreshAllCodes` ("Refresh all codes" / "刷新全部验证码" / "重新整理全部驗證碼"). Reuse `dashboard.bindPlatform` for the add button. Delete the now-unused `dashboard.refreshOTP` from all three files after a repo-wide check for other references.

### D9. Verification without new dependencies
Adding jsdom or Testing Library would need new dependencies, which require user approval, so no component tests are added. Coverage instead:
- The unchanged store tests, `make lint`, and `make build`.
- Browser acceptance in an isolated local dev environment through Chrome DevTools MCP, with before and after screenshots of the same states: list, empty, no-results, card menu open, mobile 375 px, desktop 1280 px, light and dark themes, and all three languages.
- Keyboard checks (focus order, tooltip on focus, Escape, Enter and Space, focus retained while busy) and network observation of refresh requests.
- The local environment must use its own SQLite file and must not overwrite an existing `.env`.

## Risks / Trade-offs

- [With no reserved space, at the end of the page the refresh button partly covers the last card's copy button (about 20 of 44 px at 375 px and 1280 px)] → Accepted by the user. The left part stays clickable, keyboard activation is unaffected, widths of 1440 px and up have no overlap, and a click on the covered part only triggers a harmless refresh. Measured and screenshotted during acceptance.
- [A fixed group overlays the right edge of cards while scrolling] → `scroll-padding-bottom` scrolls focused controls clear, and pointer users can scroll. This is the standard FAB trade-off.
- [`scroll-padding` handling of focus navigation varies by browser] → Verify in Chrome during acceptance. If a focused control can still be fully hidden, scroll it into view from a focus handler on the card controls instead. That is an implementation-level fallback; the spec does not change.
- [Clicking refresh while all codes are valid has no visible effect] → Accepted by the user during planning, matching the old per-card behavior. Each card's countdown and status line still show code state.
- [The empty state no longer has an inline add button, which hurts discoverability for first-time users] → User decision. The always-visible primary FAB and the "Add your first account" title remain.
- [The busy indicator reflects only user-started refreshes] → Automatic refreshes stay visible through each card's "Updating code…" status, as today.
- [Raising the header dropdown z-index touches `UserSettingsDropdown.tsx`] → A one-token change, required by the layering requirement. Verified by opening the menu on a short viewport.

## Migration Plan

Frontend-only change with no data, API, or configuration migration. It ships with the normal web build. Rollback is reverting the PR. No version bump is part of this change; release preparation follows the repository's separate process.
