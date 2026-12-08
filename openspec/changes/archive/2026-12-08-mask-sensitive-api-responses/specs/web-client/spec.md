# Spec Delta

## MODIFIED Requirements

### Requirement: Copying a code works without a secure context
The web app SHALL copy the six-digit code without spaces when the user activates the copy action, using the Clipboard API when available and a selection-based copy otherwise. A manual text selection of a code shown in plain text SHALL also yield the digits without a space.

#### Scenario: Plain-HTTP deployment
- **WHEN** the app is opened over `http://` from another device on the LAN and the user copies a shown code
- **THEN** the clipboard contains the six digits without a space

#### Scenario: Plain-HTTP deployment while masked
- **WHEN** the app is opened over `http://`, the dashboard is masked, the verification window is open, and the user copies a code
- **THEN** the code is fetched for the copy and the clipboard contains the six digits without a space
