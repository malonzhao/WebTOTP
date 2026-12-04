# platform-catalog Specification

## Purpose

Maintains the list of platforms (such as GitHub or Google) that TOTP bindings refer to. The list is shared by all users of an installation.

## Requirements

### Requirement: Shared catalog for authenticated users
The system SHALL expose one platform catalog shared by all users, and SHALL allow any authenticated user to list, read, create, rename, and delete platforms. Each platform SHALL be returned with `id`, `name`, `createdAt`, and `updatedAt`.

#### Scenario: Platform created by one user is visible to another
- **WHEN** one authenticated user creates a platform and a different authenticated user lists platforms
- **THEN** the second user's list contains that platform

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

### Requirement: Read one platform
The system SHALL respond to `GET /api/platforms/{id}` with status 200 and the platform when it exists.

#### Scenario: Existing platform
- **WHEN** an authenticated user requests a platform by an existing id
- **THEN** the response status is 200 and the body is that platform

#### Scenario: Unknown platform
- **WHEN** an authenticated user requests a platform by an id that does not exist
- **THEN** the response status is 404

### Requirement: Create platform with unique name
The system SHALL accept `POST /api/platforms` with `name`, SHALL create the platform when no platform has that exact name, and SHALL respond with status 201 and the created platform.

#### Scenario: New name
- **WHEN** an authenticated user posts a name that no platform has
- **THEN** the response status is 201 and the body is the new platform

#### Scenario: Duplicate name
- **WHEN** an authenticated user posts a name that an existing platform has
- **THEN** the response status is 409 and no platform is created

### Requirement: Rename platform
The system SHALL accept `PUT /api/platforms/{id}` with an optional `name`, SHALL apply the name when no other platform has it, and SHALL respond with status 200 and the updated platform.

#### Scenario: Rename to an unused name
- **WHEN** an authenticated user renames an existing platform to a name no other platform has
- **THEN** the response status is 200 and the body shows the new name

#### Scenario: Rename to a name another platform has
- **WHEN** an authenticated user renames a platform to the name of a different platform
- **THEN** the response status is 409 and the platform keeps its name

#### Scenario: Unknown platform
- **WHEN** an authenticated user renames an id that does not exist
- **THEN** the response status is 404

### Requirement: Delete a platform that no binding uses
The system SHALL accept `DELETE /api/platforms/{id}`, SHALL delete the platform and respond with status 204 and an empty body when no binding of any user refers to it, and SHALL respond with status 409 and delete nothing while any binding refers to it. The 409 message SHALL NOT reveal how many bindings or which users refer to the platform.

#### Scenario: Delete a platform that has bindings
- **WHEN** an authenticated user deletes a platform that some user has a binding for
- **THEN** the response status is 409, the platform and every binding referring to it remain, and the message states that the platform is still in use

#### Scenario: Delete an unused platform
- **WHEN** an authenticated user deletes a platform that no binding refers to
- **THEN** the response status is 204 and the platform no longer appears in the list

#### Scenario: Unknown platform
- **WHEN** an authenticated user deletes an id that does not exist
- **THEN** the response status is 404
