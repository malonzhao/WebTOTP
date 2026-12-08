# Spec Delta

## MODIFIED Requirements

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

## ADDED Requirements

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
