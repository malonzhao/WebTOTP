# UI Plan

Produced with the `ui-ux-pro-max` skill (rules applied: `error-recovery`, `aria-live-errors`, `error-feedback`, `color-not-only`, `loading-buttons`, `disabled-states`, `timeout-feedback`, `focus-states`, `touch-target-size`). No database match was found for an offline or server-unreachable pattern; that state follows the general `timeout-feedback` and `error-recovery` guidance. This is not a visual redesign: every element reuses the existing classes (`.error-message`, `.btn-primary`, `.btn-secondary`, `.icon-button`, `.field-error`) and their light and dark variants.

## 1. Server-unavailable state (app shell)

- Shown by `App.tsx` instead of the sign-in page when startup validation fails with `ServerUnavailableError`. Same centered layout as the loading screen (`min-h-screen`, `max-w-md`), so the page does not jump between states.
- Content: the app name as heading, one `.error-message` block with `role="alert"` stating that the server cannot be reached and that the session is kept, and a `.btn-primary` "Retry" button below it.
- Retry runs the validation again. While it runs, the button is disabled and reads "Loading…" (`loading-buttons`); the alert stays until the result arrives. Success shows the dashboard; a rejected session shows the sign-in page; another transient failure keeps this state.
- Focus: the Retry button receives focus when the state appears so a keyboard user can retry with Enter.

## 2. Errors where they occur

Each banner is an `.error-message` with `role="alert"`, a specific message, and an inline underlined "Retry" button (min height 44 px) that repeats only that operation (`error-recovery`).

| Operation | Placement | Retry action | Cleared by |
| --- | --- | --- | --- |
| First page of the list | Under the account count, above the grid | Reload the first page with the current search | A successful first-page load |
| Load more | Directly above the "Load more" button, replacing nothing else | Load the next page | A successful load or dismiss |
| Code refresh | Under the account count, separate from list errors | Forced code refresh (same as "Refresh all codes") | The next successful code refresh |
| Platform list | Inside the binding dialog and the platform management dialog | Reload platforms | A successful load |
| Create/rename/delete platform, create/delete binding | Inside the dialog that submitted it, at the top of the form | Submitting the form again | Reopening the dialog or a new submission |

- The load-more error has a "Dismiss" text button next to Retry, since the spec lets the user dismiss it.
- Starting one operation never clears another operation's banner.
- "Load more" is rendered only when `hasMore` is true; after a failed first load only the first-page banner shows.

## 3. Card "unavailable" state (undecryptable binding)

- The code area keeps its size (no layout shift) and shows a placeholder "— — —" in muted gray instead of the blue code.
- The status line below reads "Code unavailable · the stored secret cannot be decrypted" (localized) in the existing amber warning style, with an `ExclamationTriangleIcon` (`aria-hidden`) before the text so meaning does not depend on color (`color-not-only`).
- The copy button is disabled (`disabled` attribute, existing `.icon-button` disabled style). The card menu, including delete, stays available so the user can remove the binding.
- No countdown and no automatic retry are shown for this card until the list reloads.

## 4. Two-span code display

- The six digits render as `<span>123</span><span>456</span>` inside the existing `font-mono text-3xl tabular-nums` element, with the gap provided by a `0.35em` left margin on the second span instead of a literal space. The container stays inline rather than flex, because flex items are blockified and a selection across them gains a line break; this way a manual selection copies six digits.
- The container gets `aria-label` with the digits only when a code is shown; the placeholder stays "— — —".
- The copy button continues to announce "Copied" through the existing polite status region, and "Copy failed" when both the Clipboard API and the fallback fail.

## Acceptance

Checked in the browser acceptance of task 6.2: light and dark themes, 375 px and wide viewports, keyboard-only operation of every retry button and dialog, and focus visible on each control.
