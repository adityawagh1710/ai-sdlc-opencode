## MODIFIED Requirements

### Requirement: Imagery
Posters SHALL use a fixed 2:3 ratio, responsive `srcset` sizes, lazy loading below the fold and a blur placeholder. The hero image SHALL load with high priority. When a poster is missing, built-in fallback artwork SHALL be shown. When a backdrop is missing, the detail page SHALL show no hero image, and the poster SHALL load with high priority instead.

#### Scenario: Missing poster
- **WHEN** a title has `poster_url: null`
- **THEN** the card shows the fallback artwork in the same 2:3 box, and the layout does not shift

#### Scenario: Missing backdrop
- **WHEN** a user opens the detail page of a title with `backdrop_url: null`
- **THEN** no hero image or fallback backdrop is shown, and the poster loads with high priority
