# Spec Delta

## RENAMED Requirements

- FROM: `### Requirement: Delete platform and its bindings`
- TO: `### Requirement: Delete a platform that no binding uses`

## MODIFIED Requirements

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
