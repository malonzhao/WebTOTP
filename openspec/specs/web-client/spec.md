# web-client Specification

## Purpose

Defines how the browser app keeps and shares a signed-in session, loads and refreshes TOTP bindings and their codes, reports errors, and handles copying and form validation, as observed by the user.

## Requirements

### Requirement: Secret input gives immediate feedback
The binding form SHALL apply the server's secret normalization and validation while the user types. It SHALL show a specific message for characters outside Base32 and for a secret that is too short. For an `otpauth://` link it SHALL either import the link as described in "Setup links fill the add-account form" or show a specific message why it cannot be used. It SHALL send only the normalized secret. The secret field SHALL NOT be offered to the browser's password manager for saving.

#### Scenario: Grouped secret
- **WHEN** the user enters `jbsw y3dp ehpk 3pxp` and submits
- **THEN** the binding is created and its first code matches the one for `JBSWY3DPEHPK3PXP`

#### Scenario: Pasted URI
- **WHEN** the user pastes a supported `otpauth://totp/` link into the secret field
- **THEN** the field contains the link's secret instead of the link, and the submit action sends only that secret

#### Scenario: Unusable URI
- **WHEN** the user pastes an `otpauth://` link that cannot be imported
- **THEN** the form shows why the link cannot be used, and the submit action does not send a request

#### Scenario: No password-manager prompt
- **WHEN** the user creates a binding in Chrome and in Safari with a saved-password feature enabled
- **THEN** neither browser offers to save the secret as a password

### Requirement: A refused platform deletion is explained
When the server refuses to delete a platform because it is in use, the web app SHALL keep the platform, SHALL explain that the accounts using it must be deleted first, and SHALL state before confirmation that deleting a platform only works when no account uses it.

#### Scenario: Platform still in use
- **WHEN** the user confirms deleting a platform that has accounts
- **THEN** the dialog shows that the platform is in use and must be emptied first, and the platform and its accounts remain listed

### Requirement: Only a rejected refresh ends the session
The web app SHALL end the session only when the refresh endpoint rejects the stored refresh token with status 401 or no refresh token is stored. When a request fails with 401 and a refresh succeeds, the app SHALL retry the request once and SHALL return a second failure to the caller without ending the session.

#### Scenario: Wrong current password in the settings dialog
- **WHEN** a signed-in user submits the password form with a wrong current password
- **THEN** the dialog shows an error for the current password, and the user stays signed in with the account list unchanged

#### Scenario: Expired access token
- **WHEN** a request fails with 401 because the access token expired and the stored refresh token is valid
- **THEN** the app obtains new tokens, the original request succeeds on retry, and the user notices nothing

### Requirement: Transient failures keep the session
The web app SHALL keep the stored session when startup validation or a token refresh fails because of a network error, a timeout, or a 5xx response, and SHALL let the user retry.

#### Scenario: Server restarting during page load
- **WHEN** the user opens the app while the server is unreachable and then the server becomes reachable
- **THEN** the app shows that the server cannot be reached with a retry action, and after retrying the user is signed in without entering credentials

### Requirement: Tabs share one session
The web app SHALL apply a sign-out, token refresh, or password change made in one tab to every other open tab of the same origin. When a refresh fails with 401 after another tab has stored a newer refresh token, the app SHALL use the newer tokens instead of ending the session.

#### Scenario: Sign-out in another tab
- **WHEN** the user signs out in one tab while a second tab shows codes
- **THEN** the second tab hides the codes and shows the sign-in page within one second

#### Scenario: Two tabs refresh at once
- **WHEN** two tabs receive 401 at the same time and both try to refresh with the same refresh token
- **THEN** both tabs end up signed in with the tokens from the refresh that succeeded

#### Scenario: Password changed in another tab
- **WHEN** the user changes the password in one tab while a second tab shows codes
- **THEN** the second tab keeps showing current codes without asking the user to sign in again

### Requirement: The account list resets only when the user changes
The web app SHALL load the signed-in user's profile as part of signing in, and SHALL clear the account list and codes only when the session ends or a different user signs in.

#### Scenario: Opening settings after signing in
- **WHEN** a user signs in and then opens and closes the settings dialog
- **THEN** the account list and codes stay visible and "Load more" keeps working

### Requirement: Codes stay current and recover from failures
The web app SHALL request new codes for visible bindings when their codes expire, measured with a monotonic clock calibrated against the server time. It SHALL back off automatic requests after a failed request, SHALL remove bindings the server reports as not found, and SHALL mark bindings reported as undecryptable without retrying them.

#### Scenario: Binding deleted on another device
- **WHEN** a binding shown in the list is deleted on another device and the next code refresh reports it as not found
- **THEN** that card disappears, and every other card keeps showing current codes

#### Scenario: Wall clock moves backwards
- **WHEN** the device clock is set back by one minute while codes are shown
- **THEN** codes are still replaced when the server's 30-second period ends

### Requirement: Errors are shown where they occur
The web app SHALL show an error next to the operation that failed (list, load more, code refresh, or the dialog that submitted it), SHALL offer a retry that repeats that operation, and SHALL NOT clear one operation's error because another operation started.

#### Scenario: Duplicate platform name in the binding dialog
- **WHEN** the user creates a platform with an existing name inside the binding dialog
- **THEN** the dialog shows the conflict, and no page-level "failed to load platforms" banner appears

#### Scenario: List error survives a code refresh
- **WHEN** loading more bindings fails and a code refresh happens afterwards
- **THEN** the load-more error stays visible until the user retries or dismisses it

### Requirement: The settings dialog starts clean
The settings dialog SHALL open without success or error messages from an earlier visit, and SHALL NOT submit a form again while its request is pending or after it succeeded, until the dialog is opened again.

#### Scenario: Reopening after a quick close
- **WHEN** the user changes the username, closes the dialog within two seconds, and opens it again
- **THEN** no success message is shown and the dialog stays open

#### Scenario: Double submission
- **WHEN** the user activates "Update password" twice while the first request is pending
- **THEN** only one request is sent

### Requirement: Each binding appears once
The web app SHALL show each binding at most once while paging, SHALL offer "Load more" only when the last response reported more items, and SHALL show platforms in the order the API returns them.

#### Scenario: Binding added elsewhere before loading more
- **WHEN** a binding is created on another device and the user then loads the next page
- **THEN** no binding appears twice in the list

#### Scenario: First load failed
- **WHEN** the first page of bindings fails to load
- **THEN** no "Load more" button is shown, and the error offers a retry of the first page

### Requirement: Copying a code works without a secure context
The web app SHALL copy the six-digit code without spaces when the user activates the copy action, using the Clipboard API when available and a selection-based copy otherwise. A manual text selection of a code shown in plain text SHALL also yield the digits without a space.

#### Scenario: Plain-HTTP deployment
- **WHEN** the app is opened over `http://` from another device on the LAN and the user copies a shown code
- **THEN** the clipboard contains the six digits without a space

#### Scenario: Plain-HTTP deployment while masked
- **WHEN** the app is opened over `http://`, the dashboard is masked, the verification window is open, and the user copies a code
- **THEN** the code is fetched for the copy and the clipboard contains the six digits without a space

### Requirement: Client-side validation accepts what the API accepts
The login form SHALL require only non-empty values. The password form SHALL accept any non-alphanumeric character as a special character and SHALL reject a new password equal to the current one before submitting.

#### Scenario: Short legacy password
- **WHEN** a user whose password has fewer than 8 characters signs in through the web app
- **THEN** the form submits and the user is signed in

#### Scenario: Special character outside the earlier list
- **WHEN** a user sets the new password `Abcdefg1#`
- **THEN** the form does not report a missing special character

### Requirement: Diagnostics do not expose credentials
The web app SHALL NOT write request bodies, passwords, tokens, or authorization headers to the browser console.

#### Scenario: Failed login
- **WHEN** a login fails and the browser console is open
- **THEN** any console entry contains at most the method, path, and status, and not the password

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

### Requirement: Controls are perceivable and keyboard-operable
In both themes, the text of enabled controls SHALL have at least 4.5:1 contrast, and their icons, borders, and focus indicators at least 3:1 against adjacent colors. The settings sections SHALL follow the tab pattern with arrow-key navigation.

#### Scenario: Password visibility toggles
- **WHEN** the password form is shown in either theme
- **THEN** each of the three visibility toggles has an icon with at least 3:1 contrast against its field

#### Scenario: Settings tabs
- **WHEN** focus is on the "Update username" tab and the user presses the right arrow key
- **THEN** the "Update password" tab is selected and focused, and its panel is shown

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

### Requirement: Hidden-value fields share one visibility toggle
The sign-in password, the three password-change fields, the add-account secret field, the secondary-password verification field, and the fields of the secondary-password section SHALL each have a toggle button inside the field's right edge. It SHALL show an eye icon while the value is hidden and a crossed-eye icon while it is shown, with a name that says whether activating it shows or hides that field. Activating it SHALL keep focus on the toggle and keep the value.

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

#### Scenario: Secondary password verification
- **WHEN** the verification dialog is open and the user activates the field's toggle, then presses Enter
- **THEN** the entered value is shown in plain text, and Enter submits the verification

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

### Requirement: Setup links fill the add-account form
When the secret field receives a supported `otpauth://totp/` link, the form SHALL replace the field value with the link's secret. It SHALL fill the account name from the link when that field is empty. When no platform is selected, it SHALL select the platform whose name equals the link's issuer, ignoring case and surrounding spaces, or else open inline platform creation prefilled with the issuer without creating it. It SHALL show a note naming the filled fields.

#### Scenario: Known issuer
- **WHEN** the platform `GitHub` exists and the user pastes `otpauth://totp/GitHub:alice%40example.com?secret=JBSWY3DPEHPK3PXP&issuer=GitHub` into an empty form
- **THEN** the secret field shows `JBSWY3DPEHPK3PXP`, the account name is `alice@example.com`, `GitHub` is selected, and a note says what was filled in

#### Scenario: Issuer differs in case
- **WHEN** the platform `github` exists and the link's issuer is `GitHub`
- **THEN** `github` is selected and no new platform is proposed

#### Scenario: Unknown issuer
- **WHEN** no platform matches the issuer `Example Corp`
- **THEN** the inline "Add platform" form is open with `Example Corp` in its name field, no platform is created until the user adds it, and the platform field still requires a selection

#### Scenario: Fields already filled
- **WHEN** the user has already selected a platform and typed an account name, then pastes a link with a different issuer and account
- **THEN** only the secret field changes

#### Scenario: Issuer from the label only
- **WHEN** the link is `otpauth://totp/Example:bob?secret=JBSWY3DPEHPK3PXP` with no `issuer` parameter
- **THEN** the issuer `Example` and the account name `bob` are used

#### Scenario: No issuer
- **WHEN** the link is `otpauth://totp/bob?secret=JBSWY3DPEHPK3PXP`
- **THEN** the account name is filled with `bob` and the platform field is left as it was

### Requirement: Only compatible setup links are imported
The form SHALL import a link only when its type is `totp`, its `algorithm` is absent or `SHA1`, its `digits` is absent or `6`, and its `period` is absent or `30`. Otherwise it SHALL leave all fields as they were except the secret field, which keeps the pasted text, and SHALL say the link uses settings WebTOTP does not support. A malformed link, or one without a `secret`, SHALL get a message saying the link could not be read. An extracted secret SHALL be validated like a typed one.

#### Scenario: HOTP link
- **WHEN** the user pastes `otpauth://hotp/Example:bob?secret=JBSWY3DPEHPK3PXP&counter=0`
- **THEN** the form says the link is not supported and no other field changes

#### Scenario: Eight digits
- **WHEN** the link contains `digits=8`
- **THEN** the form says the link is not supported

#### Scenario: Other algorithm
- **WHEN** the link contains `algorithm=SHA256`
- **THEN** the form says the link is not supported

#### Scenario: Missing secret
- **WHEN** the user pastes `otpauth://totp/Example:bob?issuer=Example`
- **THEN** the form says the link could not be read

#### Scenario: Invalid secret inside the link
- **WHEN** the link's secret contains the character `1`
- **THEN** the secret field shows the extracted secret and the message for characters outside Base32

### Requirement: Dialogs fit the viewport
Every dialog SHALL be no taller than the viewport minus its outer margin. Its title and close button SHALL stay in place while content that does not fit scrolls inside the dialog, and the page behind it SHALL NOT scroll. In the platform manager, the "Add platform" button and its alerts SHALL stay in place and only the platform list SHALL scroll.

#### Scenario: Many platforms
- **WHEN** the platform manager lists 40 platforms on a 375 by 667 pixel viewport and on a 1280 by 800 pixel viewport
- **THEN** the dialog fits within the viewport, the title, close button, and "Add platform" stay visible, and scrolling inside the dialog reaches the last platform

#### Scenario: Short dialog
- **WHEN** a dialog's content fits in the viewport
- **THEN** the dialog shows no scrollbar and keeps its current size and position

#### Scenario: Keyboard reaches scrolled content
- **WHEN** a keyboard user tabs to the "Delete" button of the last platform in a scrolled platform list
- **THEN** the list scrolls so that the focused button is fully visible

#### Scenario: Settings on a short screen
- **WHEN** the settings dialog shows the secondary password section on a 375 by 600 pixel viewport
- **THEN** the dialog title and close button stay visible and the form scrolls inside the dialog to its submit button
