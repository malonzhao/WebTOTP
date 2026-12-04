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
- **WHEN** a user logs in a second time, including within the same second as the first login
- **THEN** the refresh token issued by the first login is no longer accepted by the refresh endpoint

### Requirement: Password hashes from earlier releases remain valid
The system SHALL verify passwords against bcrypt hashes stored by v1.1.0, v1.2.0, or this system, and SHALL store new password hashes as bcrypt with cost 12, a format those releases can verify. After a successful login against a hash with a lower cost, the system SHALL replace the stored hash with a cost-12 hash of the same password.

#### Scenario: Login against an existing hash
- **WHEN** a user whose password hash was written by v1.1.0 logs in with the correct password
- **THEN** the login succeeds

#### Scenario: Hash upgraded on login
- **WHEN** a user whose stored hash has cost 10 logs in with the correct password
- **THEN** the login succeeds and the stored hash afterwards has cost 12 and still verifies the same password

### Requirement: Token format and lifetime
The system SHALL issue access and refresh tokens as HS256-signed JWTs carrying the user id as `sub`, the username as `username`, a token type `typ` of `access` or `refresh`, a random unique `jti`, and the user's current session version as `sv`. Access tokens SHALL be signed with `JWT_SECRET` and expire after `JWT_EXPIRES_IN` (default 1800 seconds). Refresh tokens SHALL be signed with the refresh key and expire after 7 days. A token SHALL be accepted only for the purpose its `typ` names.

#### Scenario: Default access token lifetime
- **WHEN** `JWT_EXPIRES_IN` is not set and a user logs in
- **THEN** the access token expires 1800 seconds after it was issued

#### Scenario: Configured access token lifetime
- **WHEN** `JWT_EXPIRES_IN` is `1800s`, `30m`, `2h`, or `7d` and a user logs in
- **THEN** the access token expires after the configured duration

#### Scenario: Two logins in the same second
- **WHEN** a user logs in twice within the same second
- **THEN** the two refresh tokens differ, and the two access tokens differ

#### Scenario: Refresh token used as a bearer token
- **WHEN** a client sends a valid, unexpired refresh token in the `Authorization` header of a protected route, even when both JWT secrets are equal
- **THEN** the response status is 401

#### Scenario: Tokens issued by an earlier release
- **WHEN** a client presents an unexpired access or refresh token issued by v1.2.0 or earlier with the same secrets
- **THEN** the token is rejected with status 401, and the client can sign in again with the user's password

### Requirement: Refresh token rotation
The system SHALL accept `POST /api/auth/refresh` with a JSON body containing `refreshToken`, and SHALL respond with status 200 and a new `accessToken` and `refreshToken` only when the token is a refresh token with a valid signature, is unexpired, carries the user's current session version, belongs to an active user, and equals the refresh token stored for that user. The new refresh token SHALL replace the stored one, and the posted token SHALL no longer be accepted.

#### Scenario: Valid refresh
- **WHEN** a client posts the refresh token currently stored for an active user
- **THEN** the response status is 200 with a new token pair, and the posted refresh token is no longer accepted

#### Scenario: Concurrent use of one refresh token
- **WHEN** several requests post the same stored refresh token at once
- **THEN** exactly one response has status 200 and the others have status 401

#### Scenario: Refresh in the second of issuance
- **WHEN** a client posts a refresh token within the same second in which it was issued
- **THEN** the response status is 200, the returned refresh token differs from the posted one, and the posted one is no longer accepted

#### Scenario: Invalid, expired, superseded, or missing refresh token
- **WHEN** a client posts a refresh token that is malformed, expired, signed with another key, an access token, different from the stored one, or omits the field
- **THEN** the response status is 401 and the stored refresh token is unchanged

#### Scenario: Disabled user
- **WHEN** a client posts a valid refresh token belonging to a user whose account is not active
- **THEN** the response status is 401 and no token is issued

### Requirement: Logout
The system SHALL accept `POST /api/auth/logout` with a JSON body containing `refreshToken`, and SHALL respond with status 200 and an empty body whether or not the token is valid. When the posted token is a valid refresh token equal to the one stored for its user, the system SHALL clear the stored refresh token and SHALL end every session of that user, so that access tokens issued before the logout are rejected.

#### Scenario: Logout with a valid refresh token
- **WHEN** a client posts the refresh token currently stored for a user to the logout endpoint
- **THEN** the response status is 200, that user's stored refresh token is cleared, and an access token issued before the logout is rejected with status 401 on a protected route

#### Scenario: Logout with a superseded refresh token
- **WHEN** a client posts a validly signed, unexpired refresh token that is no longer the one stored for its user
- **THEN** the response status is 200 and the stored refresh token and existing sessions are unchanged

#### Scenario: Logout with an invalid or missing token
- **WHEN** a client posts an invalid refresh token or omits it
- **THEN** the response status is 200 and no stored data changes

### Requirement: Bearer protection of API routes
The system SHALL require an `Authorization: Bearer <access token>` header on every API route except login, refresh, and logout. A request SHALL be authorized only when the token is an access token with a valid signature, is unexpired, carries the user's current session version, and identifies a user who currently exists and is active. The identity used for the request SHALL be the user's current stored username, not the username in the token.

#### Scenario: Missing, malformed, or expired token
- **WHEN** a protected route is requested without a bearer token, or with one that is malformed, expired, or signed with another secret
- **THEN** the response status is 401

#### Scenario: User disabled or deleted after token issue
- **WHEN** a protected route is requested with an unexpired token whose user no longer exists or is no longer active
- **THEN** the response status is 401

#### Scenario: Username changed after token issue
- **WHEN** a protected route is requested with an unexpired token issued before the user changed their username
- **THEN** the request is authorized

#### Scenario: Session ended after token issue
- **WHEN** a protected route is requested with an unexpired access token issued before the user changed their password or logged out
- **THEN** the response status is 401

### Requirement: Login attempts are throttled
The system SHALL count failed logins per client address and per username. After 10 failures from one address within 15 minutes, or 5 consecutive failures for one username, it SHALL answer logins from that address or for that username with 429 and `Retry-After` until a backoff ends. The backoff SHALL start at 30 seconds, double with each later failure, and not exceed 15 minutes. A successful login SHALL reset both counters.

#### Scenario: Repeated wrong passwords for one username
- **WHEN** a client posts 5 wrong passwords for `admin` and then posts the correct password within 30 seconds
- **THEN** the sixth response status is 429 with a `Retry-After` header, and no token is issued

#### Scenario: Backoff ends
- **WHEN** the backoff period of a throttled username has passed and the correct password is posted
- **THEN** the response status is 200 and the username's failure count is reset

#### Scenario: Many usernames from one address
- **WHEN** one client address posts wrong passwords for 10 different usernames within 15 minutes
- **THEN** its next login attempt receives status 429, while a login from a different address for an unthrottled username is processed normally

### Requirement: Failed logins are logged
The system SHALL write one structured warning log entry for each failed or throttled login, containing the submitted username, the client address as determined by the trusted-proxy rules, and the reason (`unknown_user`, `disabled`, `wrong_password`, or `throttled`), and SHALL NOT log the submitted password. A submitted username longer than 128 bytes SHALL be logged as its longest prefix of at most 128 bytes that ends at a character boundary, and the entry SHALL mark it as truncated.

#### Scenario: Wrong password
- **WHEN** a login fails because the password does not match
- **THEN** the log contains one warning entry with the username, the client address, and reason `wrong_password`, and does not contain the password

#### Scenario: Overlong username
- **WHEN** a login fails for a submitted username of 50,000 bytes
- **THEN** the log entry contains at most the first 128 bytes of the username, ending at a character boundary, and `username_truncated=true`

### Requirement: Login timing does not reveal account existence
The system SHALL perform a password-hash comparison of the configured cost for every login request that passes body validation and is not throttled, including requests for unknown or disabled users.

#### Scenario: Unknown username
- **WHEN** a client posts a login for a username that does not exist
- **THEN** the system performs one bcrypt comparison at cost 12 before responding with status 401
