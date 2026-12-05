# Spec Delta

## MODIFIED Requirements

### Requirement: Secret input gives immediate feedback
The binding form SHALL apply the server's secret normalization and validation while the user types. It SHALL show a specific message for characters outside Base32 and for a secret that is too short. For an `otpauth://` link it SHALL either import the link as described in "Setup links fill the add-account form" or show a specific message why it cannot be used. It SHALL send only the normalized secret. The secret field SHALL NOT be offered to the browser's password manager for saving.

#### Scenario: Grouped secret
- **WHEN** the user enters `jbsw y3dp ehpk 3pxp` and submits
- **THEN** the binding is created and its first code matches the one for `JBSWY3DPEHPK3PXP`

#### Scenario: Pasted URI
- **WHEN** the user pastes a supported `otpauth://totp/` link into the secret field
- **THEN** the field contains the link's secret instead of the link, and the submit action sends only that secret

#### Scenario: Unusable URI
- **WHEN** the user pastes an `otpauth://` link that cannot be imported
- **THEN** the form shows why the link cannot be used, and the submit action does not send a request

#### Scenario: No password-manager prompt
- **WHEN** the user creates a binding in Chrome and in Safari with a saved-password feature enabled
- **THEN** neither browser offers to save the secret as a password

## ADDED Requirements

### Requirement: Setup links fill the add-account form
When the secret field receives a supported `otpauth://totp/` link, the form SHALL replace the field value with the link's secret. It SHALL fill the account name from the link when that field is empty. When no platform is selected, it SHALL select the platform whose name equals the link's issuer, ignoring case and surrounding spaces, or else open inline platform creation prefilled with the issuer without creating it. It SHALL show a note naming the filled fields.

#### Scenario: Known issuer
- **WHEN** the platform `GitHub` exists and the user pastes `otpauth://totp/GitHub:alice%40example.com?secret=JBSWY3DPEHPK3PXP&issuer=GitHub` into an empty form
- **THEN** the secret field shows `JBSWY3DPEHPK3PXP`, the account name is `alice@example.com`, `GitHub` is selected, and a note says what was filled in

#### Scenario: Issuer differs in case
- **WHEN** the platform `github` exists and the link's issuer is `GitHub`
- **THEN** `github` is selected and no new platform is proposed

#### Scenario: Unknown issuer
- **WHEN** no platform matches the issuer `Example Corp`
- **THEN** the inline "Add platform" form is open with `Example Corp` in its name field, no platform is created until the user adds it, and the platform field still requires a selection

#### Scenario: Fields already filled
- **WHEN** the user has already selected a platform and typed an account name, then pastes a link with a different issuer and account
- **THEN** only the secret field changes

#### Scenario: Issuer from the label only
- **WHEN** the link is `otpauth://totp/Example:bob?secret=JBSWY3DPEHPK3PXP` with no `issuer` parameter
- **THEN** the issuer `Example` and the account name `bob` are used

#### Scenario: No issuer
- **WHEN** the link is `otpauth://totp/bob?secret=JBSWY3DPEHPK3PXP`
- **THEN** the account name is filled with `bob` and the platform field is left as it was

### Requirement: Only compatible setup links are imported
The form SHALL import a link only when its type is `totp`, its `algorithm` is absent or `SHA1`, its `digits` is absent or `6`, and its `period` is absent or `30`. Otherwise it SHALL leave all fields as they were except the secret field, which keeps the pasted text, and SHALL say the link uses settings WebTOTP does not support. A malformed link, or one without a `secret`, SHALL get a message saying the link could not be read. An extracted secret SHALL be validated like a typed one.

#### Scenario: HOTP link
- **WHEN** the user pastes `otpauth://hotp/Example:bob?secret=JBSWY3DPEHPK3PXP&counter=0`
- **THEN** the form says the link is not supported and no other field changes

#### Scenario: Eight digits
- **WHEN** the link contains `digits=8`
- **THEN** the form says the link is not supported

#### Scenario: Other algorithm
- **WHEN** the link contains `algorithm=SHA256`
- **THEN** the form says the link is not supported

#### Scenario: Missing secret
- **WHEN** the user pastes `otpauth://totp/Example:bob?issuer=Example`
- **THEN** the form says the link could not be read

#### Scenario: Invalid secret inside the link
- **WHEN** the link's secret contains the character `1`
- **THEN** the secret field shows the extracted secret and the message for characters outside Base32
