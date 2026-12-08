# Spec Delta

## ADDED Requirements

### Requirement: Secondary password storage
The system SHALL store a user's secondary password only as a bcrypt hash with cost 12 in a nullable `secondaryPassword` column of `users`, NULL when none is set. At startup it SHALL add that column to a database that lacks it without changing any other value, including stored refresh tokens. Setting, changing, or clearing a secondary password SHALL set the user's `updatedAt`.

#### Scenario: Upgrade from the previous version
- **WHEN** the server starts on a database last used by the previous version of this system and stops without receiving requests
- **THEN** `users` has a `secondaryPassword` column that is NULL for every user, every other value of `users` is unchanged, and existing sessions stay valid

#### Scenario: Stored value is not the plaintext
- **WHEN** a user sets the secondary password `Second-123`
- **THEN** the stored `secondaryPassword` is a bcrypt hash of cost 12 and does not contain `Second-123`

#### Scenario: Rollback after setting a secondary password
- **WHEN** an upgraded deployment sets a secondary password and is then switched back to the v1.2.0 image with the same configuration
- **THEN** v1.2.0 starts, the user signs in with the sign-in password, and all platforms and bindings are listed with correct codes
