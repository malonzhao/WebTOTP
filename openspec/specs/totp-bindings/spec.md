# totp-bindings Specification

## Purpose

Lets a user store TOTP secrets as bindings between a platform and an account name, keeps those secrets encrypted at rest, and generates the current one-time codes for them.

## Requirements

### Requirement: Create binding
The system SHALL accept `POST /api/user-platforms` with `platformId`, `accountName`, and `secret`, SHALL normalize and validate the secret as described in "Secret input is validated", SHALL store the normalized secret in encrypted form for the authenticated user, and SHALL respond with status 201 and the binding including its `platform`. A user SHALL NOT hold two bindings with the same platform and account name.

#### Scenario: New binding
- **WHEN** an authenticated user posts an existing platform id, an account name, and a valid secret
- **THEN** the response status is 201 and the body contains `id`, `userId`, `platformId`, `createdAt`, `updatedAt`, and the nested `platform`, and neither `accountName` nor `encryptedSecret`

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
The system SHALL store each secret encrypted with AES-256-GCM under a key formed by the UTF-8 bytes of `ENCRYPTION_KEY`, using a fresh random 12-byte nonce per encryption, serialized as lowercase hexadecimal `nonce:ciphertext:tag`. Secrets encrypted by v1.1.0 or v1.2.0 under the same key SHALL decrypt to the same plaintext, and secrets encrypted by this system SHALL be decryptable by those releases.

#### Scenario: Binding stored by an earlier release
- **WHEN** a code is requested for a binding whose secret was encrypted by v1.1.0 under the same `ENCRYPTION_KEY`
- **THEN** the code equals the one v1.1.0 produces for the same instant

#### Scenario: Stored value is not the plaintext
- **WHEN** a binding is created
- **THEN** the stored `encryptedSecret` consists of three colon-separated hexadecimal parts and does not contain the supplied secret, and no API response contains it

#### Scenario: Secret cannot be decrypted
- **WHEN** a binding is revealed with a valid grant and its stored secret does not decrypt under the configured `ENCRYPTION_KEY`
- **THEN** the response status is 500 and no account name or code is returned

### Requirement: Code generation algorithm
The system SHALL generate codes according to RFC 6238 with HMAC-SHA-1, a 30-second time step, and 6 decimal digits including leading zeros.

#### Scenario: Reference secret
- **WHEN** a code is generated for the secret `JBSWY3DPEHPK3PXP` at Unix time 1700000000
- **THEN** the code is `324550`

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

### Requirement: Generate codes in batch
The system SHALL accept `POST /api/user-platforms/otp/batch` with `ids`, 1 to 200 distinct non-empty strings and no other fields, and SHALL respond with 200, `items` (`id` per binding whose code is available), `unavailable` (`id` and `reason` per other id), `serverTime`, and `expiresAt`, both lists in request order. It SHALL NOT return any code. Availability SHALL be decided for the instant `serverTime`.

#### Scenario: Several own bindings
- **WHEN** an authenticated user posts the ids of three of their bindings
- **THEN** the response status is 200, `items` has three entries with only an `id` each in the posted order, `unavailable` is empty, and the body contains no code

#### Scenario: Any id unknown or foreign
- **WHEN** the posted ids are two of the user's bindings, one id that does not exist, and one id of another user's binding
- **THEN** the response status is 200, `items` holds the two own bindings, and `unavailable` lists the other two ids with reason `not_found`, without revealing that one of them exists

#### Scenario: Secret that does not decrypt
- **WHEN** the posted ids include an own binding whose stored secret does not decrypt under the configured `ENCRYPTION_KEY`
- **THEN** the response status is 200, that id is listed in `unavailable` with reason `undecryptable`, and the other ids are in `items`

#### Scenario: Invalid id list
- **WHEN** `ids` is missing, empty, longer than 200, contains duplicates, contains an empty or non-string entry, or the body has another field
- **THEN** the response status is 400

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

### Requirement: Update own binding
The system SHALL accept `PATCH /api/user-platforms/{id}` with an optional string `accountName` and an optional string `platformId`. It SHALL apply the given fields to the binding when it belongs to the authenticated user, keep its secret and `createdAt`, set `updatedAt`, and respond with status 200 and the binding including its `platform`, without `encryptedSecret`. A body with neither field SHALL return the binding unchanged with status 200.

#### Scenario: Rename the account
- **WHEN** an authenticated user patches their binding with a new `accountName`
- **THEN** the response status is 200, the body has the same `id`, `platformId`, and `createdAt`, a later `updatedAt`, and no `accountName`, and revealing the binding returns the new account name

#### Scenario: Move to another platform
- **WHEN** an authenticated user patches their binding with the id of another existing platform
- **THEN** the response status is 200 and the body's `platformId` and nested `platform` are the new platform

#### Scenario: Codes are unchanged
- **WHEN** a binding's account name and platform are changed
- **THEN** the code revealed for it at the same instant is the same as before the change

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

### Requirement: Binding responses omit account names
No binding response SHALL contain the account name: the list, a created binding, and an updated binding SHALL have no `accountName` field. Only a reveal as described in "Reveal one binding with a grant" SHALL return it.

#### Scenario: No account names in the list
- **WHEN** a user with the binding `GitHub / alice@example.com` requests the list, including with `search=alice`
- **THEN** the binding is listed, the response body does not contain `alice@example.com`, and no entry has an `accountName` field

#### Scenario: Created and updated bindings
- **WHEN** a user creates the binding `GitHub / alice` and then renames it to `alice2`
- **THEN** neither response contains `alice` or `alice2`

### Requirement: Reveal one binding with a grant
The system SHALL accept `POST /api/user-platforms/{id}/reveal` with `grant` and `purpose` (`show` or `copy`) and no other fields. For a valid grant and an own binding it SHALL respond with 200 and `accountName`, `token`, `serverTime`, and `expiresAt`, with `serverTime` and `expiresAt` as in batch codes. Without a secondary password it SHALL respond with 409.

#### Scenario: Reveal with a reveal grant
- **WHEN** a user verifies their secondary password and posts the returned grant with purpose `copy` for their binding `GitHub / alice`
- **THEN** the response status is 200 with `accountName` `alice`, a 6-digit `token` valid at `serverTime`, and `expiresAt` the end of that 30-second step

#### Scenario: No secondary password
- **WHEN** a user without a secondary password posts any grant
- **THEN** the response status is 409 and no account name or code is returned

#### Scenario: Unknown or foreign binding
- **WHEN** a user posts a valid grant for an id that does not exist or that belongs to another user
- **THEN** the response status is 404 in both cases

#### Scenario: Invalid body
- **WHEN** `grant` is missing or not a string, `purpose` is neither `show` nor `copy`, or the body has another field
- **THEN** the response status is 400

### Requirement: Card grants keep a shown card current
A reveal with purpose `show` and a reveal grant SHALL also return `cardGrant` and `cardGrantExpiresAt`, 5 minutes after the request. A card grant SHALL be accepted as `grant` only for its binding and only until it expires, SHALL NOT yield another card grant, and SHALL keep its original expiry.

#### Scenario: Card grant outlives the window
- **WHEN** a card is shown with a reveal grant 4 minutes after verification, and its card grant is posted 3 minutes later
- **THEN** the response status is 200 with the current code, although the reveal grant has expired

#### Scenario: Card grant for another binding
- **WHEN** a card grant of binding A is posted for binding B
- **THEN** the response status is 403

#### Scenario: No extension
- **WHEN** a card grant is posted with purpose `show`
- **THEN** the response has no new `cardGrant`, and the card grant stops working 5 minutes after it was issued

### Requirement: Grants expire and are revoked
A reveal grant SHALL be accepted for 5 minutes after verification and a card grant for 5 minutes after it was issued. Either SHALL be rejected with 403, without counting toward secondary-password throttling, when expired, malformed, signed for another user, issued before the user signed out or changed the sign-in password, or issued under an earlier secondary password. While no secondary password is set, a reveal answers 409 instead.

#### Scenario: Secondary password cleared
- **WHEN** a user verifies, clears the secondary password, and posts the earlier grant
- **THEN** the response status is 409

#### Scenario: Secondary password cleared and set again
- **WHEN** a user verifies, clears the secondary password, sets a new one, and posts the earlier grant
- **THEN** the response status is 403

#### Scenario: Expired grant
- **WHEN** a reveal grant is posted 5 minutes and 1 second after verification
- **THEN** the response status is 403

#### Scenario: Secondary password changed
- **WHEN** a user verifies, then changes their secondary password, and posts the earlier grant
- **THEN** the response status is 403

#### Scenario: Signed out
- **WHEN** a user verifies, signs out, signs in again, and posts the earlier grant
- **THEN** the response status is 403

#### Scenario: Forged or foreign grant
- **WHEN** a user posts a tampered grant or a grant issued to another user
- **THEN** the response status is 403, and repeating it more than 5 times does not throttle the user's secondary-password checks

### Requirement: Reveals are logged
The system SHALL write one structured info log entry for each successful reveal, with the user id, the binding id, the purpose, and the client address as determined by the trusted-proxy rules, and SHALL NOT log the account name, the code, or the grant.

#### Scenario: Copy is logged
- **WHEN** a user reveals a binding with purpose `copy`
- **THEN** the log contains one info entry with the user id, the binding id, `copy`, and the client address, and contains neither the account name nor the code
