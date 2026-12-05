# Design

## Context

See proposal.md for motivation and the delta specs for the behavior contract.

Planning started on `feat/unify-web-visual-style`, branched from remote `main` at `61a23bf346355708a22c6fb3b6039a70c631a2ce` (merge of PR #47, CI passed).

Current state:
- `tailwind.config.js` defines `primary`, `secondary`, `success`, and `danger` palettes. `primary` has the same hex values as Tailwind `blue` and `danger` the same as `red`. Components use `blue-*` and `red-*` directly in about 20 places: the code color, links, the spinner, field focus, tabs, the inline-platform link, and error text. The floating add button uses `primary-600` in dark mode while `btn-primary` uses `primary-700`.
- Focus styles: `.btn-primary`, `.btn-danger`, `.btn-secondary`, and `.field` use `focus:ring-2 focus:ring-offset-2`, which also appears on mouse focus. A global `button:focus-visible, a:focus-visible, [tabindex]:focus-visible` outline (blue-600, light blue in dark mode, 3 px offset) adds a second indicator on keyboard focus. `.header-control` suppresses the outline and uses a `focus-visible` ring instead. `index.css` has two `@layer components` blocks, and the second block overrides the first block's `rounded-md` with `rounded-lg`.
- `UserSettingsDropdown.tsx` uses the Headless UI v1-style `Menu.Button`/`Transition` API with `px-4 py-2 text-sm` items (about 36 px tall) and no divider. `ThemeSwitcher` uses the v2 `Listbox` with `anchor`.
- Header width at 375 px: 343 px of content. Title (~85 px) + gap 12 + language `w-36` (144) + theme 44 + settings `w-28` (112) + 2 × 8 gaps = 413 px, so it wraps today.
- `App.tsx` renders an `h1` app name, and `LoginForm` renders a card with its own `h2` "Login". The fields use their labels as placeholders, and so do the four settings fields.
- `web/public/favicon.svg` is a 32 × 32 blue rounded square with a white arc and dot.
- `tsconfig.app.json` uses `lib: ["ES2020", "DOM", "DOM.Iterable"]`.

Checked with `ui-ux-pro-max` Quick Reference rules `color-semantic`, `focus-states`, `focus-appearance`, `touch-target-size`, `destructive-nav-separation`, `input-labels`, `visual-hierarchy`, and `consistency`. Screen-reader items are excluded by project rule, and existing ARIA attributes are kept.

## Goals / Non-Goals

**Goals:**
- Converge tokens and focus styling with no visible color change except where the spec asks for one.
- Satisfy the narrow-header, settings-menu, sign-in, placeholder, and avatar requirements.

**Non-Goals:**
- A new palette, typeface, or dark-theme redesign.
- Changing input border colors. `.field`'s `gray-500` border is what gives fields their required 3:1 non-text contrast, so it is not lightened to match card borders.
- Brand logos for platforms.
- Behavior covered by `polish-dashboard-interactions` (toast, copy, transitions, visibility toggles).

## Decisions

### D1. Token replacement is mechanical
Replace `blue-N` with `primary-N` and `red-N` with `danger-N` in component class names. Use `success-*` where green appears. Amber stays raw, because no `warning` token exists and adding one is out of scope. Set the floating add button's dark classes to `dark:bg-primary-700 dark:hover:bg-primary-800`, the same as `btn-primary`. Because the hex values are equal, the rendered result is unchanged apart from that button. Verify with `grep -rnE "(text|bg|border|ring|outline|divide|from|to)-(blue|red|green)-[0-9]" web/src` returning nothing.
- *Alternative:* switch to CSS custom properties for theming. Rejected because it is a larger refactor with no user-visible gain now.

### D2. Single focus model
- Buttons, links, and `[tabindex]` keep the global `:focus-visible` outline as the only indicator. Remove `focus:ring*` and `focus:ring-offset*` from `.btn-primary`, `.btn-danger`, and `.btn-secondary`. Also remove their `focus:outline-none`, so the global outline applies.
- `.header-control` drops its special ring and the outline suppression, and uses the global outline too. On a `<select>` the global rule does not apply, because it covers only `button`, `a`, and `[tabindex]`, so extend the selector to include `select:focus-visible`. The language select gets the same outline. Note that `:focus-visible` on a select also matches pointer focus in some browsers; this is accepted because selects are fields.
- `.field` (inputs, the search input, selects in dialogs) keeps `focus:border-primary-500 focus:ring-2 focus:ring-primary-500` on any focus, per spec.
- Headless UI `ListboxOption` and `MenuItem` rows show their active state through background (`data-[focus]`), not outlines. That is unchanged.
- Hard-coded outline colors `#2563eb` and `#93c5fd` become `theme('colors.primary.600')` and `theme('colors.primary.300')`.

### D3. Settings menu on the v2 API
Rewrite `UserSettingsDropdown` with `MenuButton`, `MenuItems anchor="bottom end" transition`, and `MenuItem`. This matches `ThemeSwitcher` and removes the v1 `Transition` wrapper. Items use the shared `.menu-action` class (`min-h-11`), with icons kept. A `<div role="separator" class="my-1 border-t ...">` goes before Logout. The `buttonRef` prop and `z-20` layering stay, as `account-dashboard-actions` requires.

### D4. Language control collapses below `sm`
Keep the native `<select>`, which keeps keyboard behavior and the native list, and change only its presentation:
- Below `sm`: width `w-11`, `pl-0 pr-0`, `text-transparent`, chevron hidden, globe icon centered. Options get `text-gray-900 dark:text-gray-100`, because Chromium paints options in the select's text color and transparent options would be invisible.
- From `sm`: today's `w-36` with globe, name, and chevron.
- The fixed width at each breakpoint keeps neighbors from moving when the language changes, as the existing header requirement demands.
- Resulting row at 375 px: 85 + 12 + 44 + 8 + 44 + 8 + 112 = 313 ≤ 343 px. "Settings" in the longest language still fits in `w-28`; verify in all three languages.
- *Alternative:* move language into the settings menu on mobile. Rejected because it breaks the "same controls on sign-in and dashboard" pattern and hides a common control.

### D5. Sign-in identity
In `App.tsx`'s unauthenticated branch, render `<img src="/favicon.svg" alt="" class="mx-auto h-12 w-12">` above the existing `h1`. Remove the card's `h2` from `LoginForm`. Keep the "Login" submit label. Remove the label-duplicating `placeholder`s from `LoginForm` and `UserSettingsForm`. The `name@example.com` and search placeholders stay. The decorative image uses empty `alt` because the app name is the adjacent text, and screen-reader work is out of scope by rule. The server-unavailable branch gets the same icon for consistency.

### D6. Avatar helper
Add `web/src/utils/avatar.ts` with two pure functions:
- `avatarInitial(name?: string): string`. Trim the name, take its first grapheme with `Intl.Segmenter` when available, fall back to the first code point (`Array.from`), and upper-case it with `toLocaleUpperCase()`. Return `?` for an empty or missing name. Add `"ES2022.Intl"` to `tsconfig.app.json`'s `lib` for the `Intl.Segmenter` types.
- `avatarColor(name?: string): string`. Hash the trimmed name with 32-bit FNV-1a, take it modulo an 8-entry palette, and return a fixed class string. A missing name returns the neutral `bg-gray-500`. Palette: `bg-primary-700`, `bg-emerald-700`, `bg-violet-700`, `bg-rose-700`, `bg-amber-800`, `bg-cyan-800`, `bg-indigo-700`, `bg-teal-700`, all with `text-white`. Each pair is above 4.5:1, and the same pair is used in both themes. The full class strings are listed literally so Tailwind's content scan keeps them.
- The card header becomes `flex items-start gap-3`. The avatar is `h-10 w-10 shrink-0 rounded-lg grid place-items-center font-semibold`, and the name block keeps `min-w-0 break-words`.
- Tests in `web/test/avatar.test.cjs` cover Latin, CJK, a flag emoji, surrounding whitespace, an empty or missing name, determinism, and the fact that every palette entry is a literal string.

### D7. Font stack and CSS tidy-up
Set `body { font-family: ui-sans-serif, system-ui, -apple-system, 'Segoe UI', Roboto, 'Helvetica Neue', Arial, 'Noto Sans', 'PingFang SC', 'Microsoft YaHei', sans-serif; }`, which in practice is Tailwind's default `font-sans` plus CJK fallbacks. Merge the two `@layer components` blocks, keeping the later, effective values (`rounded-lg`, `min-h-11`, disabled styles).

## Risks / Trade-offs

- [This change and `polish-dashboard-interactions` edit the same files] → Each is planned from `main`. The second to merge rebases, resolves conflicts in `AccountCard.tsx`, `Modal.tsx`, `index.css`, and the forms, and reruns its browser checks.
- [Transparent select text could hide the selected language from sighted keyboard users below `sm`] → The globe icon and the opened native list show the options. The current language is visible in the list.
- [Removing the button focus ring changes how mouse users see a clicked button] → Intended by the spec. Keyboard users still get the outline.
- [Hash collisions give different platforms the same color] → Acceptable with 8 colors, since the initial and name still differ. The color is only an aid.

## Migration Plan

Frontend-only change. Rollback is reverting the PR. No version bump.
