# Spec Delta

## ADDED Requirements

### Requirement: The copy button keeps focus while a code is not ready
While a card's code is temporarily not valid, its copy button SHALL look disabled, with reduced opacity, a not-allowed cursor, and no hover highlight in both themes. It SHALL ignore activation, stay focusable, and keep keyboard focus. This covers the time after a 30-second step ends until the next code arrives, a shown card's pending refresh, and codes that cannot be refreshed for now.

#### Scenario: Step ends while the copy button has focus
- **WHEN** keyboard focus is on a card's copy button and the card's 30-second step ends
- **THEN** focus stays on that copy button through the change of code, and Enter copies the new code once it is valid

#### Scenario: Activation while the code is not ready
- **WHEN** a card's code is not valid because codes cannot be refreshed, and the user presses Enter on its focused copy button
- **THEN** nothing is copied, no notice is shown, and focus stays on the copy button

#### Scenario: Code area click while the code is not ready
- **WHEN** a card's code is not valid because codes cannot be refreshed, and the user clicks its code area
- **THEN** nothing is copied and no notice is shown

#### Scenario: Disabled look without hover
- **WHEN** the pointer is over the copy button of a card whose code is not ready, in the light or the dark theme
- **THEN** the button shows reduced opacity and a not-allowed cursor and no hover background

### Requirement: An unavailable code's copy button is not focusable
When a card's code is unavailable because its secret cannot be decrypted or the binding no longer exists, its copy button SHALL look disabled and SHALL NOT receive keyboard focus.

#### Scenario: Unavailable code
- **WHEN** a card's secret cannot be decrypted and the user tabs through that card
- **THEN** focus skips its copy button
