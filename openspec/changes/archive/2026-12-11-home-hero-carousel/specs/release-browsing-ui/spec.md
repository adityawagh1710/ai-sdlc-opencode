# Spec Delta

## MODIFIED Requirements

### Requirement: Home page groups upcoming titles

The home page SHALL show a hero carousel of the most anticipated titles, followed by rows titled "Releasing this week", "Coming this month" and "Later".
- The carousel holds up to 5 titles with a `day`-precision release in the next 7 IST days, by popularity (highest first), ties by lower id.
- Rows are bucketed by each title's earliest upcoming release in IST.
- Month-precision and TBA titles appear only in "Later".

#### Scenario: Hero selection

- **WHEN** three titles release in the next 7 days with popularity 10, 50 and 30
- **THEN** the carousel has three slides, in the order 50, 30, 10, and each slide shows its title's backdrop, poster, platform chips, date, a live countdown and the watchlist button

#### Scenario: More than five candidates

- **WHEN** eight titles release in the next 7 days
- **THEN** the carousel shows the five most popular, and the other three appear only in their rows

#### Scenario: Single candidate

- **WHEN** exactly one title releases in the next 7 days
- **THEN** the hero shows that title as one banner, with no slide buttons, previous or next buttons, or pause button

#### Scenario: No release this week

- **WHEN** no title has a `day`-precision release in the next 7 days
- **THEN** the hero is omitted, and the page starts with the first non-empty row

#### Scenario: IST bucketing at midnight

- **WHEN** a release is at 18:45 UTC on a Sunday, which is 00:15 IST on Monday
- **THEN** it is grouped by the Monday IST date

### Requirement: Imagery

Posters SHALL use a fixed 2:3 ratio, responsive `srcset` sizes, lazy loading below the fold and a blur placeholder. When a poster is missing, built-in fallback artwork SHALL be shown. The home and detail heroes SHALL show the title's backdrop under a gradient; without one they SHALL show a plain panel and no fallback backdrop. Only one hero image SHALL load with high priority: the backdrop, or the poster when there is no backdrop. Later carousel slides SHALL load their images lazily.

#### Scenario: Missing poster

- **WHEN** a title has `poster_url: null`
- **THEN** the card shows the fallback artwork in the same 2:3 box, and the layout does not shift

#### Scenario: Missing backdrop

- **WHEN** a user opens the detail page of a title with `backdrop_url: null`
- **THEN** no hero image or fallback backdrop is shown, and the poster loads with high priority

#### Scenario: Home hero backdrop

- **WHEN** the first carousel slide's title has a backdrop
- **THEN** the slide shows it under the gradient, the backdrop loads with high priority, and the slide's poster does not

#### Scenario: Later slides load lazily

- **WHEN** the home page loads with a five-slide carousel
- **THEN** only the first slide's images are requested before the user or the carousel moves to another slide, and no later slide image has high priority

## ADDED Requirements

### Requirement: Hero carousel controls

A hero carousel of two or more slides SHALL offer a pause or play button, previous and next buttons, and one button per slide naming its title. All controls SHALL work by keyboard with visible focus. The carousel SHALL be announced as a carousel, and each slide as "slide N of M". Touch users SHALL be able to swipe between slides. Every slide SHALL have the same height, so changing slides never shifts the page layout.

#### Scenario: Keyboard navigation

- **WHEN** a keyboard user tabs to the carousel's next button and presses Enter
- **THEN** the second slide is shown, its slide button is marked current, and focus stays on the next button

#### Scenario: Slide buttons

- **WHEN** a user activates the button for slide 4
- **THEN** slide 4 is shown and announced as "4 of 5"

#### Scenario: Layout stays stable

- **WHEN** the carousel moves between a slide with a backdrop and one without
- **THEN** the hero's height and the position of the rows below it do not change

### Requirement: Hero carousel motion

A hero carousel of two or more slides SHALL advance every 7 seconds, wrapping from the last slide to the first. It SHALL pause while the pointer is over it, while focus is inside it, and while the page is hidden. It SHALL stop once the user activates any carousel control or swipes, until the user presses play. It SHALL never advance on its own when the user prefers reduced motion. While advancing on its own, slide changes SHALL NOT be announced to screen readers.

#### Scenario: Auto-advance

- **WHEN** the home page shows a three-slide carousel and the user does nothing for 7 seconds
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
