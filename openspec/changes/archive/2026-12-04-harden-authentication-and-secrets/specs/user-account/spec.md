# Spec Delta

## MODIFIED Requirements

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
