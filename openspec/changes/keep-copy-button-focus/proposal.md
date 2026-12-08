# Proposal

## Why

Each time a 30-second step ends, a card's code is briefly not valid until the next batch response arrives, and its copy button is natively disabled for that moment, about 5 ms in v3.0.0 acceptance. A keyboard user whose focus rests on that button loses it to the page body and must tab back from the start. The same happens for as long as codes cannot be refreshed. The behavior dates back to v2.1.0; v3.0.0 fixed only the copy fetch and shown-card refresh waits.

## What Changes

- While a card's code is temporarily not valid, its copy button stays focusable and keeps keyboard focus, but looks disabled and ignores activation. This covers the gap after a step ends, a pending refresh, and codes that cannot be refreshed for now.
- The disabled look is the same in both themes as before (reduced opacity, not-allowed cursor), and the hover highlight is off.
- A card whose code is unavailable (its secret cannot be decrypted, or the binding no longer exists) keeps a copy button that cannot receive focus, so it is not an empty Tab stop.
- No API, data, or dependency change. Merging a `fix/` PR publishes a patch release.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `account-dashboard-actions`: new requirements that the copy button keeps keyboard focus while its card's code is temporarily not valid, and that it is not focusable while the code is unavailable.

## Impact

- Frontend only: `web/src/components/dashboard/AccountCard.tsx`, a small pure helper under `web/src/utils/` for the button state, and tests under `web/test/`.
- No backend, API, or database change.
