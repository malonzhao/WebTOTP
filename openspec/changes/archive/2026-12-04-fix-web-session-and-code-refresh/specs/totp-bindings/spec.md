# Spec Delta

## MODIFIED Requirements

### Requirement: Generate codes in batch
The system SHALL accept `POST /api/user-platforms/otp/batch` with `ids`, 1 to 200 distinct non-empty strings and no other fields, and SHALL respond with 200, `items` (`id` and `token` per available binding), `unavailable` (`id` and `reason` per other id), `serverTime`, and `expiresAt`, both lists in request order. All codes SHALL be computed for the instant `serverTime`.

#### Scenario: Several own bindings
- **WHEN** an authenticated user posts the ids of three of their bindings
- **THEN** the response status is 200, `items` has three entries in the posted order, `unavailable` is empty, and every token is the code valid at `serverTime`

#### Scenario: Any id unknown or foreign
- **WHEN** the posted ids are two of the user's bindings, one id that does not exist, and one id of another user's binding
- **THEN** the response status is 200, `items` holds the codes of the two own bindings, and `unavailable` lists the other two ids with reason `not_found`, without revealing that one of them exists

#### Scenario: Secret that does not decrypt
- **WHEN** the posted ids include an own binding whose stored secret does not decrypt under the configured `ENCRYPTION_KEY`
- **THEN** the response status is 200, that id is listed in `unavailable` with reason `undecryptable`, and the other ids have codes

#### Scenario: Invalid id list
- **WHEN** `ids` is missing, empty, longer than 200, contains duplicates, contains an empty or non-string entry, or the body has another field
- **THEN** the response status is 400 and no code is returned
