# Spec Delta

## MODIFIED Requirements

### Requirement: List platforms with pagination
The system SHALL respond to `GET /api/platforms` with status 200 and a body containing `platforms` and `total`, where `platforms` is the requested page ordered from newest to oldest by the instant of creation, platforms with equal instants in insertion order, and `total` is the number of platforms in the catalog. `page` SHALL default to 1 and `limit` SHALL default to 10.

#### Scenario: Default page
- **WHEN** an authenticated user requests the list without query parameters and the catalog holds 12 platforms
- **THEN** `platforms` contains the 10 most recently created platforms and `total` is 12

#### Scenario: Later page
- **WHEN** an authenticated user requests `page=2&limit=10` and the catalog holds 12 platforms
- **THEN** `platforms` contains the 2 oldest platforms and `total` is 12

#### Scenario: Page beyond the end
- **WHEN** an authenticated user requests a page past the last platform
- **THEN** the response status is 200, `platforms` is empty, and `total` is the catalog size

#### Scenario: Default platforms of a new installation
- **WHEN** a user of a new installation lists platforms before creating any
- **THEN** the order is `GitHub`, `Google`, `Microsoft`, `Facebook`
