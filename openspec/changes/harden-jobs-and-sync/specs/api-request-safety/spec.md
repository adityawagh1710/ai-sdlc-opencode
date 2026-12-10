# Spec Delta

## MODIFIED Requirements

### Requirement: Request size and time limits
API endpoints SHALL reject request bodies over 16 KB with `413`, whether or not the size is declared up front, and reject URLs with a query string over 2 KB with `414`. Database work for a request SHALL stop after 5 seconds, returning `503`. The bearer-token jobs (sync, reminders and maintenance) are exempt from the 5-second limit, since their work is expected to run longer.

#### Scenario: Oversized body
- **WHEN** a client sends a 1 MB body to any API endpoint
- **THEN** the response is `413` with code `payload_too_large` and the body is not processed

#### Scenario: Oversized chunked body
- **WHEN** a client sends a 1 MB JSON body with chunked transfer encoding and no `Content-Length` to a JSON endpoint
- **THEN** the response is `413` with code `payload_too_large` in the `{"error":{"code","message"}}` envelope, not `400`

#### Scenario: Long job is not cut off
- **WHEN** the scheduler calls the sync job and the run takes longer than 5 seconds
- **THEN** the run completes and is recorded, with no `503`

## ADDED Requirements

### Requirement: Internal revalidate endpoint guards
`POST /api/internal/revalidate` SHALL require the sync bearer token, compared in constant time. Every response SHALL carry `Cache-Control: no-store`. A declared body over 16 KB SHALL get `413` `payload_too_large`. Calls with a missing or wrong token SHALL get `401` `unauthorized`, or `429` `rate_limited` with `Retry-After` once their own bucket is exhausted, and SHALL NOT limit calls with the valid token.

#### Scenario: Bad-token flood does not block the sync
- **WHEN** a local process sends 50 requests with a wrong token within a minute, and the scheduler then calls with the sync token
- **THEN** the bad calls get `401` or `429` in the `{"error":{"code","message"}}` envelope, and the scheduler's call gets `204`

#### Scenario: Responses are never cached
- **WHEN** any call is made to the endpoint
- **THEN** the response has `Cache-Control: no-store`

#### Scenario: Oversized body
- **WHEN** a client sends a request declaring a 1 MB body
- **THEN** the response is `413` with code `payload_too_large`, and nothing is revalidated
