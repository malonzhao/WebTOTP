# Spec Delta

## ADDED Requirements

### Requirement: One interface language throughout
The web app SHALL use one interface language for its text, for the `lang` attribute of the page, and for the `Accept-Language` header of its API requests. Without a saved choice it SHALL pick the first supported match in the browser's preferred languages, mapping `zh-Hant`, `zh-TW`, `zh-HK`, and `zh-MO` to `zh-TW` and other `zh` tags to `zh-CN`.

#### Scenario: Switching language
- **WHEN** the user switches the interface to 简体中文
- **THEN** the page's `lang` attribute becomes `zh-CN`, and the next API request carries `Accept-Language: zh-CN`

#### Scenario: Traditional Chinese browser
- **WHEN** a browser whose preferred languages are `zh-Hant-TW, en` opens the app for the first time
- **THEN** the interface is in Traditional Chinese

### Requirement: Error messages are localized
The web app SHALL present every API error with a message in the interface language, chosen by the operation and the response status, and SHALL use a localized generic message for errors it does not recognize. It SHALL NOT display a server `message` verbatim unless it is one of the messages the server localizes.

#### Scenario: Duplicate platform in Chinese
- **WHEN** the interface is in 简体中文 and creating a platform fails with 409
- **THEN** the error is shown in Simplified Chinese and names the duplicate name problem

#### Scenario: Validation errors as a list
- **WHEN** an API response carries a `message` that is a list of strings
- **THEN** the user sees a localized message, not the joined list

### Requirement: Ending a session is visible
When the session ends without the user signing out, the login page SHALL say that the session expired, in every open tab. When the user signs out, every tab SHALL show the login page without that message, and the app SHALL show it immediately and inform the server without waiting for its answer.

#### Scenario: Expired session
- **WHEN** the refresh token is rejected while the user is on the dashboard
- **THEN** the login page appears with a message that the session expired

#### Scenario: Sign-out while the server is slow
- **WHEN** the user signs out and the logout request takes 10 seconds
- **THEN** the login page appears within one second

#### Scenario: Sign-out in another tab
- **WHEN** the user signs out in one tab while a second tab shows the dashboard
- **THEN** the second tab shows the login page without a message that the session expired

### Requirement: Dialogs manage focus
When a dialog opens, it SHALL move focus to its first input, or, when it has no input, to its primary action, except that a confirmation of a destructive action SHALL focus its cancel action. Each dialog SHALL keep focus inside while open and SHALL return focus to the element that opened it, or to the list heading when that element no longer exists.

#### Scenario: Add-account dialog
- **WHEN** the user opens the add-account dialog with the keyboard
- **THEN** focus is on the platform field

#### Scenario: Delete confirmation
- **WHEN** the user opens the confirmation for deleting an account or a platform
- **THEN** focus is on the cancel action, and pressing Enter closes the dialog without deleting

#### Scenario: Deleting the focused account
- **WHEN** the user deletes an account through its dialog using only the keyboard
- **THEN** after the dialog closes, focus is on the account list heading, not on the page body

### Requirement: Controls are named and perceivable
Interactive controls SHALL have accessible names that distinguish them, and toggles SHALL expose their state. In both themes, the text of enabled controls SHALL have at least 4.5:1 contrast, and their icons, borders, and focus indicators at least 3:1 against adjacent colors. The settings sections SHALL follow the tab pattern with arrow-key navigation.

#### Scenario: Password visibility toggles
- **WHEN** the password form is shown
- **THEN** the three visibility toggles have distinct accessible names, such as "Show current password", and expose whether they are pressed

#### Scenario: Settings tabs
- **WHEN** focus is on the "Update username" tab and the user presses the right arrow key
- **THEN** the "Update password" tab is selected and focused, and its panel is shown

### Requirement: The theme follows the system completely
The web app SHALL follow the operating system's light or dark setting for its own colors and for native controls and scrollbars, and SHALL switch without reload when the setting changes.

#### Scenario: Dark system theme
- **WHEN** the system uses a dark theme and the user opens a dialog with a select field
- **THEN** the page, the select's native menu, and the scrollbars are dark
