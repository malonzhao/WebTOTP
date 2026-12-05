## MODIFIED Requirements

### Requirement: Add account from the floating group
Activating the floating "Add account" button SHALL open the add-account dialog. The dialog's fields and validation SHALL follow the binding and secret-input requirements of `totp-bindings` and `web-client`. Inline platform creation, cancellation, the success notice, search reset, and list reload SHALL behave as when the floating group was introduced.

#### Scenario: Open the add-account dialog
- **WHEN** the user activates the floating "Add account" button
- **THEN** the add-account dialog opens with an empty form

#### Scenario: Successful add keeps existing outcome
- **GIVEN** the add-account dialog is open with a valid platform, account name, and secret
- **WHEN** the user submits the form
- **THEN** the dialog closes, the search query is cleared, the account list reloads, and the "Account added" notice is shown

### Requirement: Refresh button availability and busy state
"Refresh all codes" SHALL be shown as unavailable when no accounts are loaded. It SHALL show a busy indication while a refresh the user started is pending, and activation SHALL have no effect while it is unavailable or busy. In both states the button SHALL stay focusable.

#### Scenario: No accounts loaded
- **WHEN** no accounts are loaded, including while the first page is loading or after it failed to load
- **THEN** "Refresh all codes" is shown as unavailable and activating it sends no request

#### Scenario: Busy while user-started refresh is pending
- **GIVEN** the user activated "Refresh all codes" and the resulting request has not completed
- **WHEN** the user activates the button again
- **THEN** the button shows its busy indication, no additional request is sent, and keyboard focus stays on the button

### Requirement: Per-account actions menu
Each account card SHALL keep its actions menu with "Delete binding" and the bound date. The menu SHALL NOT contain a refresh item. The copy-code button and the countdown status on each card SHALL be unchanged.

#### Scenario: Card menu without refresh
- **WHEN** the user opens an account card's actions menu
- **THEN** the menu shows "Delete binding" and the bound date, and no refresh item

#### Scenario: Copy remains available on the card
- **WHEN** the user activates a card's copy button while its code is valid
- **THEN** the code is copied and the existing copied notice is shown

## REMOVED Requirements

### Requirement: Accessible floating buttons
**Reason**: Its accessible-name, group-label, and announced-name parts are screen-reader requirements, which the project does not support.
**Migration**: The tooltip, Escape, and Enter/Space parts continue unchanged as "Floating button tooltips and keyboard".

## ADDED Requirements

### Requirement: Floating button tooltips and keyboard
Each floating button SHALL show a visible text tooltip with its name in the current interface language on pointer hover and on keyboard focus. The tooltip SHALL stay visible while the pointer is over it and SHALL be dismissible with Escape without moving focus. Both buttons SHALL be operable with Enter and Space.

#### Scenario: Tooltip follows the language
- **WHEN** the interface language is switched between Simplified Chinese, Traditional Chinese, and English
- **THEN** both tooltips show their text in the selected language

#### Scenario: Tooltip on keyboard focus
- **WHEN** a keyboard user moves focus to a floating button
- **THEN** its tooltip text appears beside the button and focus is visibly indicated

#### Scenario: Escape dismisses tooltip
- **GIVEN** a floating button's tooltip is visible
- **WHEN** the user presses Escape
- **THEN** the tooltip hides and focus remains on the button
