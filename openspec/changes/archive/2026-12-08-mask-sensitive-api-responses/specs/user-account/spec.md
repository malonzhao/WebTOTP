# Spec Delta

## MODIFIED Requirements

### Requirement: Verify the secondary password
The system SHALL accept `POST /api/users/secondary-password/verify` with `secondaryPassword` and, when it matches the stored secondary password, SHALL respond with status 200 and `revealGrant` and `revealGrantExpiresAt` (Unix milliseconds, 5 minutes later), a reveal grant as described in `totp-bindings`. It SHALL respond with status 409 when the user has no secondary password. Verification SHALL NOT change stored data other than throttling state.

#### Scenario: Correct value
- **WHEN** a user posts their secondary password
- **THEN** the response status is 200, `revealGrant` is a non-empty string, and `revealGrantExpiresAt` is 5 minutes after the server's current time

#### Scenario: No secondary password
- **WHEN** a user without a secondary password posts any value
- **THEN** the response status is 409 and no grant is returned

#### Scenario: Missing field
- **WHEN** the body has no string `secondaryPassword`
- **THEN** the response status is 400

#### Scenario: Wrong value
- **WHEN** a user posts a wrong secondary password
- **THEN** the response status is 403 and no grant is returned

### Requirement: Secondary password checks are throttled
The system SHALL count consecutive failed checks on the secondary-password routes per user. After 5 failures it SHALL answer those routes for that user with 429 and `Retry-After`, without comparing any password, until a backoff ends. The backoff SHALL start at 30 seconds, double with each later failure, and not exceed 15 minutes. A successful check SHALL reset the count. This count SHALL be separate from login throttling.

#### Scenario: Repeated wrong secondary passwords
- **WHEN** a user posts 5 wrong secondary passwords and then the correct one within 30 seconds
- **THEN** the sixth response status is 429 with a `Retry-After` header

#### Scenario: Backoff ends
- **WHEN** the backoff has passed and the user posts the correct secondary password
- **THEN** the response status is 200 with a reveal grant and the failure count is reset

#### Scenario: Login is unaffected
- **WHEN** a user's secondary-password checks are throttled and the user signs in with the correct password
- **THEN** the login succeeds
