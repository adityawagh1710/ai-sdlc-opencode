# Spec Delta

## ADDED Requirements

### Requirement: Sign-in screens recover from errors in place
After an error on the email step, the fields SHALL keep what the user entered. After a wrong code, the code boxes SHALL be cleared and focus SHALL return to the first box.

#### Scenario: Email step keeps its values after an error
- **WHEN** a user submits the sign-up form with email, display name and consent, and the request fails
- **THEN** the error is shown, and the email, display name and consent box still hold what the user entered

#### Scenario: Wrong code returns focus
- **WHEN** a keyboard user enters a wrong code
- **THEN** the boxes are cleared, and focus is on the first box
