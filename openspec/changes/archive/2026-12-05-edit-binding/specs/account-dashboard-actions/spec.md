# Spec Delta

## ADDED Requirements

### Requirement: Edit a binding from its card
Each account card's actions menu SHALL offer "Edit binding" above "Delete binding". It SHALL open a dialog titled "Edit binding" with the platform select and the account name prefilled from the binding, and no secret field. The dialog SHALL follow the dialog focus rules, focusing the platform field first and returning focus to the card's menu button when it closes.

#### Scenario: Open the editor
- **WHEN** the user chooses "Edit binding" from a card's menu
- **THEN** the dialog opens with that binding's platform selected and its account name filled in, and no secret field

#### Scenario: Cancel
- **WHEN** the user changes the account name and cancels the dialog
- **THEN** the card is unchanged and focus returns to the card's menu button

### Requirement: Saving an edited binding
Saving SHALL require a selected platform and a non-blank account name, which is trimmed, and SHALL show field errors as the add-account dialog does. A successful save SHALL close the dialog, update that card's platform and account name in place, keep its code and countdown, and show the success notice. A failed save SHALL keep the dialog open and show the error in it, including a specific message when the platform and account name already exist.

#### Scenario: Successful save
- **WHEN** the user changes the account name to `alice@work` and saves
- **THEN** the dialog closes, the card shows `alice@work` at the same position with its current code, and the success notice appears

#### Scenario: Blank account name
- **WHEN** the user clears the account name and saves
- **THEN** no request is sent and the dialog shows that the account name is required

#### Scenario: Duplicate
- **WHEN** the user saves a platform and account name that another of their bindings already has
- **THEN** the dialog stays open and says that this account already exists on that platform

#### Scenario: Binding deleted elsewhere
- **WHEN** the user saves an edit for a binding that was deleted on another device
- **THEN** the dialog shows that the binding no longer exists, and after it is closed the card is removed from the list

#### Scenario: No change
- **WHEN** the user opens the editor and saves without changing anything
- **THEN** the dialog closes and the card is unchanged
