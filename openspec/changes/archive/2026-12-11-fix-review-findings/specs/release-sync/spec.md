# Spec Delta

## ADDED Requirements

### Requirement: An empty Watchmode source list is a partial fetch
A Watchmode run whose source list is empty, or maps to no catalog platform, SHALL count as only partly fetched, so none of its releases are marked stale in that run.

#### Scenario: Watchmode returns no usable sources
- **WHEN** Watchmode's source list comes back empty, or none of its sources maps to a catalog platform
- **THEN** the Watchmode batch is incomplete, and no Watchmode releases are marked stale in that run
