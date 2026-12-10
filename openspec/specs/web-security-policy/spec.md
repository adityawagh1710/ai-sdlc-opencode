# web-security-policy Specification

## Purpose

Defines the browser-facing security every page of the tracker enforces, so external catalog data and third parties can never run code or track users.

## Requirements

### Requirement: Content Security Policy
Every HTML response SHALL carry a CSP with these parts:
- a fresh per-request nonce;
- `default-src 'self'`;
- `script-src 'self' 'nonce-<n>' 'strict-dynamic'`;
- `style-src-elem 'self' 'nonce-<n>'` and `style-src-attr 'unsafe-inline'`;
- `img-src 'self' data: blob:`, `font-src 'self'`, `connect-src 'self'`;
- `object-src 'none'`, `base-uri 'self'`, `form-action 'self'`, `frame-ancestors 'none'`.

The policy SHALL NOT allow `'unsafe-eval'` or inline scripts without a nonce in production.

#### Scenario: Nonce changes per request
- **WHEN** the same page is requested twice
- **THEN** the two responses carry different nonces, and every script tag carries its response's nonce

#### Scenario: Injected script blocked
- **WHEN** a test inserts `<script>` without the nonce into a rendered page
- **THEN** the browser blocks it and reports a CSP violation

#### Scenario: Animations work under the policy
- **WHEN** the home page loads in a browser enforcing the policy
- **THEN** there are no CSP violations in the console, and the card and countdown animations run

### Requirement: Security headers
Every response SHALL include:
- `X-Content-Type-Options: nosniff`;
- `Referrer-Policy: strict-origin-when-cross-origin`;
- `X-Frame-Options: DENY`;
- `Cross-Origin-Opener-Policy: same-origin`;
- a `Permissions-Policy` that disables camera, microphone, geolocation and payment;
- no `X-Powered-By` header.

`Strict-Transport-Security` SHALL be sent only when the app is served over `https`.

#### Scenario: Header set on local http
- **WHEN** `GET /` is served on `http://localhost:3000`
- **THEN** all the listed headers are present, `X-Powered-By` is absent, and HSTS is absent

### Requirement: No third-party resources
Pages SHALL load scripts, styles, fonts and images only from the app's own origin. They SHALL embed no trackers, analytics, iframes or external players.

#### Scenario: Network audit
- **WHEN** Playwright records every request made while loading home, browse and detail
- **THEN** every request goes to the app's own origin

### Requirement: Images are proxied from allow-listed hosts
Poster and backdrop images SHALL be served only through the app's image optimizer. The optimizer SHALL accept only `https://image.tmdb.org/t/p/**`, and SHALL NOT serve SVG.

#### Scenario: Off-list image host
- **WHEN** a request asks the optimizer for an image from `https://evil.example/x.png`
- **THEN** the optimizer refuses it with a `4xx` status, and no request reaches `evil.example`

### Requirement: Safe external links
External links (trailers, provider pages) SHALL be rendered only for `https` URLs on an allow-listed host. They SHALL open in a new tab with `rel="noopener noreferrer"`. Any other URL SHALL render no link.

#### Scenario: Trailer link
- **WHEN** a title has trailer URL `https://www.youtube.com/watch?v=abc`
- **THEN** the trailer button links to it with `target="_blank"` and `rel="noopener noreferrer"`

#### Scenario: Unsafe URL
- **WHEN** a URL is `javascript:alert(1)` or `https://unknown.example`
- **THEN** no link is rendered

### Requirement: Text from outside sources is never HTML
Titles, synopses, cast and other catalog text SHALL be rendered as plain text through React. The codebase SHALL NOT use `dangerouslySetInnerHTML`, and lint SHALL enforce this.

#### Scenario: HTML in a synopsis
- **WHEN** a synopsis contains `<img src=x onerror=alert(1)>`
- **THEN** it is displayed as literal text, and no element is created

#### Scenario: Lint guard
- **WHEN** code uses `dangerouslySetInnerHTML`
- **THEN** the lint job fails

### Requirement: Client storage holds only the theme
The app SHALL store only the theme preference in `localStorage`. It SHALL NOT store catalog data, identifiers or tokens in `localStorage`, `sessionStorage` or IndexedDB.

#### Scenario: Storage audit
- **WHEN** a Playwright test browses home, browse and detail and then inspects storage
- **THEN** `localStorage` contains only the theme key, and the other stores are empty
