## MODIFIED Requirements

### Requirement: Save to list picker
Next to the watchlist toggle, a "Save to list..." button, named "Save {title} to a list" for assistive tech, SHALL open a picker showing all of the user's lists as checkboxes, ticked for lists holding the title. Toggling a box SHALL add or remove the title on that list. The picker's code SHALL load on the first hover, focus or open of the button, and the picker SHALL be keyboard operable. Signed-out visitors SHALL NOT see the button.

#### Scenario: Save to a named list
- **WHEN** a user opens "Save to list..." on title 42 and ticks "Kids"
- **THEN** title 42 is added to "Kids", the box stays ticked, and the title shows the filled state

#### Scenario: Picker from the keyboard
- **WHEN** a keyboard user focuses "Save to list...", presses Enter, arrows to "Kids" and presses Space
- **THEN** the picker opens with focus inside it, and title 42 is added to "Kids"

#### Scenario: No picker code for signed-out visitors
- **WHEN** a signed-out visitor loads `/browse`
- **THEN** no picker code is downloaded, and first-load JavaScript stays within the existing budget

#### Scenario: Picker code loads on intent
- **WHEN** a signed-in user loads `/browse` and then hovers the "Save to list..." button of a title
- **THEN** no picker code is downloaded before the hover, and it is downloaded once the hover starts
