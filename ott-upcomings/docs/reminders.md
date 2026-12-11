# Watchlist and reminders

Signed-in users can follow titles, pick the platforms they use, and set email reminders on the release day, the day before or a week before. All emails go out at 09:00 IST.

## Endpoints

| Endpoint                                     | Purpose                                                                                                                                                                                                                                                                                                                                                                                                                          |
| -------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `GET/PUT/DELETE /api/watchlist`              | The default list: list it, add `{title_id, preferred_platform?}`, remove `?title_id=` (`404 not_found` for a title that doesn't exist). `?scope=all` lists titles on any list, and on `DELETE` removes the title from every list (any other `scope` is `400 invalid_param`); `?ids_only=1` returns `title_ids` (any list), `default_ids` and `other_ids`; `?from=&to=` covers any list (window up to 62 days). Cap 500 per list. |
| `GET/POST /api/lists`                        | The user's lists, default first (`?title_id=` adds `contains`); create `{name}` (1-60 characters, unique per user ignoring case). Cap 20 lists. The default list is created on first use.                                                                                                                                                                                                                                        |
| `GET/PATCH/DELETE /api/lists/{id}`           | One list with its entries, soonest release first; rename `{name}`; delete (not the default list: 409 `conflict`). Another user's list is 404.                                                                                                                                                                                                                                                                                    |
| `PUT/DELETE /api/lists/{id}/items/{titleId}` | Add a title to a list (idempotent, cap 500) or remove it. Reminders and the preferred platform are released only when a title leaves its last list.                                                                                                                                                                                                                                                                              |
| `GET/PUT/DELETE /api/reminders`              | List per title with next send times in IST, replace a title's offsets `{title_id, offsets}`, clear. Cap 50 titles. Setting a reminder adds the title to the default list only when it is on no list.                                                                                                                                                                                                                             |
| `GET/PUT /api/me/platforms`                  | The user's platforms, `{platforms}` with up to 20 allow-listed slugs. A missing or `null` list is `400 invalid_param`; send `[]` to clear.                                                                                                                                                                                                                                                                                       |
| `GET/PUT /api/me/reminder-emails`            | `{enabled}`; how a user turns reminder emails back on after unsubscribing.                                                                                                                                                                                                                                                                                                                                                       |
| `POST /api/reminders/unsubscribe`            | One-click unsubscribe (`?t=<token>`, form or JSON `{token}`). No session: the signed token is the credential.                                                                                                                                                                                                                                                                                                                    |
| `POST /api/admin/reminders`                  | The hourly job. `Authorization: Bearer <JOBS_TOKEN>`.                                                                                                                                                                                                                                                                                                                                                                            |

User routes need a session and the CSRF Origin check, and allow 60 writes a minute per user.

## The hourly job

`POST /api/admin/reminders` does, in order:

1. Takes `job_lock('reminders')` for 10 minutes, or answers `409 job_running`.
2. Reschedules reminders whose releases changed date (from `release_changes`) or went stale or upcoming again. Moving a date later re-arms reminders already sent, with a "Date changed" note.
3. Marks due reminders of users who unsubscribed as `suppressed`, and anything more than 24 hours late as `skipped`.
4. Per user, in one transaction: records each (reminder, target date) in `reminder_sends` and queues one digest email. A user gets at most 5 reminder emails per IST day; the rest move to 00:05 IST the next day.
5. Delivers the outbox. Each email is sent at most once. A send that fails is retried after 1, 5, 15 and 30 minutes, then marked `failed`. A row still `sending` 2 minutes after it was claimed means the app stopped mid-send, so it is marked `failed` and logged by id, never resent.

Because sending is due-based, a laptop that sleeps through some hours simply sends on the next run. With `crontab -e`, next to the sync line in [sync.md](sync.md):

```cron
5 * * * * cd /path/to/ai-sdlc-opencode/ott-upcomings && set -a && . ./.env && curl -fsS -X POST -H "Authorization: Bearer $JOBS_TOKEN" http://localhost:3000/api/admin/reminders >> data/reminders.log 2>&1
15 * * * * cd /path/to/ai-sdlc-opencode/ott-upcomings && set -a && . ./.env && curl -fsS -X POST -H "Authorization: Bearer $JOBS_TOKEN" http://localhost:3000/api/admin/maintenance >> data/maintenance.log 2>&1
```

| Response            | When                                                                             |
| ------------------- | -------------------------------------------------------------------------------- |
| `200`               | Counts: rescheduled, suppressed, skipped, digests, reminders, deferred and mail. |
| `401 unauthorized`  | The token is missing or wrong (the sync token is refused).                       |
| `409 job_running`   | Another run holds the lock.                                                      |
| `429 rate_limited`  | Over 10 calls a minute (burst 5), counted separately for good and bad tokens.    |
| `503 jobs_disabled` | `JOBS_TOKEN` is unset or shorter than 32 characters.                             |

## Unsubscribe links

Each email carries `List-Unsubscribe` and `List-Unsubscribe-Post: List-Unsubscribe=One-Click` headers and a link to `/unsubscribe?t=...`. That page only shows a confirm button: a GET never changes anything, so link scanners can't unsubscribe anyone. Tokens hold the user id, the issue day and an HMAC of those plus the account's creation time under `AUTH_SECRET`, so a link never acts on a later account that reuses the id (`AUTH_SECRET_PREVIOUS` still verifies during a rotation). They hold no email and don't expire.

## Testing

The job honours an `X-Test-Clock-Offset: <seconds>` header only when `NODE_ENV=test`, so end-to-end tests can move time forward. In any other mode the header is ignored and logged.
