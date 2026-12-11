# Spec Delta

## MODIFIED Requirements

### Requirement: Read responses support HTTP caching
List, suggestion and detail responses SHALL include an `ETag` derived from the catalog data version and the normalised request. They SHALL also include `Cache-Control: public, max-age=60, stale-while-revalidate=600`. A request whose `If-None-Match` matches the current ETag SHALL receive `304` with no body. `If-None-Match: *` SHALL match only an existing title, so an unknown title still gets `404`.

#### Scenario: Unchanged data
- **WHEN** a client repeats a list request with `If-None-Match` set to the ETag it received, and no sync has run since
- **THEN** the response is `304 Not Modified` with no body

#### Scenario: Data changed
- **WHEN** a sync changes the catalog and the client repeats the request with the old ETag
- **THEN** the response is `200` with a new ETag


#### Scenario: Wildcard validator for an unknown title
- **WHEN** a client requests `GET /api/releases/99999999` with `If-None-Match: *`
- **THEN** the response is `404` with code `not_found`, not `304`
