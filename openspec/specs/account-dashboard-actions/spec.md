# account-dashboard-actions Specification

## Purpose

Defines where and how the account dashboard exposes page-level actions (adding an account, refreshing codes) and per-account actions (copying a code, deleting a binding), including their availability, accessibility, and layering over page content.

## Requirements

### Requirement: Persistent floating action group
The account dashboard SHALL show a vertical floating action group fixed to the bottom-right corner of the viewport. The group SHALL contain exactly two circular icon-only buttons: "Refresh all codes" on top and "Add account" below it. The group SHALL stay visible at every scroll position and in the loading, empty, no-results, and list-error states.

#### Scenario: Group stays visible while scrolling
- **WHEN** a signed-in user scrolls a dashboard that has more accounts than fit in the viewport
- **THEN** the floating action group remains in the bottom-right corner with "Refresh all codes" above "Add account"

#### Scenario: Group is present without accounts
- **WHEN** the dashboard shows the skeleton loading state, the empty-account state, the no-results state, or a list-loading error
- **THEN** the floating action group is visible and "Add account" can be activated

### Requirement: Add account from the floating group
Activating the floating "Add account" button SHALL open the add-account dialog. The dialog's fields and validation SHALL follow the binding and secret-input requirements of `totp-bindings` and `web-client`. Inline platform creation, cancellation, the success notice, search reset, and list reload SHALL behave as when the floating group was introduced.

#### Scenario: Open the add-account dialog
- **WHEN** the user activates the floating "Add account" button
- **THEN** the add-account dialog opens with an empty form

#### Scenario: Successful add keeps existing outcome
- **GIVEN** the add-account dialog is open with a valid platform, account name, and secret
- **WHEN** the user submits the form
- **THEN** the dialog closes, the search query is cleared, the account list reloads, and the "Account added" notice is shown

### Requirement: Floating group is the only add-account entry point
The dashboard SHALL NOT render an "Add account" button beside the page heading or inside the empty-account state. The empty-account state SHALL keep its title and hint text. The no-results state SHALL keep its "Clear search" button.

#### Scenario: Heading area has no add button
- **WHEN** the dashboard renders
- **THEN** the page heading and subtitle appear without an adjacent "Add account" button

#### Scenario: Empty state shows guidance only
- **WHEN** the user has no bound accounts and the search query is empty
- **THEN** the empty state shows its title and hint text without an "Add account" button

#### Scenario: No-results state keeps clear search
- **WHEN** a non-empty search query matches no accounts
- **THEN** the no-results state shows the "Clear search" button, and activating it clears the query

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

### Requirement: Refresh button availability and busy state
"Refresh all codes" SHALL be shown as unavailable when no accounts are loaded. It SHALL show a busy indication while a refresh the user started is pending, and activation SHALL have no effect while it is unavailable or busy. In both states the button SHALL stay focusable.

#### Scenario: No accounts loaded
- **WHEN** no accounts are loaded, including while the first page is loading or after it failed to load
- **THEN** "Refresh all codes" is shown as unavailable and activating it sends no request

#### Scenario: Busy while user-started refresh is pending
- **GIVEN** the user activated "Refresh all codes" and the resulting request has not completed
- **WHEN** the user activates the button again
- **THEN** the button shows its busy indication, no additional request is sent, and keyboard focus stays on the button

### Requirement: Per-account actions menu
Each account card SHALL keep its actions menu with "Delete binding" and the bound date. The menu SHALL NOT contain a refresh item. Each card SHALL keep its copy-code button and its countdown status text; the copy, countdown, and toast requirements below add to them.

#### Scenario: Card menu without refresh
- **WHEN** the user opens an account card's actions menu
- **THEN** the menu shows "Delete binding" and the bound date, and no refresh item

#### Scenario: Copy remains available on the card
- **WHEN** the user activates a card's copy button while its code is valid
- **THEN** the code is copied and the copied notice is shown

### Requirement: Automatic code refresh is independent of the floating group
The dashboard SHALL keep refreshing expired codes automatically, including after the page becomes visible again, the browser comes back online, or the page is restored, without the user activating "Refresh all codes".

#### Scenario: Codes rotate without manual refresh
- **WHEN** a displayed code reaches the end of its validity window while the page is visible
- **THEN** a new code and countdown appear without any user action

### Requirement: Floating button tooltips and keyboard
Each floating button SHALL show a visible text tooltip with its name in the current interface language on pointer hover and on keyboard focus. The tooltip SHALL stay visible while the pointer is over it and SHALL be dismissible with Escape without moving focus. Both buttons SHALL be operable with Enter and Space.

#### Scenario: Tooltip follows the language
- **WHEN** the interface language is switched between Simplified Chinese, Traditional Chinese, and English
- **THEN** both tooltips show their text in the selected language

#### Scenario: Tooltip on keyboard focus
- **WHEN** a keyboard user moves focus to a floating button
- **THEN** its tooltip text appears beside the button and focus is visibly indicated

#### Scenario: Escape dismisses tooltip
- **GIVEN** a floating button's tooltip is visible
- **WHEN** the user presses Escape
- **THEN** the tooltip hides and focus remains on the button

### Requirement: Floating group keyboard order
In keyboard focus order, the floating action group SHALL come immediately after the page heading and before the account search field. Within the group, "Refresh all codes" SHALL come before "Add account".

#### Scenario: Reaching add without passing the cards
- **WHEN** a keyboard user tabs forward from the header controls
- **THEN** focus reaches "Refresh all codes", then "Add account", then the account search field, before any account card control

### Requirement: No placeholder or reserved space at the end of the list
The account grid SHALL end with the last loaded account card, with no add placeholder card or empty grid cell after it. The dashboard SHALL NOT add bottom space for the floating group and SHALL keep its existing bottom spacing. The group SHALL NOT fully cover any control on the last card.

#### Scenario: No trailing placeholder
- **WHEN** the dashboard shows loaded accounts
- **THEN** the last grid item is the last loaded account card, with no add card or empty cell after it

#### Scenario: Page ends without reserved space
- **WHEN** the user scrolls to the bottom of the dashboard on a 375-pixel-wide viewport and on a 1280-pixel-wide viewport
- **THEN** the space below the last card or "Load more" equals the page's existing bottom spacing, with no extra blank area for the group

#### Scenario: Last card stays operable
- **WHEN** the user scrolls to the bottom of the dashboard on a 375-pixel-wide viewport and on a 1280-pixel-wide viewport
- **THEN** the last card's code, countdown, and actions menu button and the "Load more" button are not covered, and the last card's copy button is at least partly visible and can be activated by pointer and keyboard

### Requirement: Floating group layering and focus visibility
A control that receives keyboard focus SHALL NOT be fully hidden behind the floating group. Card actions menus and header dropdowns SHALL render above the group. Dialogs and their backdrop SHALL render above the group.

#### Scenario: Focused control scrolled clear
- **WHEN** keyboard focus moves to a control on a card above the last row that sits behind the floating group
- **THEN** the page scrolls so that the focused control is not hidden by the group

#### Scenario: Menus layer above the group
- **WHEN** an account card's actions menu or the header user menu opens over the bottom-right area
- **THEN** the menu items are displayed above the floating group and can be activated

#### Scenario: Dialog covers the group
- **WHEN** any dashboard dialog is open
- **THEN** the dialog backdrop covers the floating group and the group cannot be activated until the dialog closes

### Requirement: Floating buttons are touch-friendly and theme-aware
Each floating button SHALL have a target of at least 44 by 44 CSS pixels. The buttons SHALL be at least 8 CSS pixels apart. They SHALL remain distinguishable from page content in light and dark themes, with icon contrast of at least 3:1 against the button surface.

#### Scenario: Touch targets on mobile
- **WHEN** the dashboard is displayed on a 375-pixel-wide viewport
- **THEN** each floating button measures at least 44 by 44 CSS pixels and the buttons do not overlap

#### Scenario: Both themes
- **WHEN** the theme is switched between light and dark
- **THEN** both floating buttons, their icons, their focus indicator, and their tooltips remain clearly visible

### Requirement: Copy a code by clicking it
A pointer click on a card's displayed code, masked or shown, SHALL copy that code, as the copy button does, including asking for the secondary password for a masked card as described in `privacy-mask`. A click SHALL NOT copy while the code is not valid or when it ends a text selection inside the code. Manual text selection of a shown code SHALL remain possible. The copy button SHALL remain the keyboard control for copying.

#### Scenario: Click the code
- **WHEN** the user clicks the digits of a card whose code is valid and shown
- **THEN** the clipboard contains the six digits without a space and the copied notice is shown

#### Scenario: Click the masked code
- **WHEN** a card is masked, the verification window is open, and the user clicks its `*** ***` while its code is valid
- **THEN** the clipboard contains the six digits without a space, the card stays masked, and the copied notice is shown without the account name

#### Scenario: Click the masked code outside the window
- **WHEN** a card is masked, no verification window is open, and the user clicks its `*** ***` while its code is valid
- **THEN** the verification dialog opens, and nothing is copied until the secondary password is verified

#### Scenario: Select the code by dragging
- **WHEN** a card is shown and the user drags across its digits to select them
- **THEN** the digits stay selected, no copy notice is shown, and copying the selection yields the digits without a space

#### Scenario: Click while no valid code
- **WHEN** the user clicks the code area of a card that shows the placeholder dashes
- **THEN** nothing is copied and no notice is shown

#### Scenario: Keyboard copy
- **WHEN** a keyboard user tabs through a card
- **THEN** focus reaches the copy button, the code area itself is not a separate focus stop, and Enter or Space on the button copies the code

### Requirement: In-card copy confirmation
After a successful copy, the card's copy button SHALL show a check-mark icon for about 1.5 seconds and then return to the copy icon. A failed copy SHALL NOT show the check mark. Copying again during the confirmation SHALL restart it.

#### Scenario: Successful copy
- **WHEN** the user copies a valid code
- **THEN** that card's copy button shows a check mark, then returns to the copy icon within two seconds

#### Scenario: Copy rejected by the browser
- **WHEN** the clipboard write fails
- **THEN** the copy icon is unchanged and the copy-failed notice is shown

### Requirement: Countdown bar
Each card with a valid code SHALL show a horizontal bar under the code whose filled length is proportional to the remaining validity of the 30-second period. The bar SHALL use the expiring color while the expiring text is shown. Cards without a valid code SHALL show no filled bar. The bar SHALL not replace the countdown text.

#### Scenario: Mid-period
- **WHEN** a card's code has 15 seconds of validity left
- **THEN** about half of the bar is filled, in the normal color, and the countdown text still shows the seconds

#### Scenario: Expiring
- **WHEN** a card's code has 5 seconds or less left
- **THEN** the filled part uses the expiring color, matching the expiring countdown text

#### Scenario: Unavailable or updating
- **WHEN** a card's code is undecryptable, expired, or being updated
- **THEN** the bar shows no filled part

#### Scenario: Both themes
- **WHEN** the theme is switched between light and dark
- **THEN** the filled part has at least 3:1 contrast against the bar's track

### Requirement: Dashboard notices appear in a toast
Dashboard action notices (copied, copy failed, account added, deleted, and success after saving a binding, a platform, or settings) SHALL appear in a toast fixed near the bottom of the viewport, in the current interface language. A new notice SHALL replace the shown one. The toast SHALL disappear five seconds after its latest notice, unless that notice carries an action. The dashboard SHALL NOT show these notices in a line above the account grid.

#### Scenario: Copy after scrolling
- **WHEN** the user scrolls down the list and copies a code on a lower card
- **THEN** the copied notice appears in the toast within the viewport

#### Scenario: Notice replaced
- **WHEN** the user copies two codes within five seconds
- **THEN** the toast shows only the second notice and disappears five seconds after it

#### Scenario: Notice while a dialog is open
- **WHEN** the user saves a platform from the editor opened inside the platform manager
- **THEN** the success toast is visible above the dialog backdrop

### Requirement: Toast layout
The toast SHALL NOT overlap the floating action group, SHALL NOT move keyboard focus to itself, and SHALL wrap long text without horizontal scrolling. Its text SHALL have at least 4.5:1 contrast in both themes. An action button in the toast SHALL be reachable with Tab after the account search field and any list alert actions and before the first account card, SHALL be operable with Enter and Space, and SHALL be at least 44 by 44 CSS pixels.

#### Scenario: Narrow viewport
- **WHEN** a notice naming a long account is shown on a 375-pixel-wide viewport
- **THEN** the toast wraps its text, stays clear of both floating buttons, and the page does not scroll horizontally

#### Scenario: Focus stays put
- **WHEN** a toast appears while focus is on a card's copy button
- **THEN** focus remains on the copy button

#### Scenario: Reaching Undo with the keyboard
- **WHEN** after deleting a binding with the keyboard, no list alert is shown, focus is on the list heading, and the user presses Tab until the search field and then once more
- **THEN** focus is on the toast's "Undo" button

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

### Requirement: Edit a binding from its card
Each account card's actions menu SHALL offer "Edit binding" above "Delete binding". On a shown card, it SHALL open a dialog titled "Edit binding" with the platform select and the account name prefilled from the binding, and no secret field; on a masked card, it SHALL first ask as described in `privacy-mask`. The dialog SHALL follow the dialog focus rules, focusing the platform field first and returning focus to the card's menu button when it closes.

#### Scenario: Open the editor
- **WHEN** a card is shown and the user chooses "Edit binding" from its menu
- **THEN** the dialog opens with that binding's platform selected and its account name filled in, and no secret field

#### Scenario: Cancel
- **WHEN** the user changes the account name and cancels the dialog
- **THEN** the card is unchanged and focus returns to the card's menu button

### Requirement: Saving an edited binding
Saving SHALL require a selected platform and a non-blank account name, which is trimmed, and SHALL show field errors as the add-account dialog does. A successful save SHALL close the dialog, update that card's platform and account name in place, keep its code and countdown, and show the success notice. A failed save SHALL keep the dialog open and show the error in it, including a specific message when the platform and account name already exist; when masking already closed the dialog, as described in `privacy-mask`, the error SHALL appear as a notice instead.

#### Scenario: Successful save
- **WHEN** the user changes the account name to `alice@work` and saves
- **THEN** the dialog closes, the card shows `alice@work` at the same position with its current code, and the success notice appears

#### Scenario: Blank account name
- **WHEN** the user clears the account name and saves
- **THEN** no request is sent and the dialog shows that the account name is required

#### Scenario: Duplicate
- **WHEN** the user saves a platform and account name that another of their bindings already has
- **THEN** the dialog stays open and says that this account already exists on that platform

#### Scenario: Binding deleted elsewhere
- **WHEN** the user saves an edit for a binding that was deleted on another device
- **THEN** the dialog shows that the binding no longer exists, and after it is closed the card is removed from the list

#### Scenario: No change
- **WHEN** the user opens the editor and saves without changing anything
- **THEN** the dialog closes and the card is unchanged

#### Scenario: Failure after the dialog closed by masking
- **WHEN** a save is in progress, the card is masked so the dialog closes, and the update request fails with a duplicate error
- **THEN** a notice says that this account already exists on that platform, and the card keeps its previous platform and account name

### Requirement: A toast notice with an action pauses while held
A toast notice with an action SHALL stay for its own duration, SHALL pause that duration while the pointer is over the toast or keyboard focus is inside it, and SHALL resume it when both have left.

#### Scenario: Action notice paused by hover
- **WHEN** a deletion notice with "Undo" is shown and the user keeps the pointer over the toast for 20 seconds
- **THEN** the toast stays visible, and it disappears once its remaining time has passed after the pointer leaves

### Requirement: Binding deletion waits for an undo window
After the user confirms deleting a binding, the dashboard SHALL remove its card and reduce the account count at once, SHALL show a deletion notice naming the account with an "Undo" action, and SHALL send the deletion to the server only when the 8-second undo window ends. While the binding's card is masked, the notice SHALL name the account as `******`, as described in `privacy-mask`. The card SHALL stay hidden from list reloads, searches, and code refreshes while its deletion is pending.

#### Scenario: Deletion completes
- **WHEN** the user confirms deleting `GitHub / alice` and takes no further action
- **THEN** the card disappears, the toast offers "Undo", and about 8 seconds later the deletion request is sent and the binding is gone after a reload

#### Scenario: Deletion of a masked card
- **WHEN** the card `GitHub / alice` is masked and the user confirms deleting it
- **THEN** the toast reads the account as `******`, offers "Undo", and does not contain `alice`

#### Scenario: Search while pending
- **WHEN** the user types a search that matches the pending binding during the undo window
- **THEN** the pending binding does not appear in the results or the count

### Requirement: Undo restores the binding
Activating "Undo" SHALL cancel the pending deletion without any server request, restore the card at its previous position with its current code, restore the count, hide the toast, and move keyboard focus to the restored card's actions menu button when focus was in the toast.

#### Scenario: Undo with the pointer
- **WHEN** the user clicks "Undo" within the window
- **THEN** no delete request is sent and the card reappears where it was, showing a valid code

#### Scenario: Undo with the keyboard
- **WHEN** the user activates "Undo" with Enter
- **THEN** the card reappears and focus is on its actions menu button

### Requirement: Pending deletion is sent early when needed
A pending deletion SHALL be sent immediately, and "Undo" SHALL no longer be offered, when any dialog opens on the dashboard, when another notice replaces its deletion notice, when the user logs out (before the session is cleared), and when the page is being unloaded. The unload request SHALL be able to complete after the page is gone. A request that adds or edits a binding SHALL be sent only after that deletion has finished. Only one deletion SHALL be pending at a time.

#### Scenario: Second deletion
- **WHEN** a deletion is pending and the user opens the delete confirmation for a second binding
- **THEN** the first deletion is sent at once and "Undo" is no longer offered, and after confirming, the toast offers "Undo" only for the second

#### Scenario: Re-adding the same account
- **WHEN** a deletion of `GitHub / alice` is pending and the user opens the add-account dialog and adds `GitHub / alice` with a new secret
- **THEN** the deletion is sent when the dialog opens, and the add succeeds without an "already exists" error

#### Scenario: Dialog cancelled during the window
- **WHEN** a deletion is pending and the user opens the editor of another binding and cancels it
- **THEN** the deletion has been sent and "Undo" is no longer offered

#### Scenario: Notice replaced during the window
- **WHEN** a deletion is pending and the user copies a code
- **THEN** the toast shows the copied notice, the deletion is sent at once, and "Undo" is no longer offered

#### Scenario: Reload during the window
- **WHEN** a deletion is pending and the user reloads the page
- **THEN** after the reload the binding is gone

#### Scenario: Logout during the window
- **WHEN** a deletion is pending and the user logs out
- **THEN** the deletion request is sent before the logout, and after logging in again the binding is gone

### Requirement: Failed deferred deletion restores the card
When the deferred deletion fails, the dashboard SHALL restore the card, restore the count, and show an error above the account list with a retry that sends the deletion again without another undo window. A "not found" response SHALL count as a successful deletion.

#### Scenario: Server error
- **WHEN** the deferred deletion request fails with a server error
- **THEN** the card reappears and an error above the list offers a retry, and the retry deletes the binding

#### Scenario: Already deleted elsewhere
- **WHEN** the binding was deleted on another device before the window ended
- **THEN** no error is shown and the card stays removed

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
