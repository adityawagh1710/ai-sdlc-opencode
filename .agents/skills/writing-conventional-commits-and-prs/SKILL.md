---
name: writing-conventional-commits-and-prs
description: Use when writing git commit messages, creating or editing pull request titles, or drafting pull request descriptions and summaries.
---

# Writing Conventional Commits and PRs

## Overview

Every commit message and PR title follows **Conventional Commits 1.0.0**, and every PR body uses a short, pointwise, high-signal summary.

## Commit Messages & PR Titles

Format:

```text
<type>(<optional-scope>): <short imperative summary>
```

Allowed types only: `feat`, `fix`, `perf`, `refactor`, `test`, `docs`, `chore`, `ci`, `build`, `style`, `revert`.
Use `!` after `<type>` or `<scope>` for breaking changes (e.g., `feat(api)!: change error envelope`).

Rules:
- Lowercase `<type>` and `<scope>`; single noun/area scope (`auth`, `httpx`, `ui`, `ci`, `openspec`).
- Imperative, present tense ("add", "fix", "optimize" — not "added" or "fixes").
- No trailing period.
- Aim for ≤ 72 characters.
- For multi-area PRs, pick the dominant type and omit the scope (e.g., `feat: harden auth checks, add loaders, and group CodeQL bumps`) rather than inventing types like `security:` or `ui & ci:`.

## PR Summary Contract

Keep the PR body scannable—short bullets, one line each, no narrative prose:

```markdown
## Summary
- **<Area>:** <what changed + measurable impact if any>
- **<Area>:** <what changed>

## Verification
- <exact command(s) run> — <pass/fail + key metric>
- <not run / left for CI>
```

Target 3–6 bullets total under `## Summary` and 1–3 bullets under `## Verification`. Omit empty sections.

## Examples

| Bad | Good |
| --- | --- |
| `security: harden rate limiter` | `fix(httpx): bound limiter memory with O(1) LRU` |
| `security & ui: harden defenses and add loaders` | `feat: harden security defenses and add lightweight loaders` |
| `Updated stuff and fixed bugs.` | `fix(auth): guard kick/Close channel send under workerMu` |

## Common Mistakes

| Mistake | Fix |
| --- | --- |
| Non-standard types (`security:`, `cleanup:`, `misc:`) | Map to `fix`, `feat`, `perf`, `refactor`, `chore`, `docs`, or `ci` |
| Combining types with `&` or `/` (`feat & fix:`) | Pick the primary type (`feat` > `fix` > `perf` > `chore`) |
| Past tense or trailing period | Use imperative mood, no period |
| Repeating the full git diff in the PR body | Summarize user-facing / behavioral impact in 1 line per area |
| Omitting verification evidence or unrun checks | List exact commands run plus anything left for CI |
