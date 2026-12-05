## RENAMED Requirements

- FROM: `### Requirement: Controls are named and perceivable`
- TO: `### Requirement: Controls are perceivable and keyboard-operable`

## MODIFIED Requirements

### Requirement: Controls are perceivable and keyboard-operable
In both themes, the text of enabled controls SHALL have at least 4.5:1 contrast, and their icons, borders, and focus indicators at least 3:1 against adjacent colors. The settings sections SHALL follow the tab pattern with arrow-key navigation.

#### Scenario: Password visibility toggles
- **WHEN** the password form is shown in either theme
- **THEN** each of the three visibility toggles has an icon with at least 3:1 contrast against its field

#### Scenario: Settings tabs
- **WHEN** focus is on the "Update username" tab and the user presses the right arrow key
- **THEN** the "Update password" tab is selected and focused, and its panel is shown
