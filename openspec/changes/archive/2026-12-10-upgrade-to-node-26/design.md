# Design

## Context

- Node 22 is pinned in four places:
  - `NODE_VERSION: '22'` in `/.github/workflows/ci.yml` and `/.github/workflows/security.yml`, used by every `setup-node` step;
  - `ARG NODE_IMAGE=node:22-bookworm-slim@sha256:…` in `Dockerfile`, for both the build and runtime stages;
  - `"engines": { "node": ">=22" }` in `package.json`;
  - prose in `/README.md` and `/openspec/config.yaml`.
- `/.github/dependabot.yml` groups npm minor and patch updates and leaves majors as separate PRs. That's how the eslint 10 and `@types/node` 26 PRs appeared.
- This change touches no `internal/` package. The Go side builds with the Go toolchain and is unaffected.

See proposal.md for motivation. There are no spec deltas (`skip_specs: true`).

## Goals / Non-Goals

**Goals:**
- One Node major everywhere (local, CI, Docker), with `@types/node` on that same major.
- Dependabot keeps proposing minor and patch updates, and stops proposing majors we have decided to hold.

**Non-Goals:**
- ESLint 10. It is blocked upstream by `eslint-plugin-jsx-a11y`. Forcing it with `overrides` or `--legacy-peer-deps` would run an unsupported plugin set; lowering lint rules is not an option.
- Upgrading Next, React or Go.
- Enabling Dependabot alerts. That is a repository setting (currently off), so the user would turn it on separately.

## Decisions

### D1. Node 26 LTS everywhere (deviation from project context)
The project context fixed the toolchain at Node 22. The user decided on 2026-12-10 to move to Node 26, which became the active LTS on 2026-12-07. It is the floor, not a range: `engines.node` becomes `>=26`, CI and Docker pin major 26, and a new `.nvmrc` holds `26`. Packages on the critical path all accept 26: Next 16.5.1 (`>=20.9.0`), Vitest 5.1.2 (`>=26.0.0` in its range), Playwright 1.65 (`>=20`) and `@lhci/cli` 0.16 (`>=22.19.0`).

Alternative considered: keep Node 22 and hold `@types/node` at 22. Rejected by the user in favour of staying current.

### D2. Pin the Docker image by digest
Resolve the current `node:26-bookworm-slim` digest when implementing, and pin it the same way the Node 22 image is pinned today, so Trivy scans and rebuilds stay reproducible. Both stages keep sharing the one `NODE_IMAGE` arg.

### D3. Dependabot `ignore` rules
In `/.github/dependabot.yml`, for the npm ecosystem:
- ignore `version-update:semver-major` for `eslint` (and `@eslint/js` if present) until `eslint-config-next` supports ESLint 10;
- ignore `version-update:semver-major` for `@types/node`, so its major moves only with the runtime, in a deliberate change like this one.

Minor and patch grouping stays as it is.

### D4. Supersede rather than merge the Dependabot PRs
Do the `@types/node` bump in this change's branch, together with the runtime move, so CI checks the pair together. Then close #1 and #2 with a comment pointing at the reason.

## Risks / Trade-offs

- **[Risk]** A transitive dependency breaks on Node 26 (native modules, or newly deprecated APIs). → The full CI runs on 26: unit, e2e, perf, docker and the security workflow. `npm ci` would surface engine conflicts. The SQLite driver is Go (`modernc`), so there are no Node native modules on the data path.
- **[Risk]** Lighthouse numbers shift with a new V8. → Budgets stay unchanged, and the perf job is the check.
- **[Risk]** Developers on Node 24 or earlier get an `engines` warning or error. → `.nvmrc` and the README tell them what to install. This is the BREAKING note in the proposal.
- **[Trade-off]** Holding eslint majors means a security fix in eslint 10 would not arrive automatically. → eslint is a dev-only tool that never ships in the image. Revisit when `eslint-config-next` updates.

## Migration Plan

- Local: `nvm install 26 && nvm use` in `ott-upcomings/`, then `npm ci`.
- Rollback: revert the change. All pins return to 22 in one commit.
