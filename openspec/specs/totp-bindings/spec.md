# totp-bindings Specification

## Purpose

Lets a user store TOTP secrets as bindings between a platform and an account name, keeps those secrets encrypted at rest, and generates the current one-time codes for them.

## Requirements

### Requirement: Create binding
The system SHALL accept `POST /api/user-platforms` with `platformId`, `accountName`, and `secret`, SHALL store the secret exactly as supplied in encrypted form for the authenticated user, and SHALL respond with status 201 and the binding including its `platform`. A user SHALL NOT hold two bindings with the same platform and account name.

#### Scenario: New binding
- **WHEN** an authenticated user posts an existing platform id, an account name, and a secret
- **THEN** the response status is 201 and the body contains `id`, `userId`, `platformId`, `accountName`, `encryptedSecret`, `createdAt`, `updatedAt`, and the nested `platform`

#### Scenario: Duplicate platform and account name for the same user
- **WHEN** an authenticated user posts a platform id and account name they already have a binding for
- **THEN** the response status is 409 and no binding is created

#### Scenario: Same platform and account name for different users
- **WHEN** two different users each post the same platform id and account name
- **THEN** both requests succeed with status 201

#### Scenario: Unknown platform
- **WHEN** an authenticated user posts a platform id that does not exist
- **THEN** the response status is 404 and no binding is created

### Requirement: List own bindings with search and pagination
The system SHALL respond to `GET /api/user-platforms` with status 200 and a body containing `data`, `total`, and `hasMore`, restricted to the authenticated user's bindings and ordered from newest to oldest by creation time. `page` SHALL default to 1 and `limit` to 20. A non-empty `search` value, trimmed and limited to 200 characters, SHALL restrict both `data` and `total` to bindings whose account name or platform name contains it, ignoring ASCII letter case.

#### Scenario: Only own bindings
- **WHEN** two users each have bindings and one of them requests the list
- **THEN** `data` and `total` cover only that user's bindings

#### Scenario: Pagination flags
- **WHEN** a user with 25 bindings requests the list without query parameters
- **THEN** `data` contains the 20 newest bindings, `total` is 25, and `hasMore` is true

#### Scenario: Last page
- **WHEN** a user with 25 bindings requests `page=2&limit=20`
- **THEN** `data` contains the 5 oldest bindings, `total` is 25, and `hasMore` is false

#### Scenario: Search by account or platform name
- **WHEN** a user requests the list with `search=git`
- **THEN** `data` and `total` cover exactly that user's bindings whose account name or platform name contains `git` in any letter case

### Requirement: Delete own binding
The system SHALL accept `DELETE /api/user-platforms/{id}`, SHALL delete the binding when it belongs to the authenticated user, and SHALL respond with status 204 and an empty body.

#### Scenario: Delete own binding
- **WHEN** an authenticated user deletes one of their bindings
- **THEN** the response status is 204 and the binding no longer appears in their list

#### Scenario: Unknown binding
- **WHEN** an authenticated user deletes an id that does not exist
- **THEN** the response status is 404

#### Scenario: Binding of another user
- **WHEN** an authenticated user deletes a binding that belongs to another user
- **THEN** the response status is 403 and the binding remains

### Requirement: Secrets encrypted at rest in the established format
The system SHALL store each secret encrypted with AES-256-GCM under a key formed by the UTF-8 bytes of `ENCRYPTION_KEY`, using a fresh random 12-byte nonce per encryption, serialized as lowercase hexadecimal `nonce:ciphertext:tag`. Secrets encrypted by earlier releases under the same key SHALL decrypt to the same plaintext, and secrets encrypted by this system SHALL be decryptable by earlier releases.

#### Scenario: Binding stored by an earlier release
- **WHEN** a code is requested for a binding whose secret was encrypted by an earlier release under the same `ENCRYPTION_KEY`
- **THEN** the code equals the one the earlier release produces for the same instant

#### Scenario: Stored value is not the plaintext
- **WHEN** a binding is created
- **THEN** the stored and returned `encryptedSecret` consists of three colon-separated hexadecimal parts and does not contain the supplied secret

#### Scenario: Secret cannot be decrypted
- **WHEN** a code is requested for a binding whose stored secret does not decrypt under the configured `ENCRYPTION_KEY`
- **THEN** the response status is 500 and no code is returned

### Requirement: Code generation algorithm
The system SHALL generate codes according to RFC 6238 with HMAC-SHA-1, a 30-second time step, and 6 decimal digits including leading zeros.

#### Scenario: Reference secret
- **WHEN** a code is generated for the secret `JBSWY3DPEHPK3PXP` at Unix time 1700000000
- **THEN** the code is `324550`

### Requirement: Secret decoding matches earlier releases
The system SHALL decode stored secrets as Base32 with the same tolerance as earlier releases: letter case is ignored, `=` padding is optional, `0` is read as `O`, and `1` is read as `I`. For any stored secret made of ASCII characters, the generated code SHALL equal the code earlier releases generate for the same instant.

#### Scenario: Lowercase secret
- **WHEN** a code is generated for `jbswy3dpehpk3pxp` at Unix time 1700000000
- **THEN** the code is `324550`

#### Scenario: Unpadded and padded secrets agree
- **WHEN** codes are generated for `JBSWY3DPEHPK3PXPJBSWY3DPEH` and for the same value followed by `======` at Unix time 1700000000
- **THEN** both codes are `619733`

#### Scenario: Digit one read as the letter I
- **WHEN** codes are generated for `JBSWY3DPEHPK3PX1` and `JBSWY3DPEHPK3PXI` at Unix time 1700000000
- **THEN** both codes are `582125`

#### Scenario: Secret containing spaces
- **WHEN** a code is generated for `JBSW Y3DP EHPK 3PXP` at Unix time 1700000000
- **THEN** the code is `035672`, as in earlier releases

### Requirement: Generate a single code
The system SHALL accept `POST /api/user-platforms/{id}/otp` for a binding of the authenticated user and SHALL respond with status 200 and `token`, `expiresIn`, `serverTime`, and `expiresAt`, where `serverTime` and `expiresAt` are Unix milliseconds, `expiresAt` is the end of the current 30-second step, and `expiresIn` is the remaining whole seconds rounded up.

#### Scenario: Own binding
- **WHEN** an authenticated user requests a code for one of their bindings
- **THEN** the response status is 200, `token` has 6 digits, `expiresAt` is a multiple of 30000 greater than `serverTime`, and `expiresIn` is between 1 and 30

#### Scenario: Unknown or foreign binding
- **WHEN** an authenticated user requests a code for an id that does not exist or that belongs to another user
- **THEN** the response status is 404 or 403 respectively and no code is returned

### Requirement: Generate codes in batch
The system SHALL accept `POST /api/user-platforms/otp/batch` with `ids`, a list of 1 to 200 distinct non-empty strings and no other fields, and SHALL respond with status 200 and `items` (one `id` and `token` per requested id, in request order), `serverTime`, and `expiresAt`. All codes in one response SHALL be computed for the same instant, reported as `serverTime`.

#### Scenario: Several own bindings
- **WHEN** an authenticated user posts the ids of three of their bindings
- **THEN** the response status is 200, `items` has three entries in the posted order, and every token is the code valid at `serverTime`

#### Scenario: Any id unknown or foreign
- **WHEN** the posted ids include one that does not exist or that belongs to another user
- **THEN** the response status is 404 or 403 respectively and no code is returned for any id

#### Scenario: Invalid id list
- **WHEN** `ids` is missing, empty, longer than 200, contains duplicates, contains an empty or non-string entry, or the body has another field
- **THEN** the response status is 400 and no code is returned
