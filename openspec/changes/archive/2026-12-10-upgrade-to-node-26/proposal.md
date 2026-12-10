# Proposal

## Why

Dependabot opened two major-version updates. `@types/node` 26 passes CI, but it describes Node 26 APIs while the app runs on Node 22, so code could type-check against APIs that crash at runtime. Node 26 is now the active LTS (26.15.0, "Lithium", 2026-12-07). Moving the runtime to 26 lets us take the types update honestly and stay on a supported line. `eslint` 10 cannot be taken yet: `eslint-plugin-jsx-a11y` 6.10.2, pulled in by `eslint-config-next` 16.5.1, rejects it, so `npm ci` fails.

## What Changes

- Run the app, CI and the Docker image on Node 26:
  - `NODE_VERSION` in `/.github/workflows/ci.yml` and `/.github/workflows/security.yml`;
  - the pinned `node:26-bookworm-slim` image digest in `Dockerfile`;
  - `engines.node` set to `>=26`;
  - a new `.nvmrc`;
  - the README.
- Take `@types/node` 26 and supersede Dependabot's PR.
- Hold `eslint` at 9.x: close Dependabot's eslint 10 PR and tell Dependabot to skip eslint majors until `eslint-config-next` supports them.
- Keep `@types/node` majors in step with the runtime from now on, so Dependabot never again proposes types newer than the runtime.
- **BREAKING (developer setup):** local development needs Node 26. Node 22 and 24 fail the `engines` check.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

None. This is a toolchain change with no user-visible behavior, so `skip_specs: true` is set.

## Impact

- **Files:**
  - `/.github/workflows/ci.yml`, `/.github/workflows/security.yml` and `/.github/dependabot.yml`;
  - `Dockerfile`, `package.json`, `package-lock.json`, a new `.nvmrc`;
  - `/README.md` and `docs/deployment.md`;
  - the project context in `/openspec/config.yaml`, which says "Node 22".
- **Dependencies:** `@types/node` 22.20.7 → 26.x. No runtime dependency changes. Next 16.5.1 (`>=20.9`), Vitest 5.1.2, Playwright 1.65 and `@lhci/cli` 0.16 all accept Node 26.
- **Go side:** unaffected. Go route handlers compile with the Go toolchain, not Node.
- **Depends on:** `add-docker-deployment` (archived), which pinned the Node image.
- **Manual steps for the user:**
  - install Node 26 locally (for example `nvm install 26 && nvm use`); this machine has 24.21.0;
  - close Dependabot PRs #1 (eslint 10) and #2 (`@types/node` 26) once this change merges, or let the merged lockfile supersede #2.
