# Design

## Context

Current root, observed 2026-12-09:
- **Application files** from the partial apply of `add-releases-catalog-api`: `app/`, `scripts/go-coverage.sh`, an empty `internal/`, `data/`, `package.json`, `package-lock.json`, `go.mod`, `go.sum`, `next.config.ts`, `tsconfig.json`, `postcss.config.mjs`, `vitest.config.ts`, `eslint.config.mjs`, `.prettierrc.json`, `.prettierignore`, `.golangci.yml`, `.env.example`, `.gitignore`, and the Next-managed `AGENTS.md`.
- **Build outputs:** `node_modules/`, `.next/`, `next-env.d.ts`, `tsconfig.tsbuildinfo`, `coverage/`.
- **Repo-wide:** `openspec/`, `.agents/`, `.claude/`, `.grok/`, `.kiro/`, `.git/`.

None of the application files are committed yet; the only commit is "Initial commit".

Facts from the Next.js 16.5.1 docs that constrain the layout:
- Go routes are discovered under `app/` next to `next.config.ts`.
- The nearest `go.mod` from a route up to the Turbopack root is used.
- Directory replacements must sit inside `turbopack.root`.
- `next dev` rewrites the managed block in `AGENTS.md` in the app directory.

## Goals / Non-Goals

**Goals:**
- A self-contained `ott-upcomings/` that builds, tests and runs on its own: Next app, Go module and tooling configs together.
- Every check that passed at the root passes again from `ott-upcomings/`.

**Non-Goals:**
- A monorepo with workspaces, or a second package.
- Moving `openspec/` or the agent skill folders, which describe the whole repo.

## Decisions

1. **The app root is `ott-upcomings/`, and it holds both the Next.js app and the Go module.** `go.mod` moves next to `package.json`, and the module name stays `ott-tracker`. Go imports such as `ott-tracker/internal/db` don't change, and route directories under `ott-upcomings/app/` resolve the module from their parent directories, as the Go-route docs describe.
   - *Alternative:* Go module at the repo root and Next in the subfolder. Rejected because the docs require route directories to belong to the nearest module inside the Turbopack root, so a split layout adds `turbopack.root` configuration for no benefit.

2. **Move source files and regenerate outputs.**
   - Source and config files move with `mv`. They're untracked, so there's no `git mv` history to preserve.
   - `node_modules/`, `.next/`, `coverage/`, `next-env.d.ts` and `tsconfig.tsbuildinfo` are deleted at the root and recreated by `npm ci`, `next dev` and test runs inside `ott-upcomings/`. This avoids stale absolute paths in caches.

3. **Two-level ignore files.**
   - `ott-upcomings/.gitignore` holds the app patterns that are already written: `.env*`, `data/*.db*`, `.next/`, `node_modules/`, reports.
   - A small root `.gitignore` ignores OS and editor clutter and, as a second line of defence, `**/.env` and `**/.env.*` with `!**/.env.example`, so a secret can't be committed from any directory.

4. **Repo-root files.**
   - `.github/` (workflows, Dependabot), to be created by catalog tasks 3.x, must live at the repo root.
   - Workflows set `defaults.run.working-directory: ott-upcomings`, and cache keys use `ott-upcomings/package-lock.json` and `ott-upcomings/go.sum`.
   - Dependabot entries use `directory: /ott-upcomings` for npm and gomod, and `/` for github-actions.

5. **Docker (later change).** The build context becomes `ott-upcomings/`, so the Dockerfile and `.dockerignore` live there, and `compose.yaml` sits beside them, or at the root with `build.context: ./ott-upcomings`. The Docker change applies this when it is implemented; only its path wording changes.

6. **OpenSpec path convention.**
   - One line in `openspec/config.yaml` states: "All application paths in artifacts are relative to `ott-upcomings/`; repo-root paths are written with a leading `/`, e.g. `/.github/workflows/ci.yml`."
   - The existing artifacts are then accurate as written, except the places that name repo-root items (CI files and the Docker context), which are updated. This avoids rewriting hundreds of paths across seven changes.

7. **Lint and format scopes.** The ESLint and Prettier ignore lists currently exclude `openspec/` and the agent folders, because they lived alongside the app. Inside `ott-upcomings/` those entries are unnecessary and are removed, which keeps the configs minimal.

## Risks / Trade-offs

- [A developer runs `npm` commands from the repo root by habit] → `npm` fails fast because the root has no `package.json`. The root `README.md` states `cd ott-upcomings`.
- [The Next-managed `AGENTS.md` is recreated at the old location] → It's only written by `next dev` in the app directory, so after the move it appears only in `ott-upcomings/`. Task 2.3 checks that the root has none.
- [Agent tools at the root no longer see `AGENTS.md`] → OpenCode loads nested `AGENTS.md` files when it reads files in that directory, so app-specific guidance is still picked up when working in `ott-upcomings/`.

## Migration Plan

1. Pause the other change's apply. It is already paused at 6 of 34.
2. Move the files, reinstall and re-verify (tasks).
3. Resume `add-releases-catalog-api` from task 1.3 inside `ott-upcomings/`.

Rollback: move the files back. Nothing is committed yet, so the move doesn't touch git history.

## Open Questions

- None.
