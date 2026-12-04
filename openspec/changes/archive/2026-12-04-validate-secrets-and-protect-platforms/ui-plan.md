# UI plan

Produced with the `ui-ux-pro-max` skill (task 1.1). Guidelines applied: error placement below the field with `aria-describedby`, inline validation, password visibility toggle, confirmation before destructive actions, errors announced with `role="alert"`, and the WCAG 2.2 contrast and keyboard checks of the existing form styles.

## Secret field (add-account dialog)

- **Input type**: always `type="text"`, so Chrome and Safari do not classify it as a credential. Attributes: `name="totp-secret"`, `autoComplete="off"`, `spellCheck={false}`, `autoCapitalize="off"`, `autoCorrect="off"`, `data-1p-ignore`, `data-lpignore="true"`, `data-form-type="other"`. The value stays exactly as typed; normalization happens only for validation and submission.
- **Masking**: keep the existing Show/Hide toggle (`aria-pressed`, same position and 44 px target). Hidden state masks with CSS `-webkit-text-security: disc` (supported by Chrome, Safari, and current Firefox); where unsupported, the secret stays visible, which is acceptable because it is the user's own screen and is never saved as a password. Shown state uses a monospace font so `0`/`O` and `1`/`I` are distinguishable. Masking resets to hidden when the dialog closes, as now.
- **Hint** (`secret-hint`, always visible): states the accepted form, "Base32 letters A–Z and digits 2–7; spaces and hyphens are removed automatically", with the existing example.
- **Inline messages** (`secret-error`, below the hint, `field-error` style, referenced by `aria-describedby`, `aria-invalid` on the input):
  - `otpauth://` URI → `validation.secret.uri`, shown as soon as the value is entered or pasted, asking for the secret instead of the link.
  - Character outside Base32 → `validation.secret.alphabet`, shown while typing.
  - Longer than 256 characters → `validation.secret.tooLong`, shown while typing.
  - Shorter than 16 characters → `validation.secret.tooShort`, shown only after the field loses focus or on submit, so the user is not interrupted while still typing.
  - Empty → existing `validation.required`, on submit only.
- **Announcements**: messages that appear while typing are not `role="alert"` (that would interrupt on every keystroke); the field's `aria-describedby` exposes them, and on submit the existing `FormErrors` summary lists the secret error as for other fields.
- **Submit**: an invalid secret blocks the request; the submitted value is the normalized secret. Server 400 messages still appear in the dialog's existing `formError` block.

## Platform delete dialog

- **Before confirmation**: the body text (`platforms.deletePlatformConfirm`) states that only a platform no account uses can be deleted and that deletion cannot be undone. Same muted text style as now (gray-600 / dark gray-300, both above 4.5:1 on the dialog surface).
- **Refused with 409**: the dialog stays open and shows `platforms.inUse` ("This platform is still used by accounts. Delete those accounts first.") in the existing `error-message` block with `role="alert"`. Focus stays where it was; Cancel and Delete remain available, and Escape closes the dialog as before. The platform stays in the store and in every list; no list reload is needed.
- **Other failures**: unchanged, `errors.deletePlatformFailed`.
- **Success**: unchanged, dialog closes and "Deleted" is announced.
- The account delete path of the shared dialog is unchanged.

## Checks in task 5.2

Keyboard only, light and dark themes, 375 px and desktop widths: hint and messages wrap without horizontal scroll, the toggle keeps a 44 px target, the in-use message is visible without scrolling the dialog at 375 px.
