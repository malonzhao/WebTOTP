# Spec Delta

## MODIFIED Requirements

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

## ADDED Requirements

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
