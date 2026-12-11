package reminders

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// Note values on a reminder (migration 005).
const (
	NoteDateChanged   = "date_changed"
	NoteDateAnnounced = "date_announced"
)

// watermarkKey is the meta row holding the newest releases.updated_at the job has seen.
const watermarkKey = "reminders_releases_seen"

// Recompute reschedules reminders on titles whose releases changed since the
// last run: dates from release_changes, status flips from releases.updated_at.
// It returns how many reminders changed state or target.
func Recompute(ctx context.Context, w *sql.DB, now time.Time) (int, error) {
	tx, err := w.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("reminders: recompute begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	var seen sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT value FROM meta WHERE key = ?`, watermarkKey).Scan(&seen); err != nil && err != sql.ErrNoRows {
		return 0, fmt.Errorf("reminders: watermark: %w", err)
	}
	titles, err := affectedTitles(ctx, tx, seen.String)
	if err != nil {
		return 0, err
	}
	changed := 0
	for _, id := range titles {
		n, err := recomputeTitle(ctx, tx, id, now)
		if err != nil {
			return 0, err
		}
		changed += n
	}
	if _, err := tx.ExecContext(ctx, `UPDATE release_changes SET processed_at = ? WHERE processed_at IS NULL`, fmtTime(now)); err != nil {
		return 0, fmt.Errorf("reminders: mark changes: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO meta (key, value) SELECT ?, COALESCE(MAX(updated_at), '') FROM releases WHERE true
		ON CONFLICT (key) DO UPDATE SET value = excluded.value`, watermarkKey); err != nil {
		return 0, fmt.Errorf("reminders: save watermark: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("reminders: recompute commit: %w", err)
	}
	return changed, nil
}

// affectedTitles lists titles with reminders whose releases changed date or
// status; >= on the one-second watermark rechecks its own second, which is idempotent.
func affectedTitles(ctx context.Context, tx *sql.Tx, seen string) ([]int64, error) {
	rows, err := tx.QueryContext(ctx, `SELECT DISTINCT r.title_id FROM releases r
		WHERE (r.id IN (SELECT release_id FROM release_changes WHERE processed_at IS NULL) OR r.updated_at >= ?)
		AND r.title_id IN (SELECT title_id FROM reminders)`, seen)
	if err != nil {
		return nil, fmt.Errorf("reminders: affected: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("reminders: affected: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

type current struct {
	id, userID             int64
	lead                   Lead
	state                  string
	targetAt, sentFor, due sql.NullString
	releaseID              sql.NullInt64
}

// recomputeTitle applies the new schedule to every live reminder on the title.
func recomputeTitle(ctx context.Context, tx *sql.Tx, titleID int64, now time.Time) (int, error) {
	rels, err := loadReleases(ctx, tx, titleID)
	if err != nil {
		return 0, err
	}
	list, err := scanAll(ctx, tx, func(rows *sql.Rows) (current, error) {
		var c current
		return c, rows.Scan(&c.id, &c.userID, &c.lead, &c.state, &c.targetAt, &c.sentFor, &c.due, &c.releaseID)
	}, `SELECT id, user_id, lead, state, target_at, sent_for_target_at, due_at, target_release_id FROM reminders
		WHERE title_id = ? AND state <> 'suppressed'`, titleID)
	if err != nil {
		return 0, fmt.Errorf("reminders: title reminders: %w", err)
	}
	changed := 0
	for _, c := range list {
		preferred, err := preferredPlatform(ctx, tx, c.userID, titleID)
		if err != nil {
			return 0, err
		}
		tg, noTarget, ok := PickTarget(rels, preferred, now)
		n, err := applyTarget(ctx, tx, c, tg, noTarget, ok, now)
		if err != nil {
			return 0, err
		}
		changed += n
	}
	return changed, nil
}

// applyTarget moves one reminder to its new schedule (design 4):
//   - no target: scheduled ones wait or pause; sent and skipped stay;
//   - an unmoved scheduled one keeps a later due time set by the daily cap,
//     and follows a same-date switch to another release;
//   - waiting gets the date-announced note when an exact date appears;
//   - a changed target gets the date-changed note with the old date;
//   - sent and skipped re-arm only when the date moved later.
func applyTarget(ctx context.Context, tx *sql.Tx, c current, tg Target, noTarget string, ok bool, now time.Time) (int, error) {
	if !ok {
		if c.state != StateScheduled && c.state != StateWaiting && c.state != StatePaused {
			return 0, nil
		}
		if c.state == noTarget {
			return 0, nil
		}
		_, err := tx.ExecContext(ctx, `UPDATE reminders SET state = ? WHERE id = ?`, noTarget, c.id)
		return 1, wrap(err)
	}
	newAt := fmtTime(tg.At)
	due := DueAt(tg.At, c.lead)
	state := StateScheduled
	if !due.After(now) {
		state = StateSkipped
	}
	moved := c.targetAt.Valid && c.targetAt.String != newAt
	switch c.state {
	case StateWaiting:
		_, err := tx.ExecContext(ctx, `UPDATE reminders SET state = ?, target_release_id = ?, target_at = ?, due_at = ?,
			note = ?, note_old_at = NULL WHERE id = ?`, state, tg.ReleaseID, newAt, fmtTime(due), NoteDateAnnounced, c.id)
		return 1, wrap(err)
	case StateScheduled, StatePaused:
		if !moved && c.state == StateScheduled && c.due.String >= fmtTime(due) {
			return retarget(ctx, tx, c, tg.ReleaseID)
		}
		if moved {
			_, err := tx.ExecContext(ctx, `UPDATE reminders SET state = ?, target_release_id = ?, target_at = ?, due_at = ?,
				note = ?, note_old_at = ? WHERE id = ?`, state, tg.ReleaseID, newAt, fmtTime(due), NoteDateChanged, c.targetAt.String, c.id)
			return 1, wrap(err)
		}
		_, err := tx.ExecContext(ctx, `UPDATE reminders SET state = ?, target_release_id = ?, target_at = ?, due_at = ? WHERE id = ?`,
			state, tg.ReleaseID, newAt, fmtTime(due), c.id)
		return 1, wrap(err)
	default: // sent or skipped
		base := c.targetAt.String
		if c.state == StateSent && c.sentFor.Valid {
			base = c.sentFor.String
		}
		if !moved || newAt <= base || state != StateScheduled {
			return 0, nil
		}
		_, err := tx.ExecContext(ctx, `UPDATE reminders SET state = 'scheduled', target_release_id = ?, target_at = ?, due_at = ?,
			note = ?, note_old_at = ? WHERE id = ?`, tg.ReleaseID, newAt, fmtTime(due), NoteDateChanged, c.targetAt.String, c.id)
		return 1, wrap(err)
	}
}

// retarget points an unmoved reminder at releaseID, keeping its schedule; it reports 1 if that changed the row.
func retarget(ctx context.Context, tx *sql.Tx, c current, releaseID int64) (int, error) {
	if c.releaseID.Valid && c.releaseID.Int64 == releaseID {
		return 0, nil
	}
	_, err := tx.ExecContext(ctx, `UPDATE reminders SET target_release_id = ? WHERE id = ?`, releaseID, c.id)
	return 1, wrap(err)
}

func wrap(err error) error {
	if err != nil {
		return fmt.Errorf("reminders: reschedule: %w", err)
	}
	return nil
}
