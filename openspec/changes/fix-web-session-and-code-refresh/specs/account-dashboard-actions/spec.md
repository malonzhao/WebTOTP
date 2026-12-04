# Spec Delta

## MODIFIED Requirements

### Requirement: Refresh all loaded codes
Activating "Refresh all codes" SHALL request code refresh, as one action, for every account currently loaded on the dashboard, including accounts appended by "Load more". The existing refresh rules SHALL apply: a code within its validity window SHALL NOT be replaced, and overlapping requests SHALL be shared. Activation SHALL NOT wait for the back-off that follows a failed refresh. A failed refresh SHALL keep the existing error message and automatic retry back-off.

#### Scenario: Expired codes refresh together
- **GIVEN** several loaded accounts whose codes have expired or failed to load
- **WHEN** the user activates "Refresh all codes"
- **THEN** new codes are requested for those accounts and shown on their cards with a new countdown

#### Scenario: Valid codes are left unchanged
- **GIVEN** every loaded account shows a code within its validity window
- **WHEN** the user activates "Refresh all codes"
- **THEN** no code request is sent and every displayed code and countdown stays unchanged

#### Scenario: Accounts from later pages are included
- **GIVEN** the user has loaded a second page with "Load more" and a code on that page has expired
- **WHEN** the user activates "Refresh all codes"
- **THEN** the expired code on the second page is included in the refresh

#### Scenario: Refresh failure keeps existing handling
- **WHEN** a refresh triggered by "Refresh all codes" fails
- **THEN** the existing code-generation error is shown and automatic retry follows the existing back-off

#### Scenario: Activation during the back-off
- **GIVEN** a code refresh failed and automatic retries are waiting for the back-off to end
- **WHEN** the user activates "Refresh all codes"
- **THEN** codes are requested immediately for the loaded accounts that have no valid code

#### Scenario: Undecryptable accounts are not requested
- **GIVEN** the server reported a loaded account as undecryptable and its card shows it as unavailable
- **WHEN** the user activates "Refresh all codes"
- **THEN** no code is requested for that account until the account list reloads
