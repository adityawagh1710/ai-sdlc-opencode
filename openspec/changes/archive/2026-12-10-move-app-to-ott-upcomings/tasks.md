# Tasks

## 1. Move the application

- [x] 1.1 Create `ott-upcomings/` and move `app/`, `internal/`, `scripts/`, `data/`, `package.json`, `package-lock.json`, `go.mod`, `go.sum`, `next.config.ts`, `tsconfig.json`, `postcss.config.mjs`, `vitest.config.ts`, `eslint.config.mjs`, `.prettierrc.json`, `.prettierignore`, `.golangci.yml`, `.env.example`, `.gitignore`, `AGENTS.md` (and `.env` if present) into it; verify `ls -A` at the repo root shows only `.git`, `.gitignore` (task 1.3), `openspec/`, `.agents/`, `.claude/`, `.grok/`, `.kiro/`, `ott-upcomings/` and `README.md` (task 1.4)
- [x] 1.2 Delete root build outputs (`node_modules/`, `.next/`, `coverage/`, `next-env.d.ts`, `tsconfig.tsbuildinfo`) and run `npm ci` in `ott-upcomings/`; verify `npm ci` reports 0 vulnerabilities and no `node_modules/` exists at the repo root
- [x] 1.3 Add the root `.gitignore` (OS/editor clutter plus `**/.env`, `**/.env.*`, `!**/.env.example`) and drop the now-unneeded `openspec/` and agent-folder entries from `ott-upcomings/eslint.config.mjs` and `.prettierignore`; verify `git check-ignore` ignores `ott-upcomings/.env` and `ott-upcomings/data/releases.db` and does not ignore `ott-upcomings/.env.example`
- [x] 1.4 Add a short root `README.md` (what the repo contains, `cd ott-upcomings`, where the plans live); verify it renders and links to `openspec/` and `ott-upcomings/`

## 2. Re-verify from the new directory

- [x] 2.1 From `ott-upcomings/`, run `npm run dev` and a temporary `app/api/ping/route.go`; verify `/` returns 200 and the Go route answers, then delete the temporary route
- [x] 2.2 From `ott-upcomings/`, run `npm run lint`, `npm run format:check`, `npm run typecheck`, the Vitest coverage gate check (fails on an untested file, passes without it) and the Go coverage gate check (fails on an untested stub, passes when tested); verify each result matches the root-level results recorded for `add-releases-catalog-api` tasks 2.1, 2.3 and 2.4
- [x] 2.3 Verify no app artifacts were recreated at the repo root after running `next dev`: no `AGENTS.md`, `next-env.d.ts`, `.next/` or `node_modules/` at the root

## 3. Planning artifacts

- [x] 3.1 Add the path convention to `openspec/config.yaml` context (application paths relative to `ott-upcomings/`; repo-root paths written with a leading `/`); verify `openspec instructions tasks --change add-releases-catalog-api --json` returns it in `context`
- [x] 3.2 Update repo-root references in in-flight changes: CI and Dependabot paths and `working-directory` in `add-releases-catalog-api` (design decision 14, tasks 3.x) and the build context in `add-docker-deployment` (design decisions 1 and 3, proposal impact); verify `openspec validate --all --strict` passes and `grep -rn "\.github/" openspec/changes` shows only `/.github/` forms
