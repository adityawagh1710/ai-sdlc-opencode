## MODIFIED Requirements

### Requirement: Performance budgets
Measured by Lighthouse CI on a production build with mobile 4G throttling:
- home, browse and detail SHALL have LCP under 2.6 s, CLS under 0.1 and Total Blocking Time under 200 ms;
- home first-load JavaScript SHALL be at most 200 KB gzipped.

#### Scenario: Budget regression
- **WHEN** a change pushes home first-load JS above 200 KB gzipped, or LCP above 2.6 s
- **THEN** the CI performance job fails
