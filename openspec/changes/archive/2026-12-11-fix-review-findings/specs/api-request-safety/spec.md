# Spec Delta

## MODIFIED Requirements

### Requirement: Uniform error envelope
Every API error SHALL be JSON of the form `{"error":{"code":"<code>","message":"<message>"}}` with an appropriate status. Messages MUST be generic and MUST NOT include stack traces, SQL, file paths or internal identifiers. A JSON body that parses but has a field of the wrong type SHALL get code `invalid_param`; `invalid_body` is for a body that is not valid JSON.

#### Scenario: Validation failure
- **WHEN** a request has an invalid query parameter
- **THEN** the response is `400` with `Content-Type: application/json` and `{"error":{"code":"invalid_param","message":...}}` naming the parameter but not echoing raw input

#### Scenario: Unexpected server failure
- **WHEN** a handler hits an unexpected error
- **THEN** the response is `500` with code `internal` and a generic message, and the detail is written only to the server log


#### Scenario: Wrongly typed body field
- **WHEN** a client PUTs `{"title_id":"abc"}` to `/api/watchlist`
- **THEN** the response is `400` with code `invalid_param`, as for `title_id=abc` in a query string
