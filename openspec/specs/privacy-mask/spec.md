# privacy-mask Specification

## Purpose

Keeps one-time codes and account names off the dashboard screen by default, shows a card's code and account name only after the user's secondary password is verified, returns cards to the masked view on their own, and lets the user manage the secondary password in the settings dialog.

## Requirements

### Requirement: Codes and account names are masked by default
After sign-in and on every page load, the dashboard SHALL show each card's code as `*** ***` and its account name as `******`, whatever the name's length. Platform names, avatars, the countdown text, and the countdown bar SHALL stay as they are. Which cards are shown and whether a verification window is open SHALL NOT be stored in the browser, so a reload or a new tab starts with every card masked and no verification window.

#### Scenario: After signing in
- **WHEN** a user with the binding `GitHub / alice@example.com` signs in
- **THEN** its card shows `GitHub`, `******`, `*** ***`, and the countdown, and the page text contains neither `alice@example.com` nor the current code

#### Scenario: Reload while shown
- **WHEN** the user has shown a card and reloads the page
- **THEN** every card is masked, and showing a card asks for the secondary password again

#### Scenario: Card without a valid code
- **WHEN** a masked card's code is expired, being updated, or undecryptable
- **THEN** it shows the same placeholder and messages as a shown card in that state

### Requirement: Each card has its own show/hide control
Each account card SHALL have an icon-only show/hide control immediately left of its actions menu button. It SHALL act only on that card's code and account name. It SHALL show an eye icon while the card is masked and a crossed-eye icon with a distinct shown-state style while the card is shown.

#### Scenario: Control reflects the card's state
- **WHEN** a card is masked, and then that card is shown
- **THEN** its control shows an eye icon while masked and a crossed-eye icon while shown, and the other cards' controls are unchanged

### Requirement: Card show/hide control tooltip, size, and keyboard order
The card show/hide control SHALL show a visible text tooltip on pointer hover and on keyboard focus that names what activating it does for that card, in the current interface language. The tooltip SHALL be dismissible with Escape without moving focus. The control SHALL be at least 44 by 44 CSS pixels and at least 8 CSS pixels from the actions menu button. In keyboard order within a card, the control SHALL come before the actions menu button, which comes before the copy button.

#### Scenario: Tooltip follows state and language
- **WHEN** the interface language is English and the user hovers over a masked card's control, then shows the card and hovers again
- **THEN** the tooltip first reads "Show code and account" and then "Hide code and account", and in Simplified and Traditional Chinese it reads "显示验证码和账户" / "隐藏验证码和账户" and "顯示驗證碼和帳戶" / "隱藏驗證碼和帳戶"

#### Scenario: Keyboard order and touch targets
- **WHEN** a keyboard user tabs through a card on a 375-pixel-wide viewport
- **THEN** focus reaches the show/hide control, then the actions menu button, then the copy button, and the control and the menu button each measure at least 44 by 44 CSS pixels without overlapping

#### Scenario: Long platform name
- **WHEN** a card's platform name is longer than the space left beside the avatar and the two controls on a 375-pixel-wide viewport
- **THEN** the name wraps onto further lines, is not cut off, and does not overlap the controls

### Requirement: Account names stay masked outside the cards
Every other dashboard text that names an account SHALL show `******` in place of the account name while that account's card is masked, including the deletion notice with "Undo" and the delete confirmation. The copy notice SHALL NOT name the account while its card is masked. The text SHALL follow the card's current state while it is displayed.

#### Scenario: Delete confirmation
- **WHEN** the card `GitHub / alice` is masked and the user opens its delete confirmation
- **THEN** the dialog names the binding as `GitHub · ******`

#### Scenario: Deletion notice
- **WHEN** the card is masked and the user confirms deleting the binding
- **THEN** the toast names the account as `******` and still offers "Undo"

#### Scenario: Card masked while a notice is shown
- **WHEN** a notice names a shown card's account and that card becomes masked
- **THEN** the notice shows `******` in place of the name

### Requirement: Codes can be copied while masked
While a card is masked, its copy button and a click on its masked code SHALL copy the real six-digit code under the same conditions as when the code is shown, and SHALL show the copy confirmation and a copy notice that does not name the account. A manual text selection of a masked code SHALL NOT yield its digits.

#### Scenario: Copy with the button
- **WHEN** a card is masked and the user activates its copy button while its code is valid
- **THEN** the clipboard contains the six digits, the button shows the check mark, and the notice does not contain the account name

#### Scenario: Selecting the masked code
- **WHEN** the user drags across a masked code and copies the selection
- **THEN** the copied text contains no digits of the code

### Requirement: Showing a card requires the secondary password
When a secondary password is set and no verification window is open, activating a masked card's control SHALL open a verification dialog with one password field. Only after the server confirms the password SHALL that card show plain text, the dialog close, and focus return to the control. Every other card SHALL stay masked. A wrong password, a throttled attempt, or a failed request SHALL keep the card masked and show the reason in the dialog.

#### Scenario: Correct secondary password
- **WHEN** the user activates the control of the masked card `GitHub / alice`, enters the correct secondary password, and submits
- **THEN** the dialog closes, that card shows its account name and code, every other card stays masked, and focus is on that card's control

#### Scenario: Wrong secondary password
- **WHEN** the user submits a wrong secondary password
- **THEN** the dialog stays open with an error for the field, the card stays masked, and the user stays signed in

#### Scenario: Too many attempts
- **WHEN** the server answers a verification with 429
- **THEN** the dialog says that there were too many attempts and when the user can try again, and the card stays masked

#### Scenario: Cancel
- **WHEN** the user closes the verification dialog without submitting
- **THEN** the card stays masked and focus returns to its control

### Requirement: Verification opens a five-minute window
A successful verification SHALL open a verification window that ends 5 minutes later. While the window is open, activating a masked card's control SHALL show that card at once, without a dialog or a request. After the window ends, showing a masked card SHALL ask for the secondary password again.

#### Scenario: Another card within the window
- **WHEN** within 5 minutes of a successful verification the user activates the control of another masked card
- **THEN** that card shows its account name and code at once, and no dialog opens and no request is sent

#### Scenario: Window has ended
- **WHEN** more than 5 minutes after the last successful verification the user activates a masked card's control
- **THEN** the verification dialog opens again

### Requirement: Hiding a card needs no password
Activating the control of a shown card SHALL mask that card immediately without a dialog or a request. It SHALL NOT mask other cards and SHALL NOT end the verification window.

#### Scenario: Hide one card
- **WHEN** two cards are shown and the user activates the control of one of them
- **THEN** that card shows `******` and `*** ***` at once, the other card stays shown, and no request is sent

#### Scenario: Show again within the window
- **WHEN** the user hides a card and activates its control again within the verification window
- **THEN** the card is shown without a dialog

### Requirement: No secondary password leads to settings
When the user has no secondary password, activating a masked card's control, or choosing "Edit binding" on a masked card, SHALL open a dialog that explains that a secondary password must be set first and offers an action that opens the settings dialog on its secondary-password section. The card SHALL stay masked. When the server reports during verification that no secondary password is set, the app SHALL show the same explanation.

#### Scenario: Card control without a secondary password
- **WHEN** a user without a secondary password activates a masked card's control
- **THEN** the explanation dialog opens, and its action opens the settings dialog with the "Secondary password" section selected

#### Scenario: Cleared in another tab
- **WHEN** the secondary password was cleared in another tab and the user submits the verification dialog
- **THEN** the dialog shows the explanation with the action to open settings, and the card stays masked

### Requirement: Plain text ends on its own
Each shown card SHALL return to masked 5 minutes after it was shown. Every shown card SHALL return to masked at once, and the verification window SHALL end, when the page becomes hidden, when the session ends or the user signs out or another user's session is adopted, and when the secondary password is set, changed, or cleared. Masking SHALL NOT close an open dialog.

#### Scenario: Each card's own time limit
- **WHEN** the user shows card A, shows card B 3 minutes later, and keeps the page visible
- **THEN** card A is masked 5 minutes after it was shown while card B is still shown, and card B is masked 5 minutes after it was shown

#### Scenario: Page hidden
- **WHEN** cards are shown and the user switches to another browser tab or minimizes the window
- **THEN** every card is masked when the user returns, and showing a card asks for the secondary password again

#### Scenario: Sign-out
- **WHEN** cards are shown and the user signs out and signs in again
- **THEN** every card is masked

### Requirement: Masking every card applies to every open tab
When every card is masked in one tab because the page became hidden, the session ended or changed user, or the secondary password changed, every other open tab of the same origin SHALL mask every card and end its verification window within one second. Hiding one card or one card's time limit SHALL affect only the tab where it happened. Showing a card in one tab SHALL NOT show it in any other tab.

#### Scenario: Page hidden in one tab
- **WHEN** two tabs each show a card and the first tab becomes hidden
- **THEN** the second tab masks every card within one second

#### Scenario: Hide one card in one tab
- **WHEN** two tabs show the same card and the user hides it in the first tab
- **THEN** the card stays shown in the second tab

#### Scenario: Show in one tab
- **WHEN** two tabs are masked and the user shows a card in one
- **THEN** every card in the other tab stays masked

### Requirement: Editing a masked card asks first
Choosing "Edit binding" on a masked card SHALL ask for the secondary password as showing the card does, unless the verification window is open. Once allowed, it SHALL show that card and open the edit dialog for it. Cancelling the verification SHALL leave the card masked, open no edit dialog, and return focus to the card's actions menu button. On a shown card, "Edit binding" SHALL open the edit dialog directly.

#### Scenario: Edit a masked card
- **WHEN** no verification window is open, the user chooses "Edit binding" on the masked card `GitHub / alice`, and enters the correct secondary password
- **THEN** that card shows plain text and the edit dialog opens with `alice` in the account name field

#### Scenario: Edit within the window
- **WHEN** the verification window is open and the user chooses "Edit binding" on a masked card
- **THEN** that card shows plain text and the edit dialog opens without a verification dialog

#### Scenario: Edit cancelled at verification
- **WHEN** the user cancels the verification dialog opened by "Edit binding"
- **THEN** no edit dialog opens, the card stays masked, and focus is on that card's actions menu button

### Requirement: Search works on masked names
The account search SHALL match account names and platform names whether cards are masked or shown, and each listed card SHALL keep its own masked or shown state.

#### Scenario: Search while masked
- **WHEN** every card is masked and the user searches for `alice`
- **THEN** the binding `GitHub / alice` is listed with its account name shown as `******`

### Requirement: Secondary password section in settings
The settings dialog SHALL have a third section, "Secondary password", that says whether one is set. Without one, it SHALL offer a form with the sign-in password, a new secondary password, and its confirmation. With one, it SHALL offer a change form that verifies with either the current secondary password or the sign-in password, chosen by the user, and a separate action to clear it that asks for the sign-in password.

#### Scenario: First setup
- **WHEN** a user without a secondary password opens the section, enters the sign-in password and a matching new secondary password, and submits
- **THEN** a success message appears, the section says a secondary password is set, and a masked card's control afterwards opens the verification dialog

#### Scenario: Forgotten secondary password
- **WHEN** a user with a secondary password chooses to verify with the sign-in password, enters it and a matching new secondary password, and submits
- **THEN** the new secondary password is saved and the old one no longer verifies

#### Scenario: Clear
- **WHEN** a user with a secondary password clears it with the correct sign-in password
- **THEN** the section says no secondary password is set, and a masked card's control afterwards opens the explanation dialog

#### Scenario: Wrong verification password
- **WHEN** the user submits the section with a wrong sign-in or current secondary password
- **THEN** the form shows an error for that field and the user stays signed in

### Requirement: Secondary password form validation
Before submitting, the section SHALL require each field, a new secondary password of at least 6 characters and at most 72 bytes in UTF-8, and a confirmation equal to it. When the form verifies with the sign-in password, it SHALL reject a new secondary password equal to that password before submitting. Server rejections SHALL be shown as localized messages next to the form.

#### Scenario: Too short
- **WHEN** the user enters `abc12` as the new secondary password
- **THEN** no request is sent and the field shows that at least 6 characters are required

#### Scenario: Same as the sign-in password
- **WHEN** the user verifies with the sign-in password `Secret123!` and enters `Secret123!` as the new secondary password
- **THEN** no request is sent and the form says the secondary password must differ from the sign-in password

### Requirement: Secondary password state is shared between tabs
After the secondary password is set, changed, or cleared in one tab, every other open tab SHALL use the new state for the card controls and the settings section without a reload.

#### Scenario: Set in another tab
- **WHEN** a user without a secondary password sets one in one tab and then activates a masked card's control in a second tab
- **THEN** the second tab opens the verification dialog, not the explanation
