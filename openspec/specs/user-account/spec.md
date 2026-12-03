# user-account Specification

## Purpose

Lets a signed-in user read their own account profile and change their username and password.

## Requirements

### Requirement: Read own profile
The system SHALL respond to `GET /api/users/profile` with status 200 and the authenticated user's `id`, `username`, `isActive`, `createdAt`, and `updatedAt`. The response SHALL NOT contain the password hash or the stored refresh token.

#### Scenario: Profile of the signed-in user
- **WHEN** an authenticated user requests their profile
- **THEN** the response status is 200 and the body contains `id`, `username`, `isActive`, `createdAt`, and `updatedAt`

#### Scenario: Secrets are not exposed
- **WHEN** an authenticated user requests their profile
- **THEN** the body contains neither a `password` field nor a `refreshToken` field

### Requirement: Change password
The system SHALL accept `PATCH /api/users/password` with `currentPassword`, `newPassword`, and `confirmPassword`. When the new password equals the confirmation, the current password matches the stored hash, and the new password differs from the current one, the system SHALL store a hash of the new password and respond with status 200 and a `message` field.

#### Scenario: Successful change
- **WHEN** an authenticated user submits their correct current password and a different new password that equals the confirmation
- **THEN** the response status is 200, and afterwards login succeeds with the new password and fails with the old one

#### Scenario: Confirmation does not match
- **WHEN** `newPassword` and `confirmPassword` differ
- **THEN** the response status is 400 and the stored password is unchanged

#### Scenario: Wrong current password
- **WHEN** `currentPassword` does not match the stored hash
- **THEN** the response status is 401 and the stored password is unchanged

#### Scenario: New password equals current password
- **WHEN** `newPassword` matches the current password
- **THEN** the response status is 400 and the stored password is unchanged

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
