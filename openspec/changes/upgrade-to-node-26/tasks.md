# Tasks

## 1. Move the runtime to Node 26

- [x] 1.1 Set `NODE_VERSION: '26'` in `/.github/workflows/ci.yml` and `/.github/workflows/security.yml`. Verify that `grep -rn "NODE_VERSION: '22'" /.github` returns nothing and that both workflow files still parse with `actionlint` (or `npx yaml-lint` if actionlint is unavailable)
- [x] 1.2 Pin `ARG NODE_IMAGE=node:26-bookworm-slim@sha256:<digest>` in `Dockerfile`, resolving the digest with `docker buildx imagetools inspect node:26-bookworm-slim`. Verify that `hadolint Dockerfile` is clean and that `docker run --rm <image> node -v` prints `v26.`
- [x] 1.3 Set `engines.node` to `>=26` in `package.json`, add `.nvmrc` containing `26`, and update `/README.md`, `docs/deployment.md` (if it names a Node version) and the toolchain line in `/openspec/config.yaml`. Verify with `grep -rn "Node 22" README.md docs openspec/config.yaml` returning nothing
- [x] 1.4 Bump `@types/node` to the latest 26.x and refresh `package-lock.json` under Node 26. Verify that `npm ci`, `npm run lint`, `npm run typecheck`, `npm run test:coverage` (TS ≥ 80%) and `npm run build` all pass on Node 26

## 2. Dependabot configuration

- [x] 2.1 In `/.github/dependabot.yml`, add npm `ignore` entries for `version-update:semver-major` on `eslint` (and `@eslint/js` if it is a direct dependency) and on `@types/node`, keeping the existing minor and patch grouping. Verify that the file validates against the Dependabot schema (`npx @bugron/validate-dependabot-yaml` or GitHub's config check on the PR) and that `npm run lint` still uses eslint 9

## 3. Verification and CI

- [ ] 3.1 On Node 26 against a production build, run Playwright e2e (full suite) and `npm run -s perf:lighthouse`, plus the Docker checks (`scripts/check-image.sh`, `scripts/check-runtime.sh`, Trivy). Verify that all pass with no budget or threshold changed, and that `npm audit` reports no new high or critical issues
- [ ] 3.2 Confirm the full CI pipeline is green for this change, on the pull request checks page: lint, unit, perf, e2e, docker and security pass, and TypeScript and Go coverage are both at least 80%

## Workflow follow-up

- Close Dependabot PRs #1 (eslint 10, blocked upstream) and #2 (`@types/node` 26, superseded) with a comment once this change merges.
- Optionally turn on Dependabot alerts and security updates in the repository settings (Settings → Code security).
- Archive `upgrade-to-node-26` after its PR merges.
