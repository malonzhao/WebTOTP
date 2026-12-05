## Why

Screen-reader support was never a product requirement. It entered the main specs as a side effect of UI assessments that apply WCAG rules by default: `dashboard-floating-actions` (#19) added accessible names, a group label, and a scenario for announced names, and `improve-web-feedback-i18n-and-accessibility` (#45) added a requirement for distinct accessible names and exposed toggle state. Each new UI change now inherits these requirements and the assessments keep proposing more. The project does not support screen readers and should say so.

## What Changes

- `account-dashboard-actions`: describe the add-account and copy notices as shown rather than announced; replace the refresh button's requirement to expose its unavailable state to assistive technology with a visible unavailable state; replace "Accessible floating buttons" with "Floating button tooltips and keyboard", dropping the accessible-name and group-label requirements and the "Screen reader names follow the language" scenario while keeping tooltips, Escape, and Enter/Space.
- `web-client`: rename "Controls are named and perceivable" to "Controls are perceivable and keyboard-operable", dropping the accessible-name and exposed-state requirements and the password-toggle naming scenario while keeping the contrast thresholds and the arrow-key settings tabs.
- Project `CLAUDE.md`: add a rule that the project does not support screen readers, that changes add no screen-reader-specific requirements, implementation, or acceptance, and that screen-reader items from UI assessments are not adopted. Existing ARIA attributes in the code stay because they also drive styles and browser automation.

## Non-goals

- Removing ARIA attributes, `role` values, or `sr-only` text from the code. Several of them drive styles (`aria-invalid`, `aria-disabled`) or let browser acceptance find controls by name, and Headless UI generates its own.
- Changing keyboard operation, focus management, or contrast requirements. They serve every user and stay.
- Editing archived changes, which are historical records, or the user's global instructions.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `account-dashboard-actions`: notices, the refresh button's unavailable state, and the floating button requirement no longer refer to assistive technology or announcements.
- `web-client`: the controls requirement keeps contrast and keyboard operation and drops accessible names and exposed state.

## Impact

- `openspec/specs/account-dashboard-actions/spec.md` and `openspec/specs/web-client/spec.md` after archive, and the project `CLAUDE.md`.
- No code, test, API, or dependency changes. The in-flight `add-theme-preference` change modifies other `web-client` requirements and does not conflict.
