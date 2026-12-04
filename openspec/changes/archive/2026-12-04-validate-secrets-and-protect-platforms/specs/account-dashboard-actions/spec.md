# Spec Delta

## MODIFIED Requirements

### Requirement: Add account from the floating group
Activating the floating "Add account" button SHALL open the add-account dialog. The dialog's fields and validation SHALL follow the binding and secret-input requirements of `totp-bindings` and `web-client`. Inline platform creation, cancellation, the success notice, search reset, and list reload SHALL behave as when the floating group was introduced.

#### Scenario: Open the add-account dialog
- **WHEN** the user activates the floating "Add account" button
- **THEN** the add-account dialog opens with an empty form

#### Scenario: Successful add keeps existing outcome
- **GIVEN** the add-account dialog is open with a valid platform, account name, and secret
- **WHEN** the user submits the form
- **THEN** the dialog closes, the search query is cleared, the account list reloads, and the "Account added" notice is announced
