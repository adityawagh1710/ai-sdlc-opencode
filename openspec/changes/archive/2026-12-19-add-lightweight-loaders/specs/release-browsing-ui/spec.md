## MODIFIED Requirements

### Requirement: Loading, empty and error states
Pages SHALL stream layout-matched shimmer skeletons when reads exceed 100 ms, and render directly without a skeleton when ready within 100 ms. Client navigations SHALL show a non-blocking top progress bar without adding `app/loading.tsx`. In-flight search suggestions, filter transitions, and mutating controls SHALL show subtle pending feedback (`aria-busy` / spinner / dimming) without shifting layout. Empty results SHALL offer "Clear filters", and failures SHALL show a retryable error.

#### Scenario: Slow catalog read
- **WHEN** the catalog read for a page takes longer than 100 ms
- **THEN** the page frame and a layout-matched shimmer skeleton are sent first, and the content replaces the skeleton when it arrives

#### Scenario: Fast catalog read
- **WHEN** the catalog read for a page completes within 100 ms
- **THEN** the content is part of the initial HTML and no skeleton is shown

#### Scenario: No results
- **WHEN** filters match no titles
- **THEN** the page shows an empty state with a "Clear filters" button that resets the URL to `/browse`

#### Scenario: API unavailable
- **WHEN** the catalog API fails
- **THEN** the page shows an error state with a "Try again" button, and no stack trace or status code text

#### Scenario: Client navigation pending
- **WHEN** a user activates an internal link whose destination takes time to respond (such as `/title/[id]`)
- **THEN** a thin top progress bar appears using `transform` animation without shifting page layout or blocking interaction

#### Scenario: Search suggestion request in flight
- **WHEN** the search box is waiting for `/api/releases/suggest` to respond
- **THEN** an inline spinner appears inside the search input slot without changing the input's width

#### Scenario: Mutating control pending
- **WHEN** a user submits an auth, watchlist, list, or account action that is in flight
- **THEN** the control sets `aria-busy="true"`, stays disabled until completion, and shows an inline spinner without shifting button layout

#### Scenario: Reduced motion disables loader animation
- **WHEN** the OS setting "reduce motion" is enabled
- **THEN** shimmer skeletons, spinners, and the navigation progress bar remain visible as static indicators with animations disabled
