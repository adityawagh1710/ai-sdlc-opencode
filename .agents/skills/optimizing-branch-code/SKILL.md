---
name: optimizing-branch-code
description: Use when optimizing performance, memory, bundle size, queries, or allocations for changes on a specific git branch (committed, staged, unstaged, or untracked) without touching unrelated code.
---

# Optimizing Branch Code

## Overview

Optimize only the code changed on the target branch—whether committed, staged, unstaged, or untracked—using measured before/after evidence and preserving existing behavior and design invariants.

**Core principle:** Scope to the branch diff, measure before changing, optimize one bottleneck at a time, and prove the gain with fresh verification.

## Step 1: Resolve Target Branch and Full Change Set

Determine `<base>` (usually `main` or `origin/main`) and `<target>` (the requested branch, defaulting to `HEAD`).

Inspect **all four layers** of changes—`git diff` alone misses untracked files and mixes branches if `<target>` is not checked out:

```bash
git rev-parse --abbrev-ref HEAD          # confirm which branch owns the working tree
git status --short                       # staged, unstaged, AND untracked files
git log --oneline <base>..<target>       # committed branch commits
git diff --stat <base>...<target>        # committed diff vs merge-base
git diff --stat --cached                 # staged (only if <target> is checked out)
git diff --stat                          # unstaged (only if <target> is checked out)
```

Read untracked source files directly when `<target>` is checked out; ignore them if `<target>` is a different branch (never apply working-tree edits from another branch to `<target>`).

### Mixed Working Tree
If uncommitted or untracked files belong to unrelated work, separate them explicitly:
- Optimize only the files tied to `<target>`'s task.
- List excluded unrelated files in the report.

## Step 2: Classify Opportunities (Audit Before Editing)

For every changed file/hunk, look for real, high-leverage bottlenecks:

| Category | What to check |
| --- | --- |
| **Algorithmic / Lock contention** | O(N²) loops, O(N) scans inside hot paths or mutexes, work computed while holding locks |
| **Memory & Allocations** | Unbounded maps/caches, unnecessary copies in loops, repeated regex/parser construction |
| **I/O & Queries** | N+1 queries, missing indexes, sequential independent awaits, uncached repeated reads |
| **Frontend / Bundle** | Heavy runtime imports in shared chunks, non-composited CSS animations (prefer `transform`/`opacity`), re-renders from unstable refs |
| **Build / CI** | Redundant test setup, duplicated work across steps |

**Keep these strictly separate:**
- **Correctness/security bugs** found in the diff → **report separately**; do not fold them silently into an optimization commit unless the user explicitly approves.
- **Intentional design trade-offs** (e.g., constant-time crypto/MACs, explicit non-goals in specs/design docs, security guards) → **do not optimize away**; flag only if asking to revisit the decision.
- **Speculative micro-optimizations** (hot-path claim with negligible impact vs I/O) → **skip** and note why.

If no worthwhile optimization exists, say so and stop. Do not invent churn.

## Step 3: Measure Baseline → Apply → Verify

1. **Measure baseline first** using the narrowest real command for each target (benchmark, latency test, bundle check, query plan, render count). Record exact numbers.
2. **Apply one minimal optimization at a time**, keeping the public API, error envelopes, security checks, and spec contracts unchanged.
3. **Update docs/design notes** only if an optimization intentionally supersedes a documented decision.
4. **Verify after each change:**
   - Re-run the exact baseline measurement and confirm a real improvement.
   - Re-run unit, property, and integration tests covering touched packages (never lower coverage thresholds or disable lint/security rules).
   - Run relevant linters/typecheck/vet on touched code.
   - If the optimization regresses or produces negligible gain, **revert it**.

## Output Contract

Always end with this compact report:

```markdown
## Optimization Report: `<target>` (vs `<base>`)

### Scope
- Committed / staged / unstaged / untracked files reviewed
- Unrelated files excluded (if any)

### Applied Optimizations
| Location (`file:line`) | Change | Baseline → After | Verification |
| --- | --- | --- | --- |

### Skipped / Preserved (Not Touched)
- `file:line` — reason (intentional security/design trade-off, I/O-bound, negligible gain)

### Bugs / Risks Flagged Separately
- `file:line` — description (not silently modified)

### Verification Status
- Exact commands run + exit codes / pass counts
- Any checks not run and why
```

## Common Mistakes

| Mistake | Fix |
| --- | --- |
| Running only `git diff <base>..HEAD` | Misses staged, unstaged, and untracked files; run `git status --short`, `--cached`, and working-tree diff |
| Mixing uncommitted files from another branch | Verify `git rev-parse --abbrev-ref HEAD` matches `<target>` first |
| Optimizing without a baseline number | Run the benchmark/bundle/query check before editing so gains are proven |
| Removing timing/security guards for speed | Keep constant-time comparisons, dummy MACs, and validation intact |
| Silently fixing bugs inside a perf diff | Report bugs separately and ask before mixing scopes |
| Leaving speculative or neutral tweaks | Revert any change that doesn't show a measurable win |

## Red Flags — Stop

- Editing files outside the branch change set without approval
- Claiming "faster" or "more memory efficient" with no before/after measurement
- Touching security checks, rate-limit semantics, or schema without explicit approval
- Skipping failing or unrun test/lint checks in the final report
