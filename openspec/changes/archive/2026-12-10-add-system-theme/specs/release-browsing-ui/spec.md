# Spec Delta

## MODIFIED Requirements

### Requirement: Theme
The UI SHALL offer Light, Dark and System themes in a keyboard-accessible header menu that marks the current choice. System SHALL follow the device appearance, track it live, and be the default when nothing is saved. Light or Dark SHALL persist in `localStorage`; System SHALL clear it. Every choice SHALL apply before first paint, with no flash of the wrong theme.

#### Scenario: Returning user prefers light
- **WHEN** a user who chose light reloads the page
- **THEN** the first paint is already light

#### Scenario: First visit follows the device
- **WHEN** a visitor with no saved choice loads a page on a device set to light appearance
- **THEN** the first paint is already light, and the menu marks System as the current choice

#### Scenario: Saved choice overrides the device
- **WHEN** a user who chose dark loads a page on a device set to light appearance
- **THEN** the page is dark

#### Scenario: System tracks a device change
- **WHEN** System is chosen and the device appearance changes from light to dark while the page is open
- **THEN** the page switches to dark without a reload

#### Scenario: Choosing System clears the saved choice
- **WHEN** a user who had chosen light picks System from the menu
- **THEN** no theme value remains in `localStorage` and the page follows the device appearance

#### Scenario: Menu is keyboard accessible
- **WHEN** a keyboard user opens the theme menu from the header
- **THEN** they can move between Light, Dark and System with the arrow keys, select one with Enter, and the menu marks it as checked for assistive technology

#### Scenario: Storage is unavailable
- **WHEN** `localStorage` throws (for example in private mode) and the user picks Light
- **THEN** the page still switches to light for this page view, and on the next load it follows the device appearance
