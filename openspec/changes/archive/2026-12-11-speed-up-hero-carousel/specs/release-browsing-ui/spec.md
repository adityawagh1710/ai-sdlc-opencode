# Spec Delta

## MODIFIED Requirements

### Requirement: Hero carousel motion
A hero carousel of two or more slides SHALL advance every 2 seconds, wrapping from the last slide to the first. It SHALL pause while the pointer is over it, while focus is inside it, and while the page is hidden. It SHALL stop once the user activates any carousel control or swipes, until the user presses play. It SHALL never advance on its own when the user prefers reduced motion. While advancing on its own, slide changes SHALL NOT be announced to screen readers.

#### Scenario: Auto-advance
- **WHEN** the home page shows a three-slide carousel and the user does nothing for 2 seconds
- **THEN** the second slide is shown

#### Scenario: Pause on focus
- **WHEN** a keyboard user moves focus into the carousel
- **THEN** it stops advancing until focus leaves it

#### Scenario: Interaction stops rotation
- **WHEN** a user presses the previous button once
- **THEN** the previous slide is shown, the pause button changes to play, and the carousel does not advance on its own until the user presses play

#### Scenario: Reduced motion
- **WHEN** the OS setting "reduce motion" is on
- **THEN** the carousel shows the first slide and never advances on its own, and the controls still change slides
