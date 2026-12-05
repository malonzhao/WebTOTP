# Design

## Context

See proposal.md for motivation and the two delta specs for the behavior contract.

Planning started on `feat/polish-dashboard-interactions`, branched from remote `main` at `61a23bf346355708a22c6fb3b6039a70c631a2ce` (merge of PR #47, CI passed).

Current state relevant to the approach:
- `AccountCard.tsx` renders the code as a `<p>` with `select-text` and two spans split after the third digit, plus a separate `icon-button` copy button that is `disabled` while no code is visible. `copy()` re-checks validity, calls `copyCode`, and passes the result to the dashboard's `announce`.
- `Dashboard.tsx` owns `announce(message)`: it sets `notice` and clears it after 5 s. `notice` is rendered in a `role="status"` line between `ListAlerts` and the grid. `DashboardHeader` (settings success), `ConfirmDeleteModal`, `PlatformEditor`, and `BindAccountModal` reach it through callbacks.
- The countdown clock (`useOtpClock`) advances in whole seconds, driven by a 250 ms ticker. Codes use the 30-second period fixed by `totp-bindings`.
- `loadUserPlatforms` keeps the previous `userPlatforms` while a new request is pending. The count line switches to "Loading" whenever `isLoading` is true.
- `Modal.tsx` wraps Headless UI 2.2.10 `Dialog`. It has no transition. It returns focus itself in a `requestAnimationFrame` after `open` becomes false. Layers: floating group `z-10`, menus `z-20`, modal `z-30`.
- Visibility toggles: `UserSettingsForm` uses an eye or crossed-eye icon button (`visibilityToggleClassName`, `min-w-11`, `pr-12` on the field). `BindAccountModal` uses a text "Show" button (`min-w-16`, `pr-20`) whose label never changes. `LoginForm` has none.
- Web tests are `node --test` against a CommonJS harness with no DOM. `otp-display.ts` is pure and already tested.

The UI approach was evaluated with `ui-ux-pro-max`. The dataset's success-feedback and toast guidance (confirm actions visibly, auto-dismiss after 3–5 s) applies. Its search for countdown or progress guidance returned only a multi-step progress pattern, so the countdown bar follows general guidance: transform-only animation, reduced-motion support, and 3:1 non-text contrast. Screen-reader items are excluded by project rule. Existing ARIA attributes are kept.

## Goals / Non-Goals

**Goals:**
- Implement the specs with no store, API, or dependency changes.
- Keep the floating-group contract in `account-dashboard-actions` intact, including its layering and focus order.
- Keep each change local to the component that owns the behavior.

**Non-Goals:**
- A general notification system (queues, actions, manual dismissal, or errors moved out of their inline locations). The errors that the "Errors are shown where they occur" requirement keeps inline stay inline.
- Colour-token, focus-style, or header-menu clean-up from the UI review (P3). That is a separate change.
- A component test runner or new dependencies.

## Decisions

### D1. Code-area click delegates to the copy button
The code area (the rounded box containing the digits) gets an `onClick` that does nothing when `window.getSelection()` is non-empty and its anchor or focus lies inside the code element. Otherwise it calls the same `copy()` handler as the button. The box gets `cursor-pointer` only while the code is visible. The digits keep `select-text`, so dragging still selects them. The box is not a `<button>` and gets no `tabIndex`. The copy button stays the only focus stop and keyboard control.
- *Why:* the spec keeps manual selection as the fallback that the copy-failed notice tells users to use. Text inside a `<button>` cannot be reliably selected (Firefox disallows it), and a nested focusable wrapper would add a duplicate focus stop.
- *Alternative:* turn the whole code row into a `<button>`. Rejected because it breaks manual selection.
- *Alternative:* make the whole card clickable. Rejected during planning because of accidental activation near the actions menu.
- A double-click to select may also trigger a copy on the first click. This is harmless, since the clipboard gets the same digits.

### D2. Copy confirmation state lives in the card
`AccountCard` holds `copiedAt` local state, set after `copyCode` resolves and cleared by a 1.5 s timeout. The timeout is restarted on each copy and cleared on unmount. While it is set, the button renders `CheckIcon` instead of `DocumentDuplicateIcon`, in the same color and size. The button's `aria-label` is unchanged. The icon swap is a crossfade of at most 150 ms, which the global reduced-motion rule shortens.

### D3. Countdown fraction as a pure helper; bar animated by transform
Add `otpRemainingFraction(entry, monotonic, wall, periodMs = 30_000)` to `otp-display.ts`. It returns `clamp(remainingMs / periodMs, 0, 1)` and returns 0 for a missing entry. `CodeView` gains a `fraction` field: 0 when the code is not visible, otherwise computed from the same clock readings. Unit tests cover mid-period, full period, expired, the clamp above 1 from server rounding, and missing or undecryptable entries.
- The bar is a 3 px track (`bg-gray-200` / dark `bg-gray-700`) at the bottom of the code box. Its fill is `bg-blue-600` / dark `bg-blue-400`, or the amber tokens of the expiring text while `isExpiring`. Both fills are at least 3:1 against their track. These contrast pairs must be measured during acceptance.
- The fill is full width and scaled with `transform: scaleX(fraction)` from the left, with `transition: transform 1s linear` so whole-second clock steps look continuous. The fill element is keyed by the token, so a new code remounts at full width instead of animating back up.
- *Alternative:* a circular SVG ring. Rejected during planning because of the horizontal space it takes beside the code.
- *Alternative:* animate `width`. Rejected because it triggers layout on every card every second.

### D4. Toast replaces the status line; `announce` keeps its signature
Add `web/src/components/common/Toast.tsx`, which renders `message` in a fixed container. `Dashboard.tsx` keeps `announce`, its 5 s timer, and all callers unchanged. It renders `<Toast message={notice} />` instead of the line above the grid and removes that line's reserved `h-6` space.
- Placement: `fixed bottom-4 z-40 pointer-events-none`. On mobile it is horizontally `left-4 right-24`, which clears the 56 px floating column at `right-4` with 24 px to spare. From `sm` up it is centered (`inset-x-0 mx-auto w-fit max-w-md`) and offset with `sm:bottom-6`. At 640 px a `max-w-md` toast is centered across 640 px, ending at 544 px, while the group starts at 640 − 24 − 56 = 560 px, so they cannot overlap.
- Look: `rounded-lg bg-gray-900 text-white` (dark: `bg-gray-100 text-gray-900`), `px-4 py-3 text-sm shadow-lg`, wrapping with `break-words`. It shows only when `message` is non-empty. It fades in and fades out faster; reduced motion is handled by the global rule.
- Keeps the existing `role="status"` and `aria-live="polite"` from the line it replaces. These are attributes the project keeps, not new screen-reader work.
- `z-40` places it above the modal layer (`z-30`), so notices raised while a dialog is open (platform saved inside the manager) are visible. Headless UI marks content outside the dialog as inert, which is harmless for a non-interactive toast.
- *Alternative:* a toast library. Rejected because it needs a new dependency for one message slot.

### D5. Shared `VisibilityToggle`
Extract the settings form's toggle into `web/src/components/common/VisibilityToggle.tsx`. It renders an absolutely positioned button at the field's right edge, `min-w-11` and full field height. It shows `EyeIcon` while the value is hidden and `EyeSlashIcon` while it is shown. Its name is `auth.showField` or the new `auth.hideField` key, and it keeps `aria-pressed` and `aria-controls`. Fields using it get `pr-12`.
- Used by the three password-change fields, the sign-in password (new, with `type` toggled between `password` and `text`), and the add-account secret. The secret keeps its `type="text"` plus `-webkit-text-security` masking and its password-manager opt-outs; only the button changes, and its `onMouseDown` preventDefault is kept so focus stays in the field.
- Add `auth.hideField` ("Hide {{field}}" / "隐藏{{field}}" / "隱藏{{field}}") to the three locales. Remove `auth.show` once a repo-wide search confirms no other reference, and keep `locales.test.cjs` passing.

### D6. Platform manager delete button
Change the delete button from `icon-button` to `btn-secondary` with `text-red-700 dark:text-red-300`, keeping its existing `aria-label`. Both buttons then share height, border, and radius.

### D7. Search loading keeps count and dims cards
In `Dashboard.tsx`, the count line shows "Loading" only before `initialized`. After that it always shows `accountCount` for the current `total`. The grid gets `transition-opacity` and `opacity-60` while `initialized && isLoading`. The store is unchanged, since it already keeps the previous items during a reload.

### D8. Dialog transitions with Headless UI
Use Headless UI 2.2's built-in transitions: `transition` on the backdrop (converted to `DialogBackdrop`) and on `DialogPanel`, styled with `data-[closed]` utilities. The panel enters at `duration-200 ease-out` from `opacity-0 scale-95` and leaves at `duration-150 ease-in`. The backdrop fades with the same timings. Reduced motion is covered by the global CSS rule, which cuts transition durations to 0.01 ms.
- Focus: initial focus is applied when the panel mounts and is not delayed by the enter transition. The existing `requestAnimationFrame` return-focus logic must still win after the leave transition. Headless UI may restore focus itself when the dialog unmounts after leaving, about 150 ms later, which could override the custom target (the list heading after a deletion). If browser testing shows this, run the return-focus step from the leave transition's end instead of `open` becoming false. The spec does not change either way.
- Busy dialogs still ignore close requests, and the leave transition starts only when `open` becomes false.
- Content during the leave transition: `ConfirmDeleteModal` and `PlatformEditor` derive `open` from a `target` that the parent clears on close, so their content changed while fading out (the delete copy switched to the platform wording, and the editor title and input reset). Both render from the last non-empty target until the dialog unmounts, while behavior and API calls still use the current `target`. Added during implementation by user decision.

## Risks / Trade-offs

- [Headless UI's own focus restore after the leave transition could override the custom return target] → Covered by the D8 fallback. The "Deleting the focused account" scenario is checked in the browser.
- [Clicking near the code to dismiss an open card menu could also copy] → Headless UI closes the menu on the outside pointerdown, and the click still reaches the code box. Copying is non-destructive and confirmed by the toast. Accepted.
- [The countdown bar adds a per-second style update to every card] → It is a transform on a composited layer, and the card already re-renders each second for the countdown text.
- [The toast covers part of the bottom-centre content for 5 s] → It is non-interactive (`pointer-events-none`), so clicks pass through to the content beneath it.
- [Removing the status line moves the grid up by 24 px] → An intended layout change, checked in the before and after screenshots.

## Migration Plan

Frontend-only change with no data, API, or configuration migration. It ships with the normal web build. Rollback is reverting the PR. No version bump.
