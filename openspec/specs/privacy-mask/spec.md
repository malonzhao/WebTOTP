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
While a card is masked, its copy button and a click on its masked code SHALL copy the real six-digit code under the same conditions as when the code is shown, but only within the verification window or after the secondary password is verified for this copy, as showing a card asks. The card SHALL stay masked, and the copy notice SHALL NOT name the account. A manual text selection of a masked code SHALL NOT yield its digits.

#### Scenario: Copy with the button
- **WHEN** the verification window is open, a card is masked, and the user activates its copy button while its code is valid
- **THEN** the clipboard contains the six digits, the button shows the check mark, the card stays masked, and the notice does not contain the account name

#### Scenario: Copy outside the window
- **WHEN** no verification window is open and the user activates a masked card's copy button
- **THEN** the verification dialog opens, and after the correct secondary password the clipboard contains the six digits, the card stays masked, and focus is on that card's copy button

#### Scenario: Copy cancelled at verification
- **WHEN** the user cancels the verification dialog opened by a copy
- **THEN** nothing is copied, the card stays masked, and focus is on that card's copy button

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
A successful verification SHALL open a verification window that ends 5 minutes later, as long as the server accepts the reveal grant it returned. While the window is open, showing or copying a masked card SHALL fetch that card's plain text without a dialog. After the window ends, or when the server rejects the grant, showing or copying a masked card SHALL ask for the secondary password again.

#### Scenario: Another card within the window
- **WHEN** within 5 minutes of a successful verification the user activates the control of another masked card
- **THEN** that card shows its account name and code without a dialog

#### Scenario: Window has ended
- **WHEN** more than 5 minutes after the last successful verification the user activates a masked card's control
- **THEN** the verification dialog opens again

#### Scenario: Grant rejected by the server
- **WHEN** the window is open but the server rejects its grant, for example because the secondary password was changed elsewhere
- **THEN** the card stays masked, the window ends, and the verification dialog opens

### Requirement: Hiding a card needs no password
Activating the control of a shown card SHALL mask that card immediately without a dialog or a request. It SHALL NOT mask other cards and SHALL NOT end the verification window.

#### Scenario: Hide one card
- **WHEN** two cards are shown and the user activates the control of one of them
- **THEN** that card shows `******` and `*** ***` at once, the other card stays shown, and no request is sent

#### Scenario: Show again within the window
- **WHEN** the user hides a card and activates its control again within the verification window
- **THEN** the card is shown without a dialog

### Requirement: No secondary password leads to settings
Without a secondary password, showing, copying, or editing a masked card SHALL open, even within a verification window, a dialog that explains that a secondary password must be set first, with an action that opens the settings dialog on its secondary-password section. The card SHALL stay masked. When the server reports during verification or a reveal that no secondary password is set, the app SHALL show the same explanation.

#### Scenario: Card control without a secondary password
- **WHEN** a user without a secondary password activates a masked card's control
- **THEN** the explanation dialog opens, and its action opens the settings dialog with the "Secondary password" section selected

#### Scenario: Copy without a secondary password
- **WHEN** a user without a secondary password activates a masked card's copy button
- **THEN** the explanation dialog opens and nothing is copied

#### Scenario: Cleared in another tab
- **WHEN** the secondary password was cleared in another tab and the user submits the verification dialog
- **THEN** the dialog shows the explanation with the action to open settings, and the card stays masked

### Requirement: Plain text ends on its own
Each shown card SHALL return to masked 5 minutes after it was shown. Every shown card SHALL return to masked at once, and the verification window SHALL end, when the page becomes hidden, when the session ends or the user signs out or another user's session is adopted, and when the secondary password is set, changed, or cleared. Masking SHALL NOT close an open dialog, except the edit dialog of the masked card as described in "Editing ends when its card is masked".

#### Scenario: Each card's own time limit
- **WHEN** the user shows card A, shows card B 3 minutes later, and keeps the page visible
- **THEN** card A is masked 5 minutes after it was shown while card B is still shown, and card B is masked 5 minutes after it was shown

#### Scenario: Page hidden
- **WHEN** cards are shown and the user switches to another browser tab or minimizes the window
- **THEN** every card is masked when the user returns, and showing a card asks for the secondary password again

#### Scenario: Sign-out
- **WHEN** cards are shown and the user signs out and signs in again
- **THEN** every card is masked

#### Scenario: Other dialogs stay open
- **WHEN** the delete confirmation or the verification dialog is open and every card is masked
- **THEN** that dialog stays open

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

### Requirement: Editing ends when its card is masked
When the card whose edit dialog is open is masked while the session continues, the dashboard SHALL close the dialog without sending its unsaved changes, return focus to that card's actions menu button, and show the notice "The card was hidden, so editing closed without saving." in the current interface language. A notice for masking that happened while the page was hidden SHALL appear only once the page is visible again. When the session ends or changes user, no notice SHALL be shown.

#### Scenario: Card's time limit while editing
- **WHEN** the user edits the shown card `GitHub / alice`, types `alice2` in the account name field, and the card reaches its 5-minute limit before saving
- **THEN** the edit dialog closes, no update request is sent, the card is masked, focus is on that card's actions menu button, and the notice reads "The card was hidden, so editing closed without saving."

#### Scenario: Masked from another tab while editing
- **WHEN** the edit dialog is open and another tab of the same origin masks every card
- **THEN** within one second the edit dialog closes without saving, focus is on that card's actions menu button, and the closing notice appears

#### Scenario: Page hidden while editing
- **WHEN** the edit dialog is open, the user switches to another browser tab for more than 10 seconds, and returns
- **THEN** the edit dialog is closed, the card is masked, focus is on that card's actions menu button, and the closing notice is visible after the return

#### Scenario: Sign-out while editing
- **WHEN** the edit dialog is open and the session ends
- **THEN** the dashboard closes with the dialog and no closing notice is shown

#### Scenario: Closing notice in Chinese
- **WHEN** the interface language is Simplified Chinese or Traditional Chinese and the edit dialog closes because its card was masked
- **THEN** the notice reads "卡片已隐藏，编辑已关闭，修改未保存。" or "卡片已隱藏，編輯已關閉，修改未儲存。" respectively

### Requirement: A save in progress outlives masking
When the edit dialog closes because its card was masked while a save is in progress, the update request SHALL complete, and the dashboard SHALL show its result as a notice instead of the closing notice: the success notice, which does not name the account, or the save error.

#### Scenario: Save succeeds after masking
- **WHEN** the user saves an edit and the card is masked before the update request completes, and the request succeeds
- **THEN** the edit dialog is closed, the card shows its new values while masked, and the success notice appears without the account name

#### Scenario: Save fails after masking
- **WHEN** the user saves an edit, the card is masked before the update request completes, and the request fails
- **THEN** the edit dialog is closed and the save error appears as a notice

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

### Requirement: Plain text reaches the browser only for chosen cards
The dashboard SHALL receive a card's account name and code only when the user shows or copies that card. It SHALL keep them only in memory while the card is shown, SHALL discard them when the card is masked, and SHALL NOT keep the code fetched for a copy.

#### Scenario: Responses while masked
- **WHEN** a user with the bindings `GitHub / alice` and `GitLab / bob` signs in and shows no card
- **THEN** no API response received by the page contains `alice`, `bob`, or either current code

#### Scenario: Responses after showing one card
- **WHEN** the user shows the card `GitHub / alice`
- **THEN** only the response for that card contains `alice` and its code, and no response contains `bob` or the GitLab code

### Requirement: A shown card stays current until it is masked
A shown card SHALL keep showing its current code across 30-second steps until it is masked, using its own card grant. When a refresh is rejected or reports that no secondary password is set, the app SHALL mask that card.

#### Scenario: Next step while shown
- **WHEN** a card is shown and its code's step ends
- **THEN** the card shows the code of the new step without asking for the secondary password

#### Scenario: Refresh rejected
- **WHEN** a shown card's refresh is answered with 403 or 409
- **THEN** that card is masked and the other cards keep their state

### Requirement: Copying a masked code shows progress and failures
While a masked card's code is being fetched for a copy, its copy button SHALL be disabled and marked busy, and SHALL show a progress indicator if the fetch takes longer than 300 ms. A failed fetch SHALL show "Couldn't get the code. Try again." and a failed clipboard write SHALL show "Copy failed. Show the card to copy the code by hand.", in the current interface language.

#### Scenario: Fetch fails
- **WHEN** the verification window is open and the reveal request for a copy fails with a network error
- **THEN** nothing is copied, the card stays masked, the notice reads "Couldn't get the code. Try again.", and the copy button is enabled again

#### Scenario: Clipboard refuses
- **WHEN** the code was fetched but the browser refuses the clipboard write
- **THEN** the notice reads "Copy failed. Show the card to copy the code by hand." in English, "复制失败，请显示卡片后手动复制验证码。" in Simplified Chinese, and "複製失敗，請顯示卡片後手動複製驗證碼。" in Traditional Chinese
