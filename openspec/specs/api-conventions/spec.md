# api-conventions Specification

## Purpose

Defines the rules shared by every API route: where the API lives, how errors and malformed requests are reported, how timestamps are written, and which response headers clients can rely on.

## Requirements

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

### Requirement: Error response shape
The system SHALL report every API error with a JSON body containing a numeric `statusCode` equal to the HTTP status and a `message` that is a string or a list of strings. Responses for unexpected failures SHALL use status 500 and SHALL NOT include internal details such as stack traces, SQL text, or key material.

#### Scenario: Business error
- **WHEN** a request fails with a conflict, such as creating a platform with an existing name
- **THEN** the body contains `statusCode` 409 and a human-readable `message`

#### Scenario: Unexpected failure
- **WHEN** an API request fails for a reason the system did not anticipate
- **THEN** the response status is 500 and the body contains `statusCode` 500 and a generic `message`

### Requirement: Malformed requests are rejected with status 400
The system SHALL respond with status 400 when a request body is not valid JSON, when a field the route requires is absent or is not of the expected JSON type, or when `page` or `limit` is present but is not a positive integer, or when `limit` is greater than 100. A rejected request SHALL NOT change stored data. The refresh and logout routes are exceptions for a missing or non-string `refreshToken`: refresh answers 401 and logout answers 200, as described by user-auth.

#### Scenario: Body is not valid JSON
- **WHEN** a client posts a body that is not valid JSON to a route that reads a body
- **THEN** the response status is 400

#### Scenario: Required field missing or wrongly typed
- **WHEN** a client posts a login body without `password`, or with a numeric `username`
- **THEN** the response status is 400

#### Scenario: Invalid pagination value
- **WHEN** a client requests a list with `page=abc`, `limit=0`, or `limit=101`
- **THEN** the response status is 400

#### Scenario: Largest page size
- **WHEN** a client requests a list with `limit=100`
- **THEN** the request is processed and returns at most 100 items

#### Scenario: Pagination value with a numeric prefix
- **WHEN** a client requests a list with `page=1.5` or `page=2abc`, which v1.1.0 read as 1 and 2
- **THEN** the response status is 400

#### Scenario: Refresh without a token field
- **WHEN** a client posts `{}` to the refresh endpoint
- **THEN** the response status is 401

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

### Requirement: Timestamp format in responses
The system SHALL write every `createdAt` and `updatedAt` value in API responses as an ISO 8601 UTC string with millisecond precision and a `Z` suffix.

#### Scenario: Timestamp of a stored record
- **WHEN** a record whose stored creation time is Unix millisecond 1763629534111 is returned by the API
- **THEN** its `createdAt` is `2025-11-20T09:05:34.111Z`

### Requirement: API response headers
The system SHALL send on API responses the security headers that v1.1.0 sent, except that framing SHALL be refused entirely, and SHALL NOT disclose the server implementation in a response header.

#### Scenario: Security headers present
- **WHEN** a client receives any API response
- **THEN** it includes `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, and a `Content-Security-Policy` containing `frame-ancestors 'none'`

#### Scenario: No implementation disclosure
- **WHEN** a client receives any API response
- **THEN** it has no `X-Powered-By` header

### Requirement: Cross-origin access for a configured frontend origin
The system SHALL allow credentialed cross-origin API requests from the origin given by `FRONTEND_URL`, defaulting to `http://localhost:5173`, and SHALL NOT grant cross-origin access to any other origin.

#### Scenario: Configured origin
- **WHEN** `FRONTEND_URL` is `https://totp.example.com` and a browser sends a preflight request from that origin
- **THEN** the response allows that origin with credentials

#### Scenario: Other origin
- **WHEN** a browser sends an API request from an origin other than the configured one
- **THEN** the response does not name that origin in `Access-Control-Allow-Origin`
