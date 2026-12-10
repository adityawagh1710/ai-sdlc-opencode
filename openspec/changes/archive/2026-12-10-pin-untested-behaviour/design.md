# Design

## Context

The behaviours come from the follow-up list in #37. Each one was checked against the code during `spec-reconcile`, so every new test should pass on `main` as it is. A test is only worth adding if it fails when the behaviour breaks, so each one is also run once against a deliberately broken version of the code.

## Goals / Non-Goals

**Goals:**
- One focused test per behaviour, at the cheapest level that can observe it.
- Each test fails when its behaviour is broken.

**Non-Goals:**
- Changing app code, specs or docs. If a test exposes a mismatch, the change pauses for a decision rather than fixing it silently.
- New test frameworks or helpers beyond what the existing suites already use.

## Decisions

**D1. Use the cheapest level that observes the behaviour.**
- The calendar link and the detail page are pure render output, so Vitest with `renderToStaticMarkup`, as the existing tests in `components/calendar` and `components/catalog` do.
- The picker warm-up is a document listener, so Vitest with Testing Library, dispatching `pointerover` and `focusin` and counting module loads through the existing `vi.mock('./SaveToListMenu')` counter.
- The API and reminder behaviours are server rules, so Go tests in `internal/api` and `internal/reminders`, using their existing helpers (`setupUser`, `call`, `callURL`, `openStore`, `jobOpts`).
- The privacy text is a rendered page, so one assertion added to the existing `/privacy` Playwright test in `e2e/ui/account.spec.ts`.
- `/tmp` lives in the container, so the CI runtime check (`scripts/check-runtime.sh`) gets two new checks:
  - `/tmp` is writable.
  - `/proc/mounts` lists it as `tmpfs`.

  Checking the mount type proves files don't persist without restarting the container in CI.

**D2. Prove each test can fail.** Before ticking a task, break the behaviour once and confirm the test goes red:
- leak another calendar field into the link;
- render a fallback hero;
- drop the warm listener;
- make an endpoint reject `foo`;
- key the limiter globally;
- re-arm suppressed reminders on re-enable;
- edit the privacy text;
- check `/tmp` with a non-tmpfs pattern.

Then restore the code. This is the same check used on the earlier changes, and any rapid `testdata` it leaves behind is deleted.

**D3. Exact values come from the spec scenarios.** The tests use the scenario values: 70 writes for the limit, and the December 2026 Netflix movies calendar for the link. That makes each test traceable to its requirement.

## Risks / Trade-offs

- **The `/tmp` check only runs in CI's docker job**, not locally without Docker. That's the same as every other runtime check in the script.
- **The picker warm-up test relies on the module-load counter mock**, so it would need updating if the picker were no longer loaded with a dynamic import. That's acceptable, because a dynamic import is the behaviour the spec describes.
