# Proposal

## Why

The repository root mixes the application with planning and agent tooling: `openspec/`, `.agents/`, `.claude/`, `.grok/`, `.kiro/`. The user wants all application code in its own directory, `ott-upcomings/`, so the app is self-contained and the root holds only repo-wide files. Doing this now, while only the scaffold exists (6 of 34 tasks of `add-releases-catalog-api` are done), keeps the move small and cheap.

## What Changes

- Create `ott-upcomings/` as the application root, and move every application file into it:
  - `app/`, `internal/`, `scripts/`, `data/`;
  - `package.json`, `package-lock.json`, `go.mod`, `go.sum`;
  - `next.config.ts`, `tsconfig.json`, `postcss.config.mjs`, `vitest.config.ts`, `eslint.config.mjs`;
  - `.prettierrc.json`, `.prettierignore`, `.golangci.yml`, `.env.example`;
  - the Next-managed `AGENTS.md`.
- Keep repo-wide files at the root: `openspec/`, the agent skill folders, `.git`, and a root `.gitignore`. A future `.github/` also stays at the root, because GitHub Actions and Dependabot only read it there; its workflows run with `working-directory: ott-upcomings`.
- Regenerate build outputs inside the new directory instead of moving them: `node_modules`, `.next`, `next-env.d.ts`, `tsconfig.tsbuildinfo` and `coverage`.
- Record in `openspec/config.yaml` that every application path in OpenSpec artifacts is relative to `ott-upcomings/`, and update the few artifacts that name repo-root locations (CI files, Docker build context).
- No behaviour changes. No API, UI or data contract changes.

## Capabilities

### New Capabilities
- None.

### Modified Capabilities
- None. This is a pure restructure with no spec-level behaviour change, so the change sets `skip_specs: true`.

## Impact

- Depends on: none to start, but it must be applied **before** any further task of `add-releases-catalog-api`, which is paused at 6 of 34 tasks. Its completed tasks (scaffold, ignore files, lint/format/typecheck, Vitest gate, Go coverage gate) are re-verified from the new directory.
- Affected:
  - every path in the in-flight changes, now read as relative to `ott-upcomings/`;
  - planned CI workflows (`working-directory`) and the planned Docker build context (`ott-upcomings/`).
- Developer workflow: commands run from `ott-upcomings/` (`cd ott-upcomings && npm run dev`).
- Needs from the user: nothing. No external accounts or keys. A local `.env`, if created by then, moves with the app into `ott-upcomings/.env`.
