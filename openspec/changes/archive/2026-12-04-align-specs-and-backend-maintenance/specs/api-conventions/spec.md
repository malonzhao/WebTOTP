# Spec Delta

## MODIFIED Requirements

### Requirement: API routes live under the /api prefix
The system SHALL serve every API route under the path prefix `/api` and SHALL exchange request and response bodies as JSON. A request to a route that reads a JSON body, with a non-empty body whose `Content-Type` is not `application/json` (optionally with parameters, or a `+json` media type), SHALL be rejected with status 415 without changing stored data.

#### Scenario: Route under the prefix
- **WHEN** a client posts valid credentials to `/api/auth/login`
- **THEN** the login is processed and the response has a JSON body

#### Scenario: Unknown API route
- **WHEN** a client requests a path under `/api` that matches no route
- **THEN** the response status is 404 with a JSON error body, not the web app's HTML page

#### Scenario: Form-encoded body
- **WHEN** a client posts `refreshToken=...` as `application/x-www-form-urlencoded` to the logout endpoint, or renames a platform with a form-encoded body
- **THEN** the response status is 415 with a JSON error body, and nothing changes

#### Scenario: Body without a content type
- **WHEN** a client posts a JSON text without a `Content-Type` header
- **THEN** the response status is 415

### Requirement: Language of login and refresh errors
The system SHALL choose the language of three error messages from the `Accept-Language` header among `en`, `zh-CN`, and `zh-TW`: invalid credentials and too many attempts on login, and the invalid token. The highest-priority entry that equals a supported language wins, otherwise the highest-priority entry whose primary subtag equals a supported language, otherwise `en`. All other error messages SHALL be in English.

#### Scenario: Simplified Chinese preferred
- **WHEN** a login fails with `Accept-Language: zh-CN,zh;q=0.9,en;q=0.8`
- **THEN** the `message` is the Simplified Chinese text for invalid credentials

#### Scenario: Unsupported language
- **WHEN** a login fails with `Accept-Language: fr-FR`
- **THEN** the `message` is the English text for invalid credentials

#### Scenario: Regional English variant
- **WHEN** a login fails with `Accept-Language: en-US`
- **THEN** the `message` is the English text for invalid credentials

#### Scenario: Throttled login
- **WHEN** a login is throttled with `Accept-Language: zh-TW`
- **THEN** the response status is 429 and the `message` is the Traditional Chinese text for too many attempts

#### Scenario: Password change after the session ended
- **WHEN** a password change with `Accept-Language: zh-CN` fails with 401 because the user's session ended while the request was processed
- **THEN** the `message` is the Simplified Chinese text for an invalid token

#### Scenario: Validation error of a login
- **WHEN** a login body without `password` is posted with `Accept-Language: zh-CN`
- **THEN** the response status is 400 and the `message` is in English

### Requirement: Requests that succeeded in earlier releases keep succeeding
The system SHALL NOT reject, on grounds of value format, any request that earlier releases accepted, except a non-empty body whose content type is not JSON, as described in "API routes live under the /api prefix". In particular, the system SHALL NOT enforce username character rules, password strength rules, or non-empty string values beyond the presence and JSON type of required fields. Pagination values are governed by the malformed-request requirement above.

#### Scenario: Password that does not meet a strength rule
- **WHEN** an authenticated user changes their password to a value without digits or special characters, with a matching confirmation and the correct current password
- **THEN** the response status is 200

#### Scenario: Login with a short password
- **WHEN** a user whose stored password is shorter than 8 characters logs in with it
- **THEN** the login succeeds
