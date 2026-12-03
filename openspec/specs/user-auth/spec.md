# user-auth Specification

## Purpose

Lets a user sign in with a username and password, keep the session alive with a rotating refresh token, sign out, and reach protected API routes with a bearer access token.

## Requirements

### Requirement: Login with username and password
The system SHALL accept `POST /api/auth/login` with a JSON body containing `username` and `password`, and SHALL respond with status 200 and a body containing `accessToken` and `refreshToken` when the username belongs to an active user and the password matches the stored hash. The issued refresh token SHALL replace any refresh token previously stored for that user.

#### Scenario: Valid credentials
- **WHEN** a client posts the username and password of an active user
- **THEN** the response status is 200 and the body contains a non-empty `accessToken` and `refreshToken`

#### Scenario: Wrong password or unknown user
- **WHEN** a client posts an unknown username or a password that does not match
- **THEN** the response status is 401 and no token is issued or stored

#### Scenario: Disabled user
- **WHEN** a client posts correct credentials for a user whose account is not active
- **THEN** the response status is 401 and no token is issued or stored

#### Scenario: Earlier refresh token is superseded
- **WHEN** a user logs in a second time
- **THEN** the refresh token issued by the first login is no longer accepted by the refresh endpoint

### Requirement: Password hashes from earlier releases remain valid
The system SHALL verify passwords against bcrypt hashes stored by earlier releases, and SHALL store new password hashes in a bcrypt format that earlier releases can verify.

#### Scenario: Login against an existing hash
- **WHEN** a user whose password hash was written by an earlier release logs in with the correct password
- **THEN** the login succeeds

### Requirement: Token format and lifetime
The system SHALL issue access and refresh tokens as HS256-signed JWTs carrying the user id as `sub` and the username as `username`. Access tokens SHALL be signed with `JWT_SECRET` and expire after `JWT_EXPIRES_IN` (default 1800 seconds). Refresh tokens SHALL be signed with `JWT_REFRESH_SECRET` and expire after 7 days.

#### Scenario: Default access token lifetime
- **WHEN** `JWT_EXPIRES_IN` is not set and a user logs in
- **THEN** the access token expires 1800 seconds after it was issued

#### Scenario: Configured access token lifetime
- **WHEN** `JWT_EXPIRES_IN` is `1800s`, `30m`, `2h`, or `7d` and a user logs in
- **THEN** the access token expires after the configured duration

#### Scenario: Tokens issued by an earlier release
- **WHEN** a client presents an unexpired access or refresh token issued by an earlier release that used the same secrets
- **THEN** the token is accepted exactly as a newly issued token would be

### Requirement: Refresh token rotation
The system SHALL accept `POST /api/auth/refresh` with a JSON body containing `refreshToken`, and SHALL respond with status 200 and a new `accessToken` and `refreshToken` only when the token has a valid signature, is unexpired, belongs to an active user, and equals the refresh token stored for that user. The new refresh token SHALL replace the stored one.

#### Scenario: Valid refresh
- **WHEN** a client posts the refresh token currently stored for an active user
- **THEN** the response status is 200 with a new token pair, and the posted refresh token is no longer accepted once the returned one differs from it

#### Scenario: Concurrent use of one refresh token
- **WHEN** several requests post the same stored refresh token at once, later than the second in which it was issued
- **THEN** exactly one response has status 200 and the others have status 401

#### Scenario: Refresh in the second of issuance
- **WHEN** a client posts a refresh token within the same second in which it was issued
- **THEN** the response status is 200 and the returned refresh token equals the posted one, as in earlier releases, and stays accepted

#### Scenario: Invalid, expired, superseded, or missing refresh token
- **WHEN** a client posts a refresh token that is malformed, expired, signed with another secret, different from the stored one, or omits the field
- **THEN** the response status is 401 and the stored refresh token is unchanged

#### Scenario: Disabled user
- **WHEN** a client posts a valid refresh token belonging to a user whose account is not active
- **THEN** the response status is 401 and no token is issued

### Requirement: Logout
The system SHALL accept `POST /api/auth/logout` with a JSON body containing `refreshToken`, SHALL clear the refresh token stored for the user identified by a valid token, and SHALL respond with status 200 and an empty body whether or not the token is valid.

#### Scenario: Logout with a valid refresh token
- **WHEN** a client posts a valid refresh token to the logout endpoint
- **THEN** the response status is 200 and that user's stored refresh token is cleared

#### Scenario: Logout with an invalid or missing token
- **WHEN** a client posts an invalid refresh token or omits it
- **THEN** the response status is 200 and no stored data changes

### Requirement: Bearer protection of API routes
The system SHALL require an `Authorization: Bearer <access token>` header on every API route except login, refresh, and logout. A request SHALL be authorized only when the token has a valid signature, is unexpired, and identifies a user who currently exists and is active. The identity used for the request SHALL be the user's current stored username, not the username in the token.

#### Scenario: Missing, malformed, or expired token
- **WHEN** a protected route is requested without a bearer token, or with one that is malformed, expired, or signed with another secret
- **THEN** the response status is 401

#### Scenario: User disabled or deleted after token issue
- **WHEN** a protected route is requested with an unexpired token whose user no longer exists or is no longer active
- **THEN** the response status is 401

#### Scenario: Username changed after token issue
- **WHEN** a protected route is requested with an unexpired token issued before the user changed their username
- **THEN** the request is authorized
