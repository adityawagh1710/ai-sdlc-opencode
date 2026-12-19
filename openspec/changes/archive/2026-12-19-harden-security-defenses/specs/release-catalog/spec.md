## MODIFIED Requirements

### Requirement: Release data is safe to render
Title and release records SHALL contain only plain-text fields and `https` URLs. A poster, backdrop, trailer or reference URL that is not `https`, or whose host is not on its allow-list, MUST be returned as null.

#### Scenario: Unsafe trailer URL
- **WHEN** a stored trailer URL is `http://example.com/t` or `javascript:alert(1)`
- **THEN** the API returns `trailer_url: null` for that title

#### Scenario: Unsafe reference URL
- **WHEN** a stored curated release `reference_url` is `http://example.com/r`, `javascript:alert(1)`, or on a host not in the reference allow-list
- **THEN** `GET /api/releases/{id}` returns `reference_url: null` for that release
