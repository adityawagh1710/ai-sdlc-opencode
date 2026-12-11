# Design

## D1. Claim one outbox row at a time (G1)

`Deliver` loops up to `limit` times. Each pass claims a single due `pending` row with its own lease, sends it, and records the result. A cancelled context stops the loop before the next claim, so no row is left `sending` without having been attempted.

- The result UPDATE uses `context.WithoutCancel(ctx)`, so a send that finished is recorded even when the caller's deadline has passed. It also carries `AND status = 'sending'`, so it never overwrites a row another worker already expired.
- Each claim uses `now` plus the time elapsed since the run started, so leases and backoff in a long run follow the clock rather than the run's start time.
- **Rejected alternative:** keep the batch claim and release unattempted rows on exit. A crash would still strand them, and so would a long batch outlasting its lease. Claiming per row removes both cases. The cost is one UPDATE per email, at most 500 per run.

## D2. Reminders job continues past one user (G4)

`Run` logs each failing user by id and continues. Delivery runs afterwards as before. The per-user errors are joined and returned, so the job still reports failure. Each user is in their own transaction already, so one rollback does not affect another.

## D3. Migrations re-read the version in the transaction (G2)

Each migration begins an immediate transaction, reads `PRAGMA user_version`, and skips if the version has already reached it. The writer pool's `_txlock=immediate` serialises this across processes.

## D4. Admin sync uses the job gate's bad-token bucket (S1)

`AdminSync` gets its own `jobLimits` value. Missing or wrong tokens are charged to `bad`, using the same helper as `jobGate`. The valid-token path keeps its existing durable `takeSyncCall` limit, so the `ok` bucket is not used here.

## D5. `If-None-Match: *` on the detail route (A4)

`GetRelease` looks up the title before the conditional shortcut only when the request carries `*`. Other validators keep the one-read 304 path.

## D6. Front-end state

- **T1:** the menu keeps the latest lists in a ref updated on every change. A rollback flips only the failed list in that latest value.
- **T4:** `hydrateWatchlist` re-applies the current membership of ids that are still in `pending`, and keeps the current message.
- **T3:** the email action returns the submitted values. The inputs use them as `defaultValue`, so React's form reset restores what the user typed.

## D7. Infrastructure

- **I2:** `restore-drill.sh` requires `-p ott-ci` unless `--live` is the first argument. It sets an EXIT trap after `stop`, which starts `app` and `scheduler` again.
- **I3:** the scheduler keeps `env_file`, so CI's `.env.ci` override still works. Its `environment:` blanks `AUTH_SECRET`, `AUTH_SECRET_PREVIOUS`, `EMAIL_API_KEY`, `SMTP_URL`, `TMDB_READ_TOKEN`, `TMDB_API_KEY` and `WATCHMODE_API_KEY`, as `compose.ci.yaml` already does for the provider keys.
