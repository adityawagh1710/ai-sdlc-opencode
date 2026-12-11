# Spec Delta

## ADDED Requirements

### Requirement: Hero carousel progress segments
A hero carousel's slide buttons SHALL appear as a row of progress segments: slides before the current one full, later ones empty. While the carousel rotates on its own, the current segment SHALL fill over the advance interval. While it is paused, the fill SHALL freeze; when rotation resumes, the fill and the wait for the next slide SHALL restart together. While rotation is stopped, the current segment SHALL be solid and SHALL NOT fill.

#### Scenario: Fill while rotating
- **WHEN** the home page shows a three-slide carousel that is rotating on its own, on its second slide
- **THEN** the first segment is full, the second segment is filling, and the third is empty

#### Scenario: Paused fill restarts with the timer
- **WHEN** a mouse user hovers the carousel partway through a slide and then moves the pointer away
- **THEN** the fill freezes while hovered, and after the pointer leaves the current segment fills again from empty and the next slide appears 2 seconds later

#### Scenario: Stopped carousel
- **WHEN** a user presses the next button
- **THEN** the new current segment is solid, no segment fills, and the slide buttons keep their labels and current marking

#### Scenario: Reduced motion
- **WHEN** the OS setting "reduce motion" is on
- **THEN** the current segment is solid and no segment animates

### Requirement: Hero carousel backdrop zoom
While a home hero carousel rotates on its own, the current slide's backdrop SHALL zoom in slowly to 105% over the advance interval, animating only `transform`. The zoom SHALL freeze while the carousel is paused, restart with the slide when rotation resumes, and SHALL NOT run while rotation is stopped or when the user prefers reduced motion. Backdrops outside the home carousel, including the title page's, SHALL NOT zoom.

#### Scenario: Zoom while rotating
- **WHEN** the home carousel is rotating on its own
- **THEN** the current slide's backdrop scales up gradually, and no other slide's backdrop is animating

#### Scenario: No zoom on the title page
- **WHEN** a user opens a title page that has a backdrop
- **THEN** its backdrop does not zoom

#### Scenario: Reduced motion
- **WHEN** the OS setting "reduce motion" is on
- **THEN** no backdrop zooms and the layout is unchanged
