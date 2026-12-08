# user-account Specification

## Purpose

Lets a signed-in user read their own account profile and change their username and password.

## Requirements

### Requirement: Read own profile
The system SHALL respond to `GET /api/users/profile` with status 200 and the authenticated user's `id`, `username`, `isActive`, `hasSecondaryPassword`, `createdAt`, and `updatedAt`, where `hasSecondaryPassword` is a boolean. The response SHALL NOT contain the password hash, the secondary password hash, or the stored refresh token.

#### Scenario: Profile of the signed-in user
- **WHEN** an authenticated user requests their profile
- **THEN** the response status is 200 and the body contains `id`, `username`, `isActive`, `hasSecondaryPassword`, `createdAt`, and `updatedAt`

#### Scenario: Secrets are not exposed
- **WHEN** an authenticated user with a secondary password requests their profile
- **THEN** the body contains neither a `password` field, a `secondaryPassword` field, nor a `refreshToken` field

#### Scenario: Secondary password flag
- **WHEN** a user without a secondary password sets one and then requests their profile
- **THEN** `hasSecondaryPassword` is `false` before the change and `true` after it

### Requirement: Change password
The system SHALL accept `PATCH /api/users/password` with `currentPassword`, `newPassword`, and `confirmPassword`. When the new password equals the confirmation, the current password matches the stored hash, and the new password differs from the current one, the system SHALL store a hash of the new password, SHALL end every existing session of the user, and SHALL respond with status 200, a `message` field, and a new `accessToken` and `refreshToken` for the client that made the change.

#### Scenario: Successful change
- **WHEN** an authenticated user submits their correct current password and a different new password that equals the confirmation
- **THEN** the response status is 200 with `message`, `accessToken`, and `refreshToken`, and afterwards login succeeds with the new password and fails with the old one

#### Scenario: Other sessions end
- **WHEN** a user changes their password while another client holds an access token and refresh token issued before the change
- **THEN** that access token is rejected with status 401 on protected routes, and that refresh token is rejected with status 401 by the refresh endpoint

#### Scenario: Returned tokens are usable
- **WHEN** the client that changed the password uses the returned `accessToken` and `refreshToken`
- **THEN** protected routes accept the access token and the refresh endpoint accepts the refresh token

#### Scenario: Confirmation does not match
- **WHEN** `newPassword` and `confirmPassword` differ
- **THEN** the response status is 400 and the stored password and sessions are unchanged

#### Scenario: Wrong current password
- **WHEN** `currentPassword` does not match the stored hash
- **THEN** the response status is 401 and the stored password and sessions are unchanged

#### Scenario: New password equals current password
- **WHEN** `newPassword` matches the current password
- **THEN** the response status is 400 and the stored password and sessions are unchanged

### Requirement: Change username
The system SHALL accept `PATCH /api/users/username` with `username`, SHALL store it as the authenticated user's username when no other user holds it, and SHALL respond with status 200 and a `message` field.

#### Scenario: Successful change
- **WHEN** an authenticated user submits a username that no other user holds
- **THEN** the response status is 200, the profile shows the new username, and login succeeds with it

#### Scenario: Username held by another user
- **WHEN** an authenticated user submits a username that another user holds
- **THEN** the response status is 409 and the stored username is unchanged

#### Scenario: Resubmitting the current username
- **WHEN** an authenticated user submits the username they already hold
- **THEN** the response status is 200

### Requirement: Set or change the secondary password
The system SHALL accept `PUT /api/users/secondary-password` with `newSecondaryPassword`, `confirmSecondaryPassword`, and exactly one of `currentPassword` (the sign-in password) or `currentSecondaryPassword`. When the check passes and the new value is valid, it SHALL store a hash of the new value and respond 200 with a `message` field. It SHALL NOT end any session.

#### Scenario: First setup with the sign-in password
- **WHEN** a user without a secondary password submits their correct sign-in password and a valid new secondary password equal to the confirmation
- **THEN** the response status is 200, the new value verifies, and the user's tokens stay valid

#### Scenario: Change with the current secondary password
- **WHEN** a user with a secondary password submits it as `currentSecondaryPassword` and a valid new value
- **THEN** the response status is 200, the new value verifies, and the old value no longer does

#### Scenario: Reset with the sign-in password
- **WHEN** a user with a secondary password submits their correct sign-in password as `currentPassword` and a valid new value
- **THEN** the response status is 200 and the new value verifies

#### Scenario: Current secondary password without one set
- **WHEN** a user without a secondary password submits `currentSecondaryPassword` instead of `currentPassword`
- **THEN** the response status is 400 and nothing is stored

#### Scenario: Both or neither check fields
- **WHEN** a request contains both `currentPassword` and `currentSecondaryPassword`, or neither
- **THEN** the response status is 400 and nothing changes

### Requirement: Secondary password values are validated
A set or change request SHALL be rejected with status 400, without changing stored data, when a field is not a string, `newSecondaryPassword` differs from `confirmSecondaryPassword`, has fewer than 6 characters, or is longer than 72 bytes in UTF-8.

#### Scenario: Too short
- **WHEN** a user submits `abc12` as the new secondary password
- **THEN** the response status is 400 and nothing is stored

#### Scenario: Too long
- **WHEN** a user submits a new secondary password of 73 bytes
- **THEN** the response status is 400 and nothing is stored

#### Scenario: Confirmation differs
- **WHEN** `newSecondaryPassword` and `confirmSecondaryPassword` differ
- **THEN** the response status is 400 and nothing is stored

### Requirement: New secondary password differs from the sign-in password
When a set or change request checks with `currentPassword`, and only after it has matched, a new value equal to that password SHALL be rejected with status 400 without changing stored data. When the request checks with `currentSecondaryPassword`, the system SHALL NOT compare the new value with the sign-in password, so that this route cannot be used to test sign-in passwords.

#### Scenario: Same as the sign-in password
- **WHEN** a user submits their correct sign-in password as `currentPassword` and the same value as the new secondary password
- **THEN** the response status is 400 and nothing is stored

#### Scenario: No sign-in comparison when checking with the secondary password
- **WHEN** a user submits their correct `currentSecondaryPassword` and their sign-in password as the new secondary password, repeatedly
- **THEN** every response status is 200, exactly as for any other valid new value, and no response reveals whether a value equals the sign-in password

#### Scenario: Wrong check password and a guessed sign-in password
- **WHEN** a user submits a wrong `currentSecondaryPassword` and a new value equal to their sign-in password
- **THEN** the response status is 403, the same as for any other new value

### Requirement: Clear the secondary password
The system SHALL accept `DELETE /api/users/secondary-password` with `currentPassword`. When it matches the sign-in password, the system SHALL remove the stored secondary password and respond with status 204 and an empty body, also when none was set.

#### Scenario: Clear with the sign-in password
- **WHEN** a user with a secondary password sends their correct sign-in password
- **THEN** the response status is 204, the profile reports `hasSecondaryPassword` as `false`, and verification answers 409

#### Scenario: Nothing to clear
- **WHEN** a user without a secondary password sends their correct sign-in password
- **THEN** the response status is 204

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

### Requirement: Wrong check passwords answer 403
On the secondary-password routes, a `currentPassword` that does not match the sign-in password, or a `currentSecondaryPassword` or `secondaryPassword` that does not match the secondary password, SHALL be answered with status 403, not 401, and SHALL leave the stored passwords and every session unchanged.

#### Scenario: Wrong secondary password at verification
- **WHEN** a user posts a wrong secondary password to the verify route
- **THEN** the response status is 403, and the user's access and refresh tokens are still accepted

#### Scenario: Wrong sign-in password when clearing
- **WHEN** a user sends a wrong `currentPassword` to clear the secondary password
- **THEN** the response status is 403 and the secondary password still verifies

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

### Requirement: Failed secondary password checks are logged
The system SHALL write one structured warning log entry for each failed or throttled check on the secondary-password routes, containing the user id, the client address as determined by the trusted-proxy rules, and the reason (`wrong_password`, `wrong_secondary_password`, or `throttled`), and SHALL NOT log any submitted password.

#### Scenario: Wrong secondary password
- **WHEN** a verification fails because the secondary password does not match
- **THEN** the log contains one warning entry with the user id, the client address, and reason `wrong_secondary_password`, and does not contain the submitted value
