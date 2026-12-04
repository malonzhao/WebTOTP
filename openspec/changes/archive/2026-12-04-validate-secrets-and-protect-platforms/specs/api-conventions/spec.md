# Spec Delta

## MODIFIED Requirements

### Requirement: Requests that succeeded in earlier releases keep succeeding
The system SHALL NOT reject, on grounds of value format, a request that v1.1.0 accepted, except a binding `secret` that is not valid Base32 and a non-empty body whose content type is not JSON, as described in "API routes live under the /api prefix". In particular, the system SHALL NOT enforce username character rules, password strength rules, or non-empty string values beyond the presence and JSON type of required fields. Pagination values are governed by the malformed-request requirement.

#### Scenario: Password that does not meet a strength rule
- **WHEN** an authenticated user changes their password to a value without digits or special characters, with a matching confirmation and the correct current password
- **THEN** the response status is 200

#### Scenario: Login with a short password
- **WHEN** a user whose stored password is shorter than 8 characters logs in with it
- **THEN** the login succeeds

#### Scenario: Binding secret that is not Base32
- **WHEN** a client creates a binding with the secret `not-a-secret!`, which v1.1.0 accepted
- **THEN** the response status is 400, as described by totp-bindings
