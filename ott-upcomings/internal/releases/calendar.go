package releases

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"strings"
	"time"

	"ott-tracker/internal/db"
	"ott-tracker/internal/ist"
)

// MaxCalendarMonths is how far, in months, a calendar request may be from the current IST month.
const MaxCalendarMonths = 24

// CalendarQuery is a validated month-counts request.
type CalendarQuery struct {
	Month ist.Month
	// Filters holds only the facet filters; paging, sort, search and dates are unused.
	Filters Query
}

// DayCount is the number of distinct titles releasing on one IST day.
type DayCount struct {
	Date  string `json:"date"`
	Count int    `json:"count"`
}

// CalendarResult is the month-counts endpoint body.
type CalendarResult struct {
	Month          string     `json:"month"`
	Days           []DayCount `json:"days"`
	MonthOnlyCount int        `json:"month_only_count"`
	LastUpdated    *time.Time `json:"last_updated"`
}

// ParseCalendar validates month-counts parameters: a required month within
// MaxCalendarMonths of the current IST month, plus the list's facet filters.
// Unknown or repeated parameters are errors, as for the list.
func ParseCalendar(v url.Values, now time.Time) (CalendarQuery, error) {
	var q CalendarQuery
	facets := url.Values{}
	for key, vals := range v {
		if key == "month" {
			continue
		}
		if _, ok := multiParams[key]; !ok {
			return CalendarQuery{}, &ParamError{key, "unknown parameter"}
		}
		facets[key] = vals
	}
	raw, ok := v["month"]
	if !ok {
		return CalendarQuery{}, &ParamError{"month", "is required"}
	}
	if len(raw) != 1 {
		return CalendarQuery{}, &ParamError{"month", "must be given once"}
	}
	m, err := ist.ParseMonth(raw[0])
	if err != nil {
		return CalendarQuery{}, &ParamError{"month", "must be a month YYYY-MM"}
	}
	if d := ist.MonthOf(now).MonthsUntil(m); d > MaxCalendarMonths || d < -MaxCalendarMonths {
		return CalendarQuery{}, &ParamError{"month", fmt.Sprintf("must be within %d months of the current month", MaxCalendarMonths)}
	}
	filters, err := ParseList(facets)
	if err != nil {
		return CalendarQuery{}, err
	}
	q.Month, q.Filters = m, filters
	return q, nil
}

// CanonicalKey renders the query in a stable form for cache keys and ETags.
func (q CalendarQuery) CanonicalKey() string {
	return "month=" + q.Month.String() + "&" + q.Filters.CanonicalKey()
}

// MonthCounts returns, for one IST month, the distinct titles per IST day with
// a matching day-precision release, and the number of month-precision titles.
// Both counts run in one read transaction, so they see the same snapshot.
func MonthCounts(ctx context.Context, r *sql.DB, q CalendarQuery) (CalendarResult, error) {
	res := CalendarResult{Month: q.Month.String(), Days: []DayCount{}}
	tx, err := r.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return res, err
	}
	defer func() { _ = tx.Rollback() }()
	if res.LastUpdated, err = db.LastSyncAt(ctx, tx); err != nil {
		return res, err
	}
	tc, ok := titleConds(q.Filters)
	if !ok {
		return res, nil
	}
	start, end := ist.MonthBounds(q.Month)
	where := func(precision string) (string, []any) {
		var s sqlArgs
		// status is 'upcoming' or 'stale' (CHECK in migration 001). The literal
		// precision lets the planner use the partial index releases_day_at, and
		// the unary + keeps it off the status index, which would scan every upcoming row.
		s.add("r.date_precision = '"+precision+"' AND +r.status = 'upcoming' AND r.release_at >= ? AND r.release_at < ?",
			ist.FormatUTC(start), ist.FormatUTC(end))
		if len(q.Filters.Platforms) > 0 {
			s.add("r.platform IN ("+placeholders(len(q.Filters.Platforms))+")", anys(q.Filters.Platforms)...)
		}
		from := "FROM releases r "
		if len(tc.conds) > 0 {
			from += "JOIN titles t ON t.id = r.title_id "
		}
		return from + "WHERE " + strings.Join(append(s.conds, tc.conds...), " AND "), append(s.args, tc.args...)
	}

	daySQL, dayArgs := where("day")
	rows, err := tx.QueryContext(ctx, "SELECT date(r.release_at, '+330 minutes') AS ist_day, COUNT(DISTINCT r.title_id) "+ // #nosec G202 -- fixed SQL fragments only; all request values are bound parameters
		daySQL+" GROUP BY ist_day ORDER BY ist_day", dayArgs...)
	if err != nil {
		return res, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var d DayCount
		if err := rows.Scan(&d.Date, &d.Count); err != nil {
			return res, err
		}
		res.Days = append(res.Days, d)
	}
	if err := rows.Err(); err != nil {
		return res, err
	}

	monthSQL, monthArgs := where("month")
	err = tx.QueryRowContext(ctx, "SELECT COUNT(DISTINCT r.title_id) "+monthSQL, monthArgs...).Scan(&res.MonthOnlyCount) // #nosec G202 -- fixed SQL fragments only; all request values are bound parameters
	return res, err
}
