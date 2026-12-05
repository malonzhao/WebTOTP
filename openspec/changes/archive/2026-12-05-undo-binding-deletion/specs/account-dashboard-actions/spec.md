# Spec Delta

## MODIFIED Requirements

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

## ADDED Requirements

### Requirement: A toast notice with an action pauses while held
A toast notice with an action SHALL stay for its own duration, SHALL pause that duration while the pointer is over the toast or keyboard focus is inside it, and SHALL resume it when both have left.

#### Scenario: Action notice paused by hover
- **WHEN** a deletion notice with "Undo" is shown and the user keeps the pointer over the toast for 20 seconds
- **THEN** the toast stays visible, and it disappears once its remaining time has passed after the pointer leaves

### Requirement: Binding deletion waits for an undo window
After the user confirms deleting a binding, the dashboard SHALL remove its card and reduce the account count at once, SHALL show a deletion notice naming the account with an "Undo" action, and SHALL send the deletion to the server only when the 8-second undo window ends. The card SHALL stay hidden from list reloads, searches, and code refreshes while its deletion is pending.

#### Scenario: Deletion completes
- **WHEN** the user confirms deleting `GitHub / alice` and takes no further action
- **THEN** the card disappears, the toast offers "Undo", and about 8 seconds later the deletion request is sent and the binding is gone after a reload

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
