# Spec Delta

## MODIFIED Requirements

### Requirement: Saving an edited binding
Saving SHALL require a selected platform and a non-blank account name, which is trimmed, and SHALL show field errors as the add-account dialog does. A successful save SHALL close the dialog, update the card in place, keep its code and countdown, and show the success notice. A failed save SHALL keep the dialog open and show the error in it; when masking already closed the dialog, as described in `privacy-mask`, the error SHALL appear as a notice instead.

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

#### Scenario: Failure after the dialog closed by masking
- **WHEN** a save is in progress, the card is masked so the dialog closes, and the update request fails with a duplicate error
- **THEN** a notice says that this account already exists on that platform, and the card keeps its previous platform and account name
