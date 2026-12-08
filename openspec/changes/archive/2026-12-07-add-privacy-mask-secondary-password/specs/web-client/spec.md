# Spec Delta

## ADDED Requirements

### Requirement: Dialogs fit the viewport
Every dialog SHALL be no taller than the viewport minus its outer margin. Its title and close button SHALL stay in place while content that does not fit scrolls inside the dialog, and the page behind it SHALL NOT scroll. In the platform manager, the "Add platform" button and its alerts SHALL stay in place and only the platform list SHALL scroll.

#### Scenario: Many platforms
- **WHEN** the platform manager lists 40 platforms on a 375 by 667 pixel viewport and on a 1280 by 800 pixel viewport
- **THEN** the dialog fits within the viewport, the title, close button, and "Add platform" stay visible, and scrolling inside the dialog reaches the last platform

#### Scenario: Short dialog
- **WHEN** a dialog's content fits in the viewport
- **THEN** the dialog shows no scrollbar and keeps its current size and position

#### Scenario: Keyboard reaches scrolled content
- **WHEN** a keyboard user tabs to the "Delete" button of the last platform in a scrolled platform list
- **THEN** the list scrolls so that the focused button is fully visible

#### Scenario: Settings on a short screen
- **WHEN** the settings dialog shows the secondary password section on a 375 by 600 pixel viewport
- **THEN** the dialog title and close button stay visible and the form scrolls inside the dialog to its submit button

## MODIFIED Requirements

### Requirement: Copying a code works without a secure context
The web app SHALL copy the six-digit code without spaces when the user activates the copy action, using the Clipboard API when available and a selection-based copy otherwise. A manual text selection of a code shown in plain text SHALL also yield the digits without a space.

#### Scenario: Plain-HTTP deployment
- **WHEN** the app is opened over `http://` from another device on the LAN and the user copies a code
- **THEN** the clipboard contains the six digits without a space

#### Scenario: Plain-HTTP deployment while masked
- **WHEN** the app is opened over `http://`, the dashboard is masked, and the user copies a code
- **THEN** the clipboard contains the six digits without a space

### Requirement: Hidden-value fields share one visibility toggle
The sign-in password, the three password-change fields, the add-account secret field, the secondary-password verification field, and the fields of the secondary-password section SHALL each have a toggle button inside the field's right edge. It SHALL show an eye icon while the value is hidden and a crossed-eye icon while it is shown, with a name that says whether activating it shows or hides that field. Activating it SHALL keep focus on the toggle and keep the value.

#### Scenario: Sign-in password
- **WHEN** the user types a password on the sign-in form and activates its toggle
- **THEN** the password is shown in plain text, the toggle shows the crossed-eye icon, and activating it again hides the password

#### Scenario: Secret field matches password fields
- **WHEN** the add-account dialog and the password-change form are each shown
- **THEN** the secret field's toggle has the same icon, size, and position as the password toggles

#### Scenario: Toggle name follows state and language
- **WHEN** the secret is shown and the interface language is English
- **THEN** the toggle's name is "Hide OTP Secret", and after hiding it is "Show OTP Secret"

#### Scenario: Sign-in still submits with Enter
- **WHEN** the user has shown the password and presses Enter in the password field
- **THEN** the sign-in form is submitted

#### Scenario: Secondary password verification
- **WHEN** the verification dialog is open and the user activates the field's toggle, then presses Enter
- **THEN** the entered value is shown in plain text, and Enter submits the verification
