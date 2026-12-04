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
- **THEN** the dialog closes, the search query is cleared, the account list reloads, and the "Account added" notice is announced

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
"Refresh all codes" SHALL be marked unavailable when no accounts are loaded. It SHALL show a busy indication while a refresh the user started is pending, and activation SHALL have no effect while it is unavailable or busy. In both states the button SHALL stay focusable and expose its unavailable state to assistive technology.

#### Scenario: No accounts loaded
- **WHEN** no accounts are loaded, including while the first page is loading or after it failed to load
- **THEN** "Refresh all codes" is announced as unavailable and activating it sends no request

#### Scenario: Busy while user-started refresh is pending
- **GIVEN** the user activated "Refresh all codes" and the resulting request has not completed
- **WHEN** the user activates the button again
- **THEN** the button shows its busy indication, no additional request is sent, and keyboard focus stays on the button

### Requirement: Per-account actions menu
Each account card SHALL keep its actions menu with "Delete binding" and the bound date. The menu SHALL NOT contain a refresh item. The copy-code button and the countdown status on each card SHALL be unchanged.

#### Scenario: Card menu without refresh
- **WHEN** the user opens an account card's actions menu
- **THEN** the menu shows "Delete binding" and the bound date, and no refresh item

#### Scenario: Copy remains available on the card
- **WHEN** the user activates a card's copy button while its code is valid
- **THEN** the code is copied and the existing copied notice is announced

### Requirement: Automatic code refresh is independent of the floating group
The dashboard SHALL keep refreshing expired codes automatically, including after the page becomes visible again, the browser comes back online, or the page is restored, without the user activating "Refresh all codes".

#### Scenario: Codes rotate without manual refresh
- **WHEN** a displayed code reaches the end of its validity window while the page is visible
- **THEN** a new code and countdown appear without any user action

### Requirement: Accessible floating buttons
Each floating button SHALL have an accessible name in the current interface language. The group SHALL have an accessible group label. Each button SHALL show a visible text tooltip with its name on pointer hover and on keyboard focus. The tooltip SHALL stay visible while the pointer is over it and SHALL be dismissible with Escape without moving focus. Both buttons SHALL be operable with Enter and Space.

#### Scenario: Screen reader names follow the language
- **WHEN** the interface language is switched between Simplified Chinese, Traditional Chinese, and English
- **THEN** the group label and both button names are announced in the selected language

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
