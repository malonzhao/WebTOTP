# Spec Delta

## MODIFIED Requirements

### Requirement: Copy a code by clicking it
A pointer click on a card's displayed code, masked or shown, SHALL copy that code, as the copy button does. A click SHALL NOT copy while the code is not valid or when it ends a text selection inside the code. Manual text selection of a shown code SHALL remain possible. The copy button SHALL remain the keyboard control for copying.

#### Scenario: Click the code
- **WHEN** the user clicks the digits of a card whose code is valid and shown
- **THEN** the clipboard contains the six digits without a space and the copied notice is shown

#### Scenario: Click the masked code
- **WHEN** a card is masked and the user clicks its `*** ***` while its code is valid
- **THEN** the clipboard contains the six digits without a space and the copied notice is shown without the account name

#### Scenario: Select the code by dragging
- **WHEN** a card is shown and the user drags across its digits to select them
- **THEN** the digits stay selected, no copy notice is shown, and copying the selection yields the digits without a space

#### Scenario: Click while no valid code
- **WHEN** the user clicks the code area of a card that shows the placeholder dashes
- **THEN** nothing is copied and no notice is shown

#### Scenario: Keyboard copy
- **WHEN** a keyboard user tabs through a card
- **THEN** focus reaches the copy button, the code area itself is not a separate focus stop, and Enter or Space on the button copies the code

### Requirement: Binding deletion waits for an undo window
After the user confirms deleting a binding, the dashboard SHALL remove its card and reduce the account count at once, SHALL show a deletion notice naming the account with an "Undo" action, and SHALL send the deletion to the server only when the 8-second undo window ends. While the binding's card is masked, the notice SHALL name the account as `******`, as described in `privacy-mask`. The card SHALL stay hidden from list reloads, searches, and code refreshes while its deletion is pending.

#### Scenario: Deletion completes
- **WHEN** the user confirms deleting `GitHub / alice` and takes no further action
- **THEN** the card disappears, the toast offers "Undo", and about 8 seconds later the deletion request is sent and the binding is gone after a reload

#### Scenario: Deletion of a masked card
- **WHEN** the card `GitHub / alice` is masked and the user confirms deleting it
- **THEN** the toast reads the account as `******`, offers "Undo", and does not contain `alice`

#### Scenario: Search while pending
- **WHEN** the user types a search that matches the pending binding during the undo window
- **THEN** the pending binding does not appear in the results or the count

### Requirement: Edit a binding from its card
Each account card's actions menu SHALL offer "Edit binding" above "Delete binding". On a shown card, it SHALL open a dialog titled "Edit binding" with the platform select and the account name prefilled from the binding, and no secret field; on a masked card, it SHALL first ask as described in `privacy-mask`. The dialog SHALL follow the dialog focus rules, focusing the platform field first and returning focus to the card's menu button when it closes.

#### Scenario: Open the editor
- **WHEN** a card is shown and the user chooses "Edit binding" from its menu
- **THEN** the dialog opens with that binding's platform selected and its account name filled in, and no secret field

#### Scenario: Cancel
- **WHEN** the user changes the account name and cancels the dialog
- **THEN** the card is unchanged and focus returns to the card's menu button
