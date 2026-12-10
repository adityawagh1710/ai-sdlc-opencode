## ADDED Requirements

### Requirement: Secret rotation
The server secret SHALL be rotatable without signing anyone out of a pending code or breaking sent unsubscribe links. With `AUTH_SECRET_PREVIOUS` set, codes and unsubscribe tokens SHALL be issued with the current secret and accepted when they verify under either secret. `AUTH_SECRET_PREVIOUS` SHALL be at least 32 bytes and differ from `AUTH_SECRET`, or the app SHALL refuse to start.

#### Scenario: Code issued before rotation
- **WHEN** a code is issued, the operator moves the old secret to `AUTH_SECRET_PREVIOUS` and sets a new `AUTH_SECRET`, and the user then enters the code within 10 minutes
- **THEN** the user is signed in

#### Scenario: Unsubscribe link from before rotation
- **WHEN** a reminder email was sent before the rotation and its unsubscribe link is used afterwards
- **THEN** reminder emails are turned off for that user

#### Scenario: Invalid previous secret
- **WHEN** `AUTH_SECRET_PREVIOUS` equals `AUTH_SECRET` or is shorter than 32 bytes
- **THEN** the app refuses to start and names the variable
