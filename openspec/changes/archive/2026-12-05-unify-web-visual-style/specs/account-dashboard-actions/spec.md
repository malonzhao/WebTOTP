# Spec Delta

## ADDED Requirements

### Requirement: Platform avatar on account cards
Each account card SHALL show a square avatar with rounded corners before the platform name. The avatar SHALL show the first character of the platform name in upper case, or `?` when the platform is unknown. Its background SHALL come from a fixed palette, chosen from the platform name so that the same name always gets the same color. The initial SHALL have at least 4.5:1 contrast against its background in both themes.

#### Scenario: Same platform, same color
- **WHEN** two cards belong to the platform "GitHub"
- **THEN** both show the initial `G` on the same background color, and the color is unchanged after a reload

#### Scenario: Non-Latin name
- **WHEN** a card's platform is named "微信"
- **THEN** its avatar shows `微`

#### Scenario: Emoji or combined characters
- **WHEN** a platform name starts with a character made of several code points, such as a flag emoji
- **THEN** the avatar shows that whole character, not a broken fragment

#### Scenario: Unknown platform
- **WHEN** a card's binding has no platform
- **THEN** the avatar shows `?` on a neutral background

#### Scenario: Long names still wrap
- **WHEN** a platform name is longer than the card width
- **THEN** the avatar keeps its size and the name wraps beside it
