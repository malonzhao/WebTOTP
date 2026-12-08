# Design

## Context

See proposal.md for motivation and the delta specs for the behavior contract.

The work will be based on remote `main` at `8b0fbaf0364ddec7c16d90d6988fe62ce1646ac9` ("Refresh the README screenshot with sample accounts"). Its CI and Release runs both passed, and no PR is open. Branch: `feat/privacy-mask-secondary-password`.

Current state on `main`:
- **Dialogs.** `Modal` wraps Headless UI 2.2 `Dialog`. The panel (`max-w-md`) has no height limit. When it is taller than the viewport, the outer `fixed inset-0 overflow-y-auto` layer scrolls, and the title and close button scroll off with it. Headless UI already locks page scroll while a dialog is open.
- **Floating group.** `Dashboard` renders two `FloatingActionButton`s: `secondary` (48 px) and `primary` (56 px), with a 12 px gap, fixed at the bottom right. `index.css` sets `html { scroll-padding-bottom: 10rem }` so that controls receiving focus are not left under the group.
- **Cards.** `AccountCard` shows `item.accountName` and the code as two monospace spans. It copies through `copyCode` and announces `dashboard.copiedAccount`. `ConfirmDeleteModal` and the undo notice (`dashboard.deletedUndoable`) also name the account.
- **Settings.** `DashboardHeader` owns the settings `Modal` and its open state. `UserSettingsForm` has two Headless UI tabs. `User` has no secondary-password field.
- **Cross-tab sync.** Tabs share state through `localStorage` `storage` events (`AUTH_GENERATION_KEY`, `END_REASON_KEY` in `auth-events.ts`). Login 429 responses already have `Retry-After` parsing in `services/api/errors.ts`.
- **Server.** Login throttling is handled by `loginLimiter` (per address and per username, 5 failures, backoff from 30 s doubling to 15 min). It reserves a failure before comparing the password and resets on success. `users` gained `tokenVersion` through numbered migration 2. Error helpers exist for 403, 409, and 429, and CORS already allows `PUT` and `DELETE`. API error messages are English except three localized login messages.

## Goals / Non-Goals

**Goals:**
- Keep codes and account names off the screen until the user verifies a secondary password, with no change to the list or code endpoints.
- Make the secondary password manageable and recoverable with the sign-in password, and resistant to brute force from a hijacked session.
- Leave a dialog's layout and position unchanged when its content fits.

**Non-Goals:**
- Protection against someone who controls the signed-in browser. API responses, the in-memory store, and DevTools still expose codes and account names. Server-enforced masking was considered and rejected by the user because it would change the API contract and many existing requirements.
- Masking inside the add-account and edit dialogs. The user typed or unlocked those values. Masking does not close a dialog that is already open.
- Masking `aria-label` text. The project does not support screen readers, and those labels drive browser automation. Only visible text is masked.
- A configurable reveal duration. It is a fixed 5 minutes.
- Masking search results differently, or hiding the search match signal. Searching for a name still filters the list.
- Changing the sign-in password rules, or stopping a later sign-in password change from equalling the secondary password.

## Decisions

### D1. Storage: nullable column through migration 3
`applySecondaryPassword` runs `ALTER TABLE "users" ADD COLUMN "secondaryPassword" TEXT`, with no default (NULL), and touches nothing else. Unlike migration 2, it does not clear refresh tokens, so sessions survive the upgrade. `User` gains `SecondaryPasswordHash string` (empty when NULL), and `userColumns` and `scanUser` read it. New store methods: `SetSecondaryPassword(ctx, id, hash)` and `ClearSecondaryPassword(ctx, id)`, which both set `updatedAt`. The hash is `auth.HashPassword` (bcrypt cost 12).
- *Rollback:* v1.2.0 (Prisma) selects named columns, which is already shown by `tokenVersion`. The previous version of this system ignores the unknown recorded migration 3 and does not select the column. Both keep working.
- *Alternative:* a separate `user_secrets` table. Rejected: it needs a join, cascade rules, and another adoption path, for one value per user.

### D2. Routes and check order
A new file, `internal/httpapi/secondary_password_handlers.go`, adds these routes, all `protected`:

| Route | Order of checks |
|---|---|
| `PUT /api/users/secondary-password` | body and types → exactly one of `currentPassword` or `currentSecondaryPassword` → new equals confirm, ≥ 6 runes, ≤ 72 bytes → `currentSecondaryPassword` while none is set gives 400 → **reserve** (429) → compare the check password (403 and log) → reset the counter → only when verified with `currentPassword`: new equals it (string equality) gives 400 → hash and store → 200 `{message}` |
| `DELETE /api/users/secondary-password` | body `currentPassword` → reserve → compare (403) → reset → clear → 204 |
| `POST /api/users/secondary-password/verify` | body `secondaryPassword` → none set gives 409 → reserve → compare (403) → reset → 204 |

- *Why 403 and not 401:* the web client treats 401 as a possibly expired access token. It refreshes and retries once, which would send the wrong password twice and count two failures. 403 has no such handling and leaves the session alone.
- *Why the same-as-sign-in check comes last:* if it ran before the check password, a stolen session could tell from 400 versus 403 whether a guess is the sign-in password, without any throttling.
- *Why there is no same-as-sign-in check when verified with the secondary password:* someone holding the session and the secondary password could otherwise change the secondary password over and over, each success resetting the counter, and learn from 400 versus 200 whether a guess is the sign-in password. With `currentPassword` the caller already proved the sign-in password, so the equality check reveals nothing. The cost is that a user changing with the secondary password can choose the sign-in password on purpose; the form's helper text still advises against it.
- Messages are English, following `api-conventions`. The client localizes by status.
- `profileView` gains `hasSecondaryPassword`.

### D3. Per-user attempt limiter
A `secondaryLimiter` uses the same consecutive-failure logic as `loginLimiter`'s username table (threshold 5, backoff from 30 s doubling to 15 min), keyed by user id in its own `boundedMap`, separate from login throttling. `reserve` counts a failure before the bcrypt compare, so concurrent guesses cannot get past the threshold, and `recordSuccess` resets it. The shared record and backoff code is factored out of `limiter.go` instead of copied. Throttled and failed checks log `secondary password check failed` with `user_id`, `client_ip` (trusted-proxy rules), and `reason`.
- *Alternative:* adding a per-address table. Rejected: the caller is already authenticated, so the user is the right key.

### D4. Client privacy state
A new `stores/privacy.store.ts` (zustand) holds the set of shown binding ids (`revealed: ReadonlySet<string>`, replaced on every change so subscribers re-render), one 5-minute timer per shown card, and the verification window's end time with its own timer. It is in memory only, so a reload starts with every card masked and no window.
- `openWindow()` sets the window to end 5 minutes from now; `windowOpen()` reports whether it is still open.
- `reveal(id)` adds the card and starts or restarts that card's 5-minute `setTimeout`; when it fires, only that card is masked, without broadcasting.
- `hide(id)` clears that card's timer and removes it. It does not broadcast and does not end the window.
- `maskAll({ broadcast })` clears every card timer, the set, and the window. When `broadcast` is set, it writes a new value to `localStorage` key `privacyMaskGeneration`.
- `registerPrivacyEvents()` is installed next to `registerAuthEvents`. It calls `maskAll` without broadcasting on a `storage` event for that key, and with broadcasting on `visibilitychange` to hidden while any card is shown or the window is open, and on session end or user change, by subscribing to the auth store.
- A timer that fires late in a background tab is harmless, because hiding the page has already masked every card.
- Timers are also delayed while the computer sleeps, and the page may stay visible throughout. Each shown card therefore records its deadline, and `expireDue()` masks every card past its deadline and ends an expired window, without broadcasting. It runs when the page becomes visible, when the window regains focus, and once a second while any card is shown or the window is open.
- *Alternative:* `BroadcastChannel`. Rejected to keep one sync mechanism with the existing auth events.

Display helpers live in `utils/privacy.ts`: `MASKED_ACCOUNT = "******"`, `MASKED_CODE = ["***", "***"]`, and `displayAccount(name, revealed)`, where `revealed` is that card's state. Every visible account name and every notice that names an account renders through them at render time, not when the notice is created. That way a card masked while a notice is shown hides the name. `Dashboard` therefore stores these notices as `{ key, account, bindingId }` and translates them while rendering with that binding's state.

### D5. Secondary-password state in the auth store
`User` gains `hasSecondaryPassword`. `authService` gains `setSecondaryPassword`, `clearSecondaryPassword`, and `verifySecondaryPassword`. After a successful set, change, or clear, the store updates `user.hasSecondaryPassword` locally, calls `maskAll({ broadcast: true })`, and writes `localStorage` `secondaryPasswordGeneration`. Other tabs react to that key by calling `loadCurrentUser()`. Writing the flag locally, after a set, change, or clear or when verification answers 204 or 409, discards a profile reload still in flight and then starts a new one, so a stale reply cannot overwrite the flag and the flag still settles on the server's value. A reply that arrives after the session changed to another user does not write the flag, mask, or notify other tabs, and a verification reply in that case counts as failed, so it cannot show a card or open the window for the new user. `describeApiError` gains operations for the three calls: 400 is validation, 403 is a wrong field (distinguishing the sign-in password from the secondary password by the field sent), 409 is not set (verify only; a change with `currentSecondaryPassword` when none is set answers 400, so its 400 message does not mention the sign-in password), and 429 is throttled with the `Retry-After` seconds, reusing the existing parser.

### D6. Dialog orchestration in `Dashboard`
- The settings dialog's open state and selected tab move from `DashboardHeader` into `Dashboard` as `settings: { tab, returnTo } | null`. `DashboardHeader` only reports the menu choice. `UserSettingsForm` takes `defaultTab`.
- New dialogs: `RevealDialog` (verification) and `SecondaryPasswordRequiredDialog` (guidance). State: `reveal: { purpose: "show" | "edit", item, trigger } | null` and `guidance: { trigger } | null`. Both count in `dialogOpen`, so opening them commits a pending deletion, as the existing rule requires.
- **Card control:** `AccountCard` reports `onToggleReveal(item, trigger)`. On a shown card, call `hide(item.id)`. On a masked card: with the window open, call `reveal(item.id)` directly; otherwise open the guidance dialog if `!user.hasSecondaryPassword`, and `RevealDialog` with `purpose: "show"` if not. On success, `openWindow()` and `reveal(item.id)`, and focus returns to that card's control.
- **Edit while masked:** `editBinding` on a masked card calls `reveal(item.id)` and opens the editor directly while the window is open. Otherwise it opens the guidance dialog or `RevealDialog` with `purpose: "edit"`. On success, it calls `openWindow()` and `reveal(item.id)`, closes the dialog with focus return suppressed, and sets `editTarget` once the dialog has unmounted, so that the edit dialog's own focus handling takes over. On cancel, focus returns to the card's menu button.
- The floating group keeps its two buttons; there is no dashboard-wide show/hide control.
- **409 during verify:** close `RevealDialog` and open the guidance dialog with the same trigger.
- **Guidance action:** close the guidance dialog and open settings with `tab: "secondary"` and `returnTo: trigger`.

### D7. Dialog height
`Modal`'s panel becomes `flex max-h-[calc(100dvh-2rem)] flex-col`, matching the existing `p-4` outer margin, and its header is `shrink-0`. By default the children render in a body `min-h-0 flex-1 overflow-y-auto overscroll-contain`, with a 6 px inner padding offset by a negative margin so that field focus rings (`ring-2`) and button focus outlines (5 px with offset) are not clipped by the scroll container. The platform list uses the same horizontal offset. A new prop `scrollBody={false}` renders the children in a `min-h-0 flex flex-1 flex-col` body instead. `PlatformManager` uses it, keeping the "Add platform" button, the load error, and the loading line `shrink-0`, with the `<ul>` as the only `overflow-y-auto overscroll-contain` region. A dialog that fits gets no scrollbar and keeps its centered position. The outer `overflow-y-auto` layer stays as a fallback for very short landscape viewports.

### D8. UI specification (ui-ux-pro-max assessment)
- **Masked text.** The masked code uses the same two-span monospace layout (`text-3xl`, `tabular-nums`, `tracking-wider`, `ml-[0.35em]` between groups) with `***` in each span, so switching causes no layout shift. While masked, its color is neutral (`text-gray-600` / `dark:text-gray-300` on the `gray-50` / `gray-900` box, about 7:1 and 12:1) instead of primary. Together with the card control's icon, this marks the masked state without relying on color alone. The masked account name keeps the account-name style. The countdown and bar are unchanged. The cursor stays a pointer when a valid code can be copied.
- **Card control.** The card header's right side becomes a `-mr-2 -mt-2 flex shrink-0 gap-2` group holding the show/hide control and then the actions menu button, both `icon-button` (44 × 44 px) and 8 px apart. At 375 px the card content is about 303 px wide, which leaves about 155 px for the platform and account name beside the 40 px avatar; at 1280 px with three columns about 180 px. Names keep `break-words` wrapping and are not truncated. While masked the control shows `EyeIcon` in the plain `icon-button` style (gray-600 on white, about 7.5:1). While shown it shows `EyeSlashIcon` with `bg-primary-50 text-primary-700 ring-1 ring-inset ring-primary-600`, and `dark:bg-primary-950 dark:text-primary-200 dark:ring-primary-400` (icon about 6:1 and 10:1, ring about 5:1 and 7:1). The icon shape, the surface, and the code color change together, so the state does not rely on color alone. The floating group, its spacing, and `html { scroll-padding-bottom: 10rem }` stay as they are.
- **Tooltips.** The hover and focus tooltip of `FloatingActionButton` (Escape dismisses it without moving focus) moves into a shared component that both the floating buttons and the card control use; on the card it opens to the left of the control. Text: en "Show code and account" / "Hide code and account"; zh-CN "显示验证码和账户" / "隐藏验证码和账户"; zh-TW "顯示驗證碼和帳戶" / "隱藏驗證碼和帳戶". The control keeps an `aria-label` naming the account, like the card's other buttons.
- **Verification dialog.** Title: "Verify secondary password" / "验证二级密码" / "驗證二級密碼". It has a one-line hint ("For the next 5 minutes, you can show any card without verifying again." / "接下来 5 分钟内显示其他卡片无需再次验证。" / "接下來 5 分鐘內顯示其他卡片無需再次驗證。"), then the label "Secondary password" and a field with `VisibilityToggle`. The field uses `autoComplete="off"`, so the browser does not fill in the sign-in password, and paste is allowed. The footer follows the existing dialogs: Cancel (`btn-secondary`) and Verify (`btn-primary`), and Enter submits. A wrong password shows `field-error` with `aria-invalid`, clears the field, and keeps focus in it. A throttled attempt shows an `error-message` with the remaining seconds counting down, and Verify is disabled until the wait ends. A network or server error shows an `error-message`, and Verify retries.
- **Guidance dialog.** Title: "Set a secondary password first". The body says that codes and account names are shown only after verifying a secondary password, which can be set in User settings. Actions: Cancel, and "Go to settings" (`btn-primary`). That action receives initial focus under the existing rule for dialogs without inputs.
- **Settings section.** A third tab, "Secondary password" / "二级密码" / "二級密碼".
  - At the top is a status row in the style of the current-username box: "Status: Set" with a `CheckCircleIcon` in `text-success-700 dark:text-success-300`, or "Status: Not set" in gray text. The text carries the meaning, not the color.
  - *Not set:* fields for the sign-in password, a new secondary password, and its confirmation, with the helper text "At least 6 characters; must differ from your sign-in password." The submit button is "Set secondary password".
  - *Set:* a `fieldset` with the legend "Verify with" and two native radio inputs styled as a two-segment control (each at least 44 px tall): "Current secondary password" (default) and "Sign-in password (if you forgot it)". Native radios give arrow-key movement without custom code. Then the matching check field, the new value, and the confirmation. The submit button is "Change secondary password".
  - *Clear,* below a divider: the text "Remove secondary password" with a consequence line ("Codes and account names will stay masked until you set a new one."), and a `btn-secondary` with danger text, following the platform delete button. Activating it reveals an inline confirmation area with a sign-in password field, a `btn-danger` "Remove", and Cancel. Focus moves to that field. Asking for the password is the confirmation, so no nested dialog is used.
  - *Tabs:* the three English labels need about 429 px on one line, but the dialog body is at most 400 px wide (and about 300 px at 375 px). At every width, tabs are `flex-1 text-center leading-tight min-h-11` without `whitespace-nowrap`, which allows two-line labels. The existing tab labels and the arrow-key scenario are unchanged.
- **Automatic masking feedback.** No toast. A toast would replace, and therefore commit, a pending undoable deletion. The change on the card and its control is immediate and visible, and when the page is hidden nobody sees a toast anyway.
- **Keyboard and contrast checks for acceptance:**
  - Within a card, tab order is show/hide control, actions menu, copy; the floating group's order (refresh, add, search) is unchanged.
  - Escape dismisses tooltips.
  - Initial focus: the field in the verification dialog, "Go to settings" in the guidance dialog, and the first field of the section when settings opens on it.
  - Focus returns to the card's control after verification or cancel, and to the card menu button after a cancelled edit verification.
  - Radio arrows work.
  - A focused control inside a scrolled dialog is fully visible.
  - Focus rings are not clipped by the scroll container.
  - Both themes meet 4.5:1 for text and 3:1 for icons, borders, and focus.

### D9. Tests
- **Go:**
  - Migration 3 on a fresh database, on a previous-version database (column NULL, refresh tokens kept), and run twice.
  - The set and clear store methods.
  - Handler tests for every `user-account` scenario, including the order guarantees (a wrong check password with a value equal to the sign-in password gives 403; validation failures do not count toward throttling).
  - Limiter backoff and reset, and that login is unaffected.
  - The log entry contains no submitted value.
  - The profile field.
  - `contract_test.go` accepts the new `hasSecondaryPassword` key in recorded 200 profile bodies as a documented deviation.
- **Web (`web/test/*.test.cjs`):**
  - Privacy store: per-card reveal and timers with fake timers, hiding one card, the verification window opening and ending, `maskAll` on the visibility event, the storage event, and session end, and no broadcast when receiving or when one card hides or expires.
  - `displayAccount`.
  - `describeApiError` for the new operations.
  - Client validation of the secondary-password form (length in runes and bytes, confirmation, equal to the sign-in password).
  - Locale keys present in all three files.
  - The cross-tab tests in `tabs.test.cjs` gain the mask broadcast and the `secondaryPasswordGeneration` reload.

## Risks / Trade-offs

- [Masking is client-side only] → This is stated in the proposal and the non-goals. The server still guards changes to the secondary password with throttling and 403 responses, so a brief takeover of an unlocked screen cannot silently replace it without the sign-in password or the current secondary password.
- [The edit dialog opening right after the verification dialog could fight over focus] → Suppress the verification dialog's focus return on success, and open the editor after it unmounts (D6). Covered by a browser check.
- [A third floating button would cover the last card's actions menu button (about 38% at 375 px and 1280 px), which the existing "Last card stays operable" scenario forbids, and the group may not reserve bottom space] → The control moved onto each card, and the floating group stays at two buttons.
- [The extra 44 px control makes the card header tighter at 375 px] → Names wrap instead of truncating; checked with long platform and account names.
- [The verification window lets someone at an unlocked screen show other cards for up to 5 minutes without the password] → Accepted by the user for convenience. Hiding the page, signing out, or changing the secondary password ends it, and every card still masks itself 5 minutes after it was shown.
- [Nested scroll regions could clip focus rings or trap wheel scrolling] → Inner padding offset (D7) and `overscroll-contain`. Checked in both themes.
- [`autoComplete="off"` is sometimes ignored, and the browser may offer the sign-in password] → Accepted. The server rejects a wrong value with 403, and the user can type over it.
- [A per-user limiter lets an attacker lock the owner out of revealing for up to 15 minutes] → Only someone already holding the session can do that. Login and copying while masked keep working.
- [The contract test fails on the new profile key] → Record it as an intentional deviation in the same change.

## Migration Plan

- Deploy as usual. Migration 3 runs at startup inside the existing `Prepare` transaction. No user action is needed, and sessions stay valid.
- Rollback: switching to the previous image or to v1.2.0 keeps working. The unused column stays, and secondary passwords are ignored. Moving forward again reuses the stored hashes.
- Release: merging the `feat/` PR computes a minor bump from the latest remote stable tag. That needs separate release authorization, following CLAUDE.md.
