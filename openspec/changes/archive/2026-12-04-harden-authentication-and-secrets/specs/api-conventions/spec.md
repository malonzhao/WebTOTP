# Spec Delta

## MODIFIED Requirements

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

### Requirement: API response headers
The system SHALL send on API responses the security headers that v1.1.0 sent, except that framing SHALL be refused entirely, and SHALL NOT disclose the server implementation in a response header.

#### Scenario: Security headers present
- **WHEN** a client receives any API response
- **THEN** it includes `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, and a `Content-Security-Policy` containing `frame-ancestors 'none'`

#### Scenario: No implementation disclosure
- **WHEN** a client receives any API response
- **THEN** it has no `X-Powered-By` header
