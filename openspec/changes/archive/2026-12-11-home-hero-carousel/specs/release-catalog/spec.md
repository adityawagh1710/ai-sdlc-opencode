# Spec Delta

## MODIFIED Requirements

### Requirement: List titles

The system SHALL expose `GET /api/releases` returning JSON with these fields:
- `items`: title summaries, each with its matching releases and its `backdrop_url` (null when the title has none);
- `page`, `page_size` and `total` (the number of matching titles);
- `last_updated`: the time of the latest successful sync, or null.

By default it SHALL return non-stale titles that have at least one upcoming release, page 1, page size 20, sorted by `date_asc`.

#### Scenario: Default listing

- **WHEN** a client calls `GET /api/releases` with no parameters
- **THEN** the response is `200` with up to 20 titles that have an upcoming release, plus `page` 1, `page_size` 20 and the total match count

#### Scenario: Backdrop in summaries

- **WHEN** a listed title has a TMDB backdrop and another has none
- **THEN** the first item's `backdrop_url` is its `https://image.tmdb.org/t/p/` URL, and the second's is null

#### Scenario: Unsafe backdrop URL

- **WHEN** a stored backdrop URL is not `https` or its host is not on the allow-list
- **THEN** that item's `backdrop_url` is null

#### Scenario: Invalid parameter

- **WHEN** a client calls `GET /api/releases?page_size=0`
- **THEN** the response is `400` with error code `invalid_param` in the `{"error":{"code","message"}}` envelope, and no items are returned
