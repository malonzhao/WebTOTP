# web-client Specification

## Purpose

Defines how the browser app keeps and shares a signed-in session, loads and refreshes TOTP bindings and their codes, reports errors, and handles copying and form validation, as observed by the user.

## Requirements

### Requirement: Secret input gives immediate feedback
The binding form SHALL apply the server's secret normalization and validation while the user types, SHALL show a specific message for an `otpauth://` URI, for characters outside Base32, and for a secret that is too short, and SHALL send the normalized secret. The secret field SHALL NOT be offered to the browser's password manager for saving.

#### Scenario: Grouped secret
- **WHEN** the user enters `jbsw y3dp ehpk 3pxp` and submits
- **THEN** the binding is created and its first code matches the one for `JBSWY3DPEHPK3PXP`

#### Scenario: Pasted URI
- **WHEN** the user pastes an `otpauth://` URI into the secret field
- **THEN** the form shows that the secret, not the link, is needed, and the submit action does not send a request

#### Scenario: No password-manager prompt
- **WHEN** the user creates a binding in Chrome and in Safari with a saved-password feature enabled
- **THEN** neither browser offers to save the secret as a password

### Requirement: A refused platform deletion is explained
When the server refuses to delete a platform because it is in use, the web app SHALL keep the platform, SHALL explain that the accounts using it must be deleted first, and SHALL state before confirmation that deleting a platform only works when no account uses it.

#### Scenario: Platform still in use
- **WHEN** the user confirms deleting a platform that has accounts
- **THEN** the dialog shows that the platform is in use and must be emptied first, and the platform and its accounts remain listed
