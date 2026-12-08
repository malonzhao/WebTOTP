# Design

## Context

Base: `main` at `b208016aa99d75e5fc4b376774e7802658c9f852` (`v3.0.0`).

`AccountCard` derives `visible` from `codeView()` in `web/src/utils/otp-display.ts`: `visible` is `seconds > 0`, and `seconds` is `0` both when the card is `unavailable` and when the current step's code has expired without a new one. `copyable` is `visible && (!revealed || token !== undefined)`. The copy button currently has:

- `disabled={!visible && !copying}`, so it is natively disabled at every step boundary until the batch response arrives (about 4–7 ms measured in v3.0.0 acceptance), and for as long as codes cannot be refreshed. A natively disabled button loses focus to `document.body`.
- `aria-disabled` when `copying || (visible && !copyable)`, which already covers the copy fetch and a shown card's pending refresh without losing focus.

`requestCopy()` already returns early when `!copyable || copying`, and the code area calls the same function, so activation is already ignored in every not-ready state. Only the focus behavior and the hover look need to change. `.icon-button` in `web/src/index.css` styles only native `:disabled` and keeps `hover:bg-gray-100 dark:hover:bg-gray-700` otherwise.

## Goals / Non-Goals

**Goals:**

- The copy button keeps focus through every temporary not-ready state.
- The not-ready look is the existing one (opacity 40, not-allowed cursor) in both themes, without the hover background.
- An `unavailable` card's copy button stays out of the Tab order.

**Non-Goals:**

- No change to when codes are fetched, to `codeView()`, or to copy behavior once a code is valid.
- No other icon buttons change.
- No screen-reader-specific behavior.

## Decisions

### D1: Native `disabled` only for `unavailable`

The button uses `disabled={unavailable}`. For every other state where a copy cannot happen (`copying`, or `!copyable`), it uses `aria-disabled="true"` and stays focusable. `unavailable` comes from the user-platforms store and does not flicker at step boundaries, so the native attribute no longer toggles while the user is focused on a working card.

Alternatives considered:

- `aria-disabled` for every state, including `unavailable`: rejected because an undecryptable or deleted card would become an empty Tab stop that can never do anything.
- Restoring focus after the button becomes enabled again: rejected because focus would still leave the button for a moment, and the browser has already moved it to `document.body`, so the user's position could not be told apart from a deliberate blur.

### D2: A pure state helper

Add `copyButtonState({ unavailable, copyable, copying })` to `web/src/utils/otp-display.ts`, returning `{ disabled, ariaDisabled, busy }`:

- `disabled` = `unavailable`;
- `ariaDisabled` = `!unavailable && (copying || !copyable)`;
- `busy` = `copying`.

`AccountCard` uses it for `disabled`, `aria-disabled`, `aria-busy`, and the not-ready classes. This keeps the decision testable in `web/test/otp-display.test.cjs` without rendering, matching how the project already tests `codeView()`.

### D3: Hover off while `aria-disabled`

The copy button's not-ready classes become `cursor-not-allowed hover:bg-transparent dark:hover:bg-transparent [&>svg]:opacity-40`, applied when `ariaDisabled` is true. Applying them on the button itself, rather than adding `aria-disabled:` variants to `.icon-button`, keeps other icon buttons unchanged and avoids variant-order specificity between `dark:hover:` and `aria-disabled:hover:`. The native `disabled` look for `unavailable` keeps coming from `.icon-button`'s `disabled:` styles.

The opacity is on the icon, not the button: an element's `opacity` also fades its `:focus-visible` outline, which would drop the 2px primary outline from about 4.9:1 to about 1.8:1 against the code area in the light theme, while the button now keeps focus for as long as codes cannot be refreshed. The button's background is transparent in this state, so fading only the icon gives the same look and keeps the outline at full color.

## Risks / Trade-offs

- [The step-boundary gap is a few milliseconds, so a manual test cannot hit it reliably] → Acceptance records a focus and attribute timeline across a boundary with a script, as in v3.0.0 acceptance, and holds the not-ready state longer by delaying or failing the batch request.
- [An Enter press during the gap does nothing] → This is the intended behavior; the code becomes valid within a fraction of a second at the boundary, and the button looks disabled meanwhile.
- [Producing an `unavailable` card needs a secret that cannot be decrypted] → Acceptance corrupts the encrypted secret in the isolated SQLite file only.
