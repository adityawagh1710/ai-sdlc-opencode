## ADDED Requirements

### Requirement: Bounded rate-limiter memory
The in-memory per-key rate limiter SHALL enforce a maximum number of tracked keys. When adding a new key would exceed the cap, it SHALL first evict idle entries and, if still at capacity, evict the least-recently-used entry so memory cannot grow unboundedly under unique-client floods.

#### Scenario: Flood of unique keys stays bounded
- **GIVEN** a rate limiter with a configured maximum key capacity
- **WHEN** more unique client keys than the cap send requests within the idle window
- **THEN** the number of tracked buckets never exceeds the cap

#### Scenario: Active keys keep their limits
- **WHEN** a client key exceeds its rate limit and a different idle key is evicted to make room for a new caller
- **THEN** the active client key remains tracked and continues to receive `429` `rate_limited` with `Retry-After`
