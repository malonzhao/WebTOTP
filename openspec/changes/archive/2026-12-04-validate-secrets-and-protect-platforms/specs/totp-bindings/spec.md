# Spec Delta

## RENAMED Requirements

- FROM: `### Requirement: Secret decoding matches earlier releases`
- TO: `### Requirement: Stored secrets decode leniently`

## MODIFIED Requirements

### Requirement: Create binding
The system SHALL accept `POST /api/user-platforms` with `platformId`, `accountName`, and `secret`, SHALL normalize and validate the secret as described in "Secret input is validated", SHALL store the normalized secret in encrypted form for the authenticated user, and SHALL respond with status 201 and the binding including its `platform`. A user SHALL NOT hold two bindings with the same platform and account name.

#### Scenario: New binding
- **WHEN** an authenticated user posts an existing platform id, an account name, and a valid secret
- **THEN** the response status is 201 and the body contains `id`, `userId`, `platformId`, `accountName`, `createdAt`, `updatedAt`, and the nested `platform`, and no `encryptedSecret`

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
The system SHALL respond to `GET /api/user-platforms` with status 200 and a body containing `data`, `total`, and `hasMore`, restricted to the authenticated user's bindings and ordered from newest to oldest by creation time, without `encryptedSecret`. `page` SHALL default to 1 and `limit` to 20. A non-empty `search` value, trimmed and limited to 200 characters, SHALL restrict both `data` and `total` to bindings whose account name or platform name contains it literally, ignoring ASCII letter case.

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

#### Scenario: Search characters are literal
- **WHEN** a user with bindings named `my_name` and `myXname` requests the list with `search=my_name`, and then with `search=%`
- **THEN** the first result contains only `my_name`, and the second contains only bindings whose names contain `%`

### Requirement: Secrets encrypted at rest in the established format
The system SHALL store each secret encrypted with AES-256-GCM under a key formed by the UTF-8 bytes of `ENCRYPTION_KEY`, using a fresh random 12-byte nonce per encryption, serialized as lowercase hexadecimal `nonce:ciphertext:tag`. Secrets encrypted by v1.1.0 or v1.2.0 under the same key SHALL decrypt to the same plaintext, and secrets encrypted by this system SHALL be decryptable by those releases.

#### Scenario: Binding stored by an earlier release
- **WHEN** a code is requested for a binding whose secret was encrypted by v1.1.0 under the same `ENCRYPTION_KEY`
- **THEN** the code equals the one v1.1.0 produces for the same instant

#### Scenario: Stored value is not the plaintext
- **WHEN** a binding is created
- **THEN** the stored `encryptedSecret` consists of three colon-separated hexadecimal parts and does not contain the supplied secret, and no API response contains it

#### Scenario: Secret cannot be decrypted
- **WHEN** a single code is requested for a binding whose stored secret does not decrypt under the configured `ENCRYPTION_KEY`
- **THEN** the response status is 500 and no code is returned

### Requirement: Stored secrets decode leniently
The system SHALL decode stored secrets as Base32 with the tolerance of earlier releases: letter case is ignored, `=` padding is optional, `0` is read as `O`, and `1` is read as `I`. Whitespace and hyphens SHALL be skipped. For a stored secret of other ASCII characters, the generated code SHALL equal the code earlier releases generate for the same instant.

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
- **WHEN** a code is generated for a stored secret `JBSW Y3DP EHPK 3PXP` or `JBSW-Y3DP-EHPK-3PXP` at Unix time 1700000000
- **THEN** the code is `324550`, the same as for `JBSWY3DPEHPK3PXP`

## ADDED Requirements

### Requirement: Secret input is validated
Before storing a new secret, the system SHALL remove whitespace and hyphens, convert letters to upper case, and drop trailing `=`. It SHALL reject the request with status 400 and a message naming `secret` unless the result has 16 to 256 characters, all from `A`–`Z` and `2`–`7`. A value starting with `otpauth://` SHALL be rejected with a message asking for the secret itself.

#### Scenario: Grouped lowercase secret
- **WHEN** a user creates a binding with the secret `jbsw y3dp ehpk 3pxp`
- **THEN** the binding is created, its stored secret decrypts to `JBSWY3DPEHPK3PXP`, and its code at Unix time 1700000000 is `324550`

#### Scenario: Characters outside Base32
- **WHEN** a user creates a binding with a secret containing `8`, `9`, `0`, or `1`
- **THEN** the response status is 400 and no binding is created

#### Scenario: Pasted URI
- **WHEN** a user creates a binding with `otpauth://totp/GitHub:alice?secret=JBSWY3DPEHPK3PXP`
- **THEN** the response status is 400, the message asks for the secret instead of the URI, and no binding is created

#### Scenario: Too short
- **WHEN** a user creates a binding with the secret `JBSWY3DP`
- **THEN** the response status is 400 and no binding is created
