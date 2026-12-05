# Spec Delta

## ADDED Requirements

### Requirement: Hidden-value fields share one visibility toggle
The sign-in password, the three password-change fields, and the add-account secret field SHALL each have a toggle button inside the field's right edge. It SHALL show an eye icon while the value is hidden and a crossed-eye icon while it is shown, with a name that says whether activating it shows or hides that field. Activating it SHALL keep focus on the toggle and keep the value.

#### Scenario: Sign-in password
- **WHEN** the user types a password on the sign-in form and activates its toggle
- **THEN** the password is shown in plain text, the toggle shows the crossed-eye icon, and activating it again hides the password

#### Scenario: Secret field matches password fields
- **WHEN** the add-account dialog and the password-change form are each shown
- **THEN** the secret field's toggle has the same icon, size, and position as the password toggles

#### Scenario: Toggle name follows state and language
- **WHEN** the secret is shown and the interface language is English
- **THEN** the toggle's name is "Hide OTP Secret", and after hiding it is "Show OTP Secret"

#### Scenario: Sign-in still submits with Enter
- **WHEN** the user has shown the password and presses Enter in the password field
- **THEN** the sign-in form is submitted

### Requirement: Platform manager actions look alike
In the platform manager, each platform's edit and delete buttons SHALL have the same shape and size. The delete button SHALL use danger-colored text with at least 4.5:1 contrast in both themes.

#### Scenario: Platform row
- **WHEN** the platform manager lists a platform in either theme
- **THEN** its "Edit" and "Delete" buttons have equal height, border, and corner radius, and "Delete" has red text

### Requirement: Search updates without flicker
After the first page has loaded, while a search request is pending the dashboard SHALL keep showing the previous account count and the previous cards, with the cards visibly dimmed, until the new results arrive. The first load SHALL keep its skeleton.

#### Scenario: Typing a query
- **WHEN** the user types a search query and its request is pending
- **THEN** the count text does not change to "Loading", and the current cards are dimmed until the results replace them

#### Scenario: First load
- **WHEN** the dashboard loads the first page after sign-in
- **THEN** the skeleton cards are shown as before

### Requirement: Dialogs open and close with a transition
Dialogs SHALL fade and scale in when opening and fade out when closing, with the closing transition shorter than the opening one. When the user prefers reduced motion, dialogs SHALL appear and disappear without a noticeable transition. Transitions SHALL NOT delay focus placement or block input.

#### Scenario: Open and close
- **WHEN** the user opens and then closes the add-account dialog
- **THEN** the dialog and backdrop fade in with a slight scale, fade out faster, and focus returns as specified for dialogs

#### Scenario: Reduced motion
- **WHEN** the operating system requests reduced motion and the user opens a dialog
- **THEN** the dialog appears without a visible animation

#### Scenario: Typing right after opening
- **WHEN** the user opens "Add platform" from the platform manager with the keyboard and immediately types a name
- **THEN** the typed characters are not lost
