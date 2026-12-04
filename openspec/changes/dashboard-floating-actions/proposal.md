# Proposal

## Why

Page-level account actions are scattered on the dashboard. "Add account" appears both as a button beside the page heading and as a button in the empty state. "Refresh OTP" is repeated in every card's actions menu, even though the refresh routine already works on many accounts at once. Moving both actions into one persistent vertical floating group keeps them reachable from any scroll position, takes repeated controls out of the cards, and leaves the cards focused on the code.

## What Changes

- Remove the "Refresh OTP" item from each card's actions menu. The menu keeps "Delete binding" and the bound date.
- Remove the "Add account" button beside the dashboard heading.
- Remove the "Add account" button from the empty-account state. Its title and hint stay. The "Clear search" button in the no-results state stays because it is not an add entry.
- Do not replace the removed add entries with a placeholder card or reserved blank space. The account grid ends with the last account card, and the page keeps its existing bottom spacing.
- Add a fixed, bottom-right, vertical floating action group with two circular icon-only buttons: a primary "Add account" button (bottom) and a secondary "Refresh all codes" button (above). Each button has an accessible name and a hover/focus tooltip.
- "Add account" opens the existing binding dialog with unchanged form behavior, validation, inline platform creation, success notice, and search reset.
- "Refresh all codes" runs the existing OTP refresh routine for every loaded account in one call. It keeps the same semantics as the old per-card refresh: request coalescing, skipping codes that are still valid, the failure back-off, and bounded batches. It shows a busy state while a refresh is in flight and is unavailable when no accounts are loaded.
- Everything else is unchanged: automatic OTP synchronization, copy, delete, search, pagination, platform management, user settings, language and theme behavior.
- Baseline note: the request mentions per-card refresh buttons and a trailing "add" card. Those belong to the v1.0.5 layout. Current `main` already moved refresh into the card menu and replaced the trailing card with heading and empty-state buttons. This change targets current `main`.

## Capabilities

### New Capabilities

- `account-dashboard-actions`: where and how the account dashboard exposes page-level actions (add account, refresh codes) and per-account actions (copy, delete). This includes their placement, availability, and accessibility.

### Modified Capabilities

None. No capability in `openspec/specs/` covers the account dashboard.

## Impact

- Code: `web/src/pages/Dashboard.tsx` (layout, card menu, empty state, new floating group) and the three locale files under `web/src/i18n/locales/` (new labels for refresh-all and the group; the now-unused `dashboard.refreshOTP` key is removed).
- No changes to stores, API services, backend, shared types, dependencies, Docker, CI, or version metadata.
- Visible UI change on every viewport: the dashboard bottom area gains a fixed overlay. No extra bottom space is reserved for it, so at the very end of the page the group can partly overlap the last card's copy button, which stays usable. Card menus must still render above the group.
- Validation: existing web tests, lint, and build, plus browser before/after screenshots, keyboard, responsive (mobile/desktop), and light/dark theme checks in an isolated dev environment.
