# Design

## Context

Base: `main` at `0df2ae98d203b4ecb46f0d8bfa3261e8f08f061d` (v2.1.0, CI and Release passed). See proposal.md for the motivation.

Today the server returns `accountName` from the list, create, and update handlers through `newBindingView` (`internal/httpapi/respond.go`) and `token` from `batchCodes` and `singleCode` (`internal/httpapi/bindings_handlers.go`). The dashboard stores both in `user-platforms.store.ts` and only masks them at render time (`utils/privacy.ts`). The verification window is a client timestamp in `privacy.store.ts`; `POST /api/users/secondary-password/verify` answers 204 and the server has no notion of the window.

Access tokens are HS256 JWTs (`internal/auth/token.go`, claims `sub`, `username`, `typ`, `jti`, `sv`, `iat`, `exp`). `authenticate` re-reads the user on every request and requires `sv == users.tokenVersion`. Signing out (`RevokeRefreshToken`) and changing the sign-in password (`ChangePassword`) increment `tokenVersion`. There is no session table. `accountName` is a plain column, so server-side search keeps working.

## Goals / Non-Goals

**Goals:**
- No API response carries an account name or code unless the user showed or copied that card after verifying.
- The 5-minute window and each card's 5-minute limit are enforced by the server, not only by the client.
- Keep the dashboard's per-card behavior, focus rules, and cross-tab masking from v2.1.0.

**Non-Goals:**
- HTTPS or any transport protection; see Risks.
- Encrypting the account name column or changing how secrets are stored.
- Hiding platform names, binding ids, or the number of bindings.
- Screen-reader work; button names change only because the account name is no longer available.

## Decisions

### D1. Grants are signed tokens, not server state
A reveal grant is an HS256 JWT signed with the access-token secret, with `typ: "reveal"`, `sub`, `sv` (the user's `tokenVersion`), `sp`, `iat`, and `exp` 5 minutes after issue. `sp` is the base64url SHA-256 of the stored secondary-password hash, so setting, changing, or clearing the secondary password invalidates every earlier grant, and `sv` does the same for sign-out and password changes. A card grant has `typ: "card"`, the same claims, and `bid`, the binding id. `internal/auth` gains `IssueReveal`, `IssueCard`, and one verify function that checks signature, type, and `exp` against the server clock; the handler then compares `sub`, `sv`, `sp`, and `bid` with the request.
- *Alternative:* an in-memory grant table. Rejected: the server already authorizes through signed tokens and a user row read, a table adds state that is lost on restart and needs its own expiry sweep, and revocation by `sv` and `sp` already covers the required cases.
- *Alternative:* binding grants to the access token's `jti`. Rejected: access tokens refresh every few minutes, which would end the window early, and the grant already lives only in one tab's memory.
- Grants are not refreshed and not stored in `localStorage`. A grant presented by another user's access token fails the `sub` check.

### D2. The reveal route
`POST /api/user-platforms/{id}/reveal` is protected. Order: parse the body strictly (`grant` string, `purpose` `show` or `copy`, no other fields, else 400) → no secondary password gives 409 → verify the grant, any failure gives 403 with the fixed message `Reveal grant is not valid` → `ownedBinding`, where unknown and foreign both give 404 so that 403 always means a bad grant → decrypt (500 on failure, logged like batch) → compute the code with `codeInstant()` → log `binding revealed` at info with `user_id`, `binding_id`, `purpose`, `client_ip` → respond. Only `purpose: "show"` with a reveal grant adds `cardGrant` and `cardGrantExpiresAt`. Grant failures do not touch `secondaryLimiter`: grants are not guessable secrets, and counting them would let a stale tab lock the user out.

### D3. Narrowed responses
`bindingView` loses `accountName`; batch items become `{id}`; the `singleCode` route is deleted, so `/api/user-platforms/{id}/otp` falls through to `routeNotFound` (404). Verify answers 200 with `revealGrant` and `revealGrantExpiresAt`. In `contract_test.go`, `accountName` and batch `token` move to the removed-key declarations, the recorded single-code and verify-free interactions get `expectedDiffs` (404), and the hard-coded binding bodies drop `accountName`.

### D4. Client state
`privacy.store.ts` keeps `revealed` and adds:
- `grant: { value, expiresAt } | null`, replacing `windowEndsAt`. `expiresAt` is local `Date.now()` at receipt plus 5 minutes minus 5 seconds, so the client ends the window before the server does. `windowOpen()` checks it. `expireDue`, `maskAll`, and the timers clear it as they cleared the window.
- `plain: Map<id, { accountName, token, expiresAt, cardGrant, cardDeadline }>` for shown cards only. `hide`, a card's own expiry, `maskAll`, and session end delete entries with the card. A card's deadline is `cardGrantExpiresAt` mapped to the local clock, replacing the fixed 5-minute timer start.

A new `stores/reveal-actions.ts` orchestrates the network side so the store stays synchronous:
- `showCard(id)`: reveal with the grant and purpose `show`, then store `plain` and mark the card shown.
- `copyCard(id)`: reveal with purpose `copy` and return the code without storing it.
- `refreshShown(ids)`: reveal with each card's `cardGrant` when its step has ended.

For a user action, a 403 clears the grant (the window ends) and reports `needsVerification`. For a refresh, a 403 masks only that card and leaves the window open. A 409 sets `hasSecondaryPassword` to false through the existing local flag write and reports `notSet`. Other failures report `failed`. Results that arrive after `maskAll` or a session change are dropped by a generation counter, as the auth store does with `profileRequest`.

`user-platforms.store.ts` drops `accountName` from `UserPlatform` and `token` from `OTPEntry`. Batch refresh keeps running for countdowns and unavailable states. `useOtpTicker` also calls `refreshShown` for shown cards whose code step ended.

### D5. Dashboard flow
`revealGate(hasSecondaryPassword, windowOpen)` now checks the flag first. `false` gives `guide` even with a window open, a window gives `proceed`, and otherwise the result is `verify`. `Dashboard`'s reveal request carries `purpose: "show" | "edit" | "copy"`, and `RevealDialog` closes with `verified`. While a verification dialog is open, a later `needsVerification` result does not replace it. The auth store's verify action stores the grant from a 200 in the privacy store. `Dashboard.closeReveal` then runs `showCard`, `showCard` followed by the editor, or `copyCard` followed by the clipboard write. Focus returns to the card's control, menu button, or copy button respectively, as today. A `needsVerification` result inside the window opens the dialog for the same purpose.

### D6. Copying
`AccountCard` routes both the copy button and the code click through one `requestCopy`.
- **Shown card:** it copies from `plain` as today.
- **Masked card:** it asks `Dashboard`, which gates like showing.
  - Before the fetch completes, the button gets `aria-disabled="true"` and `aria-busy`, ignores activation, and looks disabled. Native `disabled` is not used, so keyboard focus stays on the button, as with `FloatingActionButton`. A click on the code is ignored too. A spinner (`motion-safe:animate-spin`, same size as the icon) replaces the icon only after 300 ms.
  - To keep the user activation across the request, `copy-code.ts` gains `copyCodeAsync(promise)`. It uses `navigator.clipboard.write([new ClipboardItem({ "text/plain": blobPromise })])` when `ClipboardItem` exists and the context is secure. Otherwise it awaits the code and calls the existing `copyCode` (Clipboard API, then the selection fallback).
  - A fetch failure shows `dashboard.codeUnavailable`. A clipboard failure while masked shows `dashboard.copyFailedMasked`. A shown card keeps `dashboard.copyFailed`.

### D7. Editing and notices
Edit opens only on a shown card, so `EditBindingModal` prefills from `plain`. `updateUserPlatform` merges the server response, which has no `accountName`, into the list item. It also updates `plain` with the submitted name when the card is still shown.

Notices store `{ key, bindingId, account? }`, where `account` is captured only when the card is shown. `noticeText` renders it only while that binding is still shown and otherwise uses `******` or the masked key. Delete confirmation reads `plain`.

### D8. Text
Keys that named the account (`privacy.showCardFor`, `privacy.hideCardFor`, `dashboard.accountActions`, `dashboard.copyAccount`) rename their parameter to `{{name}}`. The value is the account name for a shown card and the platform name for a masked one, with no numbering. The masked code drops its `aria-label`.

New or changed strings:

| Key | en | zh-CN | zh-TW |
|---|---|---|---|
| `dashboard.codeUnavailable` (new) | "Couldn't get the code. Try again." | "未能获取验证码，请重试。" | "無法取得驗證碼，請重試。" |
| `dashboard.copyFailedMasked` (new) | "Copy failed. Show the card to copy the code by hand." | "复制失败，请显示卡片后手动复制验证码。" | "複製失敗，請顯示卡片後手動複製驗證碼。" |
| `privacy.verifyHint` | "For the next 5 minutes, you can show or copy any card without verifying again." | "接下来 5 分钟内显示或复制其他卡片无需再次验证。" | "接下來 5 分鐘內顯示或複製其他卡片無需再次驗證。" |
| `privacy.requiredBody` | "Verify a secondary password to show or copy codes and to show account names. You can set one in User Settings." | "验证二级密码后才能查看或复制验证码，以及查看账户名称。你可以在用户设置中设置二级密码。" | "驗證二級密碼後才能查看或複製驗證碼，以及查看帳戶名稱。你可以在使用者設定中設定二級密碼。" |

## Risks / Trade-offs

- **[Risk]** Without HTTPS, a shown or copied card's plain text, the typed secondary password, and the grant can be captured in transit. **Mitigation:** this change limits what is sent to cards the user chooses; HTTPS is stated as out of scope in the PR and README.
- **[Risk]** A captured grant can be replayed for up to 5 minutes, or a card grant for its card's remaining time. **Mitigation:** it still needs a valid access token for the same user, and it stops at sign-out, sign-in password change, and any secondary-password change.
- **[Risk]** Some browsers refuse a clipboard write after an awaited request. **Mitigation:** the `ClipboardItem` promise keeps the activation where supported; otherwise the failure notice tells the user to show the card and copy by hand.
- **[Risk]** Third-party API clients break. **Mitigation:** `BREAKING (API):` PR title, release v3.0.0, and the removed fields and routes listed in the release notes.
- **[Trade-off]** Server-side search can confirm whether an account name exists by searching for it. This requires a signed-in session; the user chose to keep account-name search.
- **[Trade-off]** Each shown card makes one reveal request per 30-second step. This is bounded by the number of shown cards.

## Migration Plan

No schema change. Deploying v3.0.0 over v2.1.0 needs no data step. Rolling back to v2.1.0 works on the same database. Browsers that still run the v2.1.0 bundle against a v3.0.0 server show no codes until reloaded, because batch items no longer carry tokens.
