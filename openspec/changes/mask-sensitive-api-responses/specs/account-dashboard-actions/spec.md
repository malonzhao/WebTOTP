# Spec Delta

## MODIFIED Requirements

### Requirement: Copy a code by clicking it
A pointer click on a card's displayed code, masked or shown, SHALL copy that code, as the copy button does, including asking for the secondary password for a masked card as described in `privacy-mask`. A click SHALL NOT copy while the code is not valid or when it ends a text selection inside the code. Manual text selection of a shown code SHALL remain possible. The copy button SHALL remain the keyboard control for copying.

#### Scenario: Click the code
- **WHEN** the user clicks the digits of a card whose code is valid and shown
- **THEN** the clipboard contains the six digits without a space and the copied notice is shown

#### Scenario: Click the masked code
- **WHEN** a card is masked, the verification window is open, and the user clicks its `*** ***` while its code is valid
- **THEN** the clipboard contains the six digits without a space, the card stays masked, and the copied notice is shown without the account name

#### Scenario: Click the masked code outside the window
- **WHEN** a card is masked, no verification window is open, and the user clicks its `*** ***` while its code is valid
- **THEN** the verification dialog opens, and nothing is copied until the secondary password is verified

#### Scenario: Select the code by dragging
- **WHEN** a card is shown and the user drags across its digits to select them
- **THEN** the digits stay selected, no copy notice is shown, and copying the selection yields the digits without a space

#### Scenario: Click while no valid code
- **WHEN** the user clicks the code area of a card that shows the placeholder dashes
- **THEN** nothing is copied and no notice is shown

#### Scenario: Keyboard copy
- **WHEN** a keyboard user tabs through a card
- **THEN** focus reaches the copy button, the code area itself is not a separate focus stop, and Enter or Space on the button copies the code
