// Package reminders schedules and sends release reminder emails
// (specs/release-reminders): target selection, recompute on date changes,
// the hourly sending job, digests and unsubscribe tokens.
package reminders

import (
	"errors"
	"slices"
	"time"

	"ott-tracker/internal/ist"
)

// Lead is a reminder offset: on the release day, 1 day before or 1 week before.
type Lead string

// The three offsets.
const (
	LeadReleaseDay Lead = "release_day"
	LeadOneDay     Lead = "1d"
	LeadOneWeek    Lead = "1w"
)

// Reminder states (migration 005).
const (
	StateWaiting    = "waiting"
	StateScheduled  = "scheduled"
	StatePaused     = "paused"
	StateSent       = "sent"
	StateSkipped    = "skipped"
	StateSuppressed = "suppressed"
)

// SendHourIST is the local hour reminders go out.
const SendHourIST = 9

// ErrInvalidLeads means the offsets list is empty or holds an unknown value.
var ErrInvalidLeads = errors.New("reminders: invalid offsets")

// Days is how many days before the release the lead fires.
func (l Lead) Days() int {
	switch l {
	case LeadOneDay:
		return 1
	case LeadOneWeek:
		return 7
	default:
		return 0
	}
}

// ParseLeads validates a non-empty list of offsets and returns it deduplicated and sorted.
func ParseLeads(raw []string) ([]Lead, error) {
	if len(raw) == 0 {
		return nil, ErrInvalidLeads
	}
	out := make([]Lead, 0, len(raw))
	for _, r := range raw {
		l := Lead(r)
		if l != LeadReleaseDay && l != LeadOneDay && l != LeadOneWeek {
			return nil, ErrInvalidLeads
		}
		out = append(out, l)
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

// Release is one platform release of a title, as the scheduler sees it.
type Release struct {
	ID        int64
	Platform  string
	At        *time.Time // nil for tba
	Precision string     // day, month or tba
	Stale     bool
}

// Target is the release a reminder points at.
type Target struct {
	ReleaseID int64
	Platform  string
	At        time.Time
}

// PickTarget chooses the earliest upcoming, non-stale, day-precision release,
// from the preferred platform when one is set and the title is on it,
// otherwise from all platforms. With no target, state is waiting (dates not
// exact yet, or none upcoming) or paused (every candidate is stale).
func PickTarget(rels []Release, preferred string, now time.Time) (Target, string, bool) {
	cands := rels
	if preferred != "" {
		var mine []Release
		for _, r := range rels {
			if r.Platform == preferred {
				mine = append(mine, r)
			}
		}
		if len(mine) > 0 {
			cands = mine
		}
	}
	today := ist.Today(now).Start()
	var best *Release
	allStale := len(cands) > 0
	for i := range cands {
		r := &cands[i]
		if !r.Stale {
			allStale = false
		}
		if r.Stale || r.Precision != "day" || r.At == nil || r.At.Before(today) {
			continue
		}
		if best == nil || r.At.Before(*best.At) || (r.At.Equal(*best.At) && r.Platform < best.Platform) {
			best = r
		}
	}
	if best == nil {
		if allStale {
			return Target{}, StatePaused, false
		}
		return Target{}, StateWaiting, false
	}
	return Target{ReleaseID: best.ID, Platform: best.Platform, At: best.At.UTC()}, StateScheduled, true
}

// DueAt is 09:00 IST on the target's IST date minus the lead's days, in UTC.
func DueAt(target time.Time, l Lead) time.Time {
	d := ist.DateOf(target).AddDays(-l.Days())
	return d.Start().Add(SendHourIST * time.Hour).UTC()
}
