## RENAMED Requirements

- FROM: `### Requirement: The theme follows the system completely`
- TO: `### Requirement: The theme follows the chosen mode completely`

## MODIFIED Requirements

### Requirement: The theme follows the chosen mode completely
The web app SHALL offer three theme modes: system, light, and dark. In system mode, which applies when no valid mode is saved, it SHALL follow the operating system's light or dark setting and SHALL switch without reload when that setting changes. In light or dark mode it SHALL use that theme regardless of the system. The theme SHALL apply to the app's own colors and to native controls and scrollbars.

#### Scenario: Dark system theme
- **WHEN** the system uses a dark theme, no theme mode is saved, and the user opens a dialog with a select field
- **THEN** the page, the select's native menu, and the scrollbars are dark

#### Scenario: Light mode on a dark system
- **WHEN** the user has chosen light mode and the system uses a dark theme
- **THEN** the page, native controls, and scrollbars are light, and they stay light when the system setting changes

#### Scenario: Returning to the system
- **WHEN** the user has chosen dark mode on a light system and then chooses system mode
- **THEN** the page becomes light without reload

## ADDED Requirements

### Requirement: The theme mode is remembered on the device
The web app SHALL save the chosen theme mode in the browser, SHALL apply the saved mode before the page is first shown, and SHALL keep it when the user signs out or the session ends. When the mode changes in one tab, every other open tab of the app SHALL apply it without reload.

#### Scenario: Reload in dark mode on a light system
- **WHEN** the user has chosen dark mode, the system uses a light theme, and the page is reloaded
- **THEN** the page is dark from its first paint, without a light flash

#### Scenario: Signing out
- **WHEN** the user who chose dark mode signs out
- **THEN** the sign-in page is dark

#### Scenario: Another tab
- **WHEN** two tabs of the app are open and the user chooses light mode in one
- **THEN** the other tab becomes light without reload

#### Scenario: Unusable saved value
- **WHEN** the saved theme mode is not one of the three modes
- **THEN** the app follows the system

### Requirement: Theme control
The sign-in page and the dashboard header SHALL show a theme control: a button that opens a list of the three modes. The button SHALL show an icon for the chosen mode, not for the theme in effect. The list SHALL mark the chosen mode and SHALL be operable with the keyboard.

#### Scenario: Choosing with the keyboard
- **WHEN** focus is on the theme control, the user presses Enter, moves to "Dark" with the arrow keys, and presses Enter
- **THEN** the theme becomes dark, the list closes, focus returns to the control, and the control shows the dark icon

#### Scenario: System mode on a dark system
- **WHEN** system mode is chosen and the system uses a dark theme
- **THEN** the control shows the system icon, not the dark icon, and the list marks "System" as chosen

### Requirement: Header language and theme controls
The language and theme controls SHALL have the same height as the other header controls. Switching the interface language SHALL NOT move the controls next to the language control. On the sign-in page the two controls SHALL be at the top right of the page, apart from the centered title.

#### Scenario: Switching language does not move the header
- **WHEN** the user switches the interface from English to 繁體中文 on the dashboard
- **THEN** the theme control and the settings button stay where they were

#### Scenario: Sign-in layout
- **WHEN** the sign-in page is shown at a width of 375 px
- **THEN** the language and theme controls are at the top right, the title is centered above the form, and nothing scrolls horizontally
