# Spec Delta

## MODIFIED Requirements

### Requirement: Referential integrity is enforced
The system SHALL enforce the foreign keys between bindings, users, and platforms on every database connection, so that a binding cannot refer to a missing user or platform. Deleting a user SHALL delete the user's bindings. A platform that bindings refer to SHALL NOT be deleted through the system, as described in platform-catalog; the schema keeps its cascade rule for earlier releases.

#### Scenario: No orphaned bindings
- **WHEN** a client asks to delete a platform that has bindings
- **THEN** the platform and its bindings remain, and the `user_platforms` table contains no row referring to a missing platform
