# Spec Delta

## MODIFIED Requirements

### Requirement: Per-account actions menu
Each account card SHALL keep its actions menu with "Delete binding" and the bound date. The menu SHALL NOT contain a refresh item. Each card SHALL keep its copy-code button and its countdown status text; the copy, countdown, and toast requirements below add to them.

#### Scenario: Card menu without refresh
- **WHEN** the user opens an account card's actions menu
- **THEN** the menu shows "Delete binding" and the bound date, and no refresh item

#### Scenario: Copy remains available on the card
- **WHEN** the user activates a card's copy button while its code is valid
- **THEN** the code is copied and the copied notice is shown

## ADDED Requirements

### Requirement: Copy a code by clicking it
A pointer click on a card's displayed code SHALL copy that code, as the copy button does. A click SHALL NOT copy while the code is not valid or when it ends a text selection inside the code. Manual text selection of the code SHALL remain possible. The copy button SHALL remain the keyboard control for copying.

#### Scenario: Click the code
- **WHEN** the user clicks the digits of a card whose code is valid
- **THEN** the clipboard contains the six digits without a space and the copied notice is shown

#### Scenario: Select the code by dragging
- **WHEN** the user drags across the digits to select them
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
Dashboard action notices (copied, copy failed, account added, deleted, and success after saving a platform or settings) SHALL appear in a toast fixed near the bottom of the viewport, in the current interface language. A new notice SHALL replace the shown one. The toast SHALL disappear five seconds after its latest notice. The dashboard SHALL NOT show these notices in a line above the account grid.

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
The toast SHALL NOT overlap the floating action group, SHALL NOT take keyboard focus, and SHALL wrap long text without horizontal scrolling. Its text SHALL have at least 4.5:1 contrast in both themes.

#### Scenario: Narrow viewport
- **WHEN** a notice naming a long account is shown on a 375-pixel-wide viewport
- **THEN** the toast wraps its text, stays clear of both floating buttons, and the page does not scroll horizontally

#### Scenario: Focus stays put
- **WHEN** a toast appears while focus is on a card's copy button
- **THEN** focus remains on the copy button
