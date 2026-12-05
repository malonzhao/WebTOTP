# Spec Delta

## ADDED Requirements

### Requirement: Update own binding
The system SHALL accept `PATCH /api/user-platforms/{id}` with an optional string `accountName` and an optional string `platformId`. It SHALL apply the given fields to the binding when it belongs to the authenticated user, keep its secret and `createdAt`, set `updatedAt`, and respond with status 200 and the binding including its `platform`, without `encryptedSecret`. A body with neither field SHALL return the binding unchanged with status 200.

#### Scenario: Rename the account
- **WHEN** an authenticated user patches their binding with a new `accountName`
- **THEN** the response status is 200, the body shows the new account name with the same `id`, `platformId`, and `createdAt`, and a later `updatedAt`

#### Scenario: Move to another platform
- **WHEN** an authenticated user patches their binding with the id of another existing platform
- **THEN** the response status is 200 and the body's `platformId` and nested `platform` are the new platform

#### Scenario: Codes are unchanged
- **WHEN** a binding's account name and platform are changed
- **THEN** the code generated for it at the same instant is the same as before the change

#### Scenario: Empty body
- **WHEN** an authenticated user patches their binding with `{}`
- **THEN** the response status is 200, the binding is returned, and its `updatedAt` is unchanged

### Requirement: Binding updates are validated
A binding update SHALL respond with status 400 when `accountName` or `platformId` is present but not a string, 404 when the binding or the given platform does not exist, 403 when the binding belongs to another user, and 409 when the user already has another binding with the resulting platform and account name. A rejected update SHALL NOT change the binding.

#### Scenario: Non-string field
- **WHEN** a user patches their binding with `{"accountName": 5}`
- **THEN** the response status is 400 and the binding is unchanged

#### Scenario: Unknown platform
- **WHEN** a user patches their binding with a `platformId` that does not exist
- **THEN** the response status is 404 and the binding is unchanged

#### Scenario: Another user's binding
- **WHEN** a user patches a binding that belongs to another user
- **THEN** the response status is 403 and the binding is unchanged

#### Scenario: Unknown binding
- **WHEN** a user patches an id that does not exist
- **THEN** the response status is 404

#### Scenario: Clash with another own binding
- **WHEN** a user has bindings `GitHub / alice` and `GitHub / bob` and patches the second with `accountName` `alice`
- **THEN** the response status is 409 and the second binding is still `bob`

#### Scenario: Unchanged values are not a clash
- **WHEN** a user patches their binding with its current `accountName` and `platformId`
- **THEN** the response status is 200

#### Scenario: Secret field is ignored
- **WHEN** a user patches their binding with a `secret` field
- **THEN** the stored secret is unchanged and the codes stay the same
