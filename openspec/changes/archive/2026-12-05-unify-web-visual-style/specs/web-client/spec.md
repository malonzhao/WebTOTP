# Spec Delta

## ADDED Requirements

### Requirement: One focus indicator for keyboard focus
Buttons, links, menu triggers, and list options SHALL show exactly one visible focus indicator when focused from the keyboard and none after a pointer click. Text fields and selects SHALL show their focus state on any focus. Focus indicators SHALL keep at least 3:1 contrast against adjacent colors in both themes.

#### Scenario: Clicking a button
- **WHEN** the user clicks "Cancel" in a dialog with the mouse
- **THEN** no focus ring or outline appears on the button

#### Scenario: Tabbing to a button
- **WHEN** the user moves focus to a primary button with Tab
- **THEN** a single focus indicator appears, not a ring and an outline together

#### Scenario: Clicking a field
- **WHEN** the user clicks the account search field
- **THEN** the field shows its focus state

### Requirement: Settings menu layout
Each item in the header settings menu SHALL be at least 44 CSS pixels tall and share the style of the other menus. The logout item SHALL be the last item, separated from the items above it by a divider.

#### Scenario: Opening the settings menu
- **WHEN** the user opens the settings menu in either theme
- **THEN** "Platform management" and "User settings" appear first, followed by a divider and "Logout", and each item is at least 44 pixels tall

### Requirement: Dashboard header fits one row on narrow screens
At a viewport width of 375 CSS pixels, the dashboard header SHALL show the app name, the language control, the theme control, and the settings button in one row without horizontal scrolling. Below the small breakpoint, the language control SHALL show only a globe icon and SHALL still open the list of languages.

#### Scenario: Narrow header
- **WHEN** the dashboard is shown at 375 pixels wide in each of the three languages
- **THEN** the header occupies a single row and nothing scrolls horizontally

#### Scenario: Choosing a language from the icon
- **WHEN** at 375 pixels wide the user activates the globe control and picks 繁體中文
- **THEN** the interface switches to Traditional Chinese and the header controls stay in place

#### Scenario: Wide header unchanged
- **WHEN** the dashboard is shown at 1280 pixels wide
- **THEN** the language control shows the globe icon, the current language name, and the chevron

### Requirement: Sign-in page identity
The sign-in page SHALL show the app icon and the app name centered above the sign-in form. The form card SHALL NOT repeat a heading. Its submit button SHALL keep the existing login label in the current language.

#### Scenario: Sign-in page
- **WHEN** a signed-out user opens the app at 375 pixels and at 1280 pixels wide
- **THEN** the app icon and name appear once above the form, the card contains only the session notice when present, the fields, errors, and the login button, and nothing scrolls horizontally

### Requirement: Field labels are not repeated as placeholders
Form fields with a visible label SHALL NOT use a placeholder that repeats that label. A placeholder SHALL be used only for an example value or for a search field without a visible label.

#### Scenario: Sign-in and settings fields
- **WHEN** the sign-in form and the settings dialog are shown
- **THEN** the username and password fields are empty and show no placeholder text

#### Scenario: Example placeholder kept
- **WHEN** the add-account dialog is shown
- **THEN** the account name field shows the `name@example.com` example
