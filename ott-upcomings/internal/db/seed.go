package db

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"fmt"
	"time"

	"ott-tracker/internal/ist"
	"ott-tracker/internal/textnorm"
)

// seedJSON is the fictional dev/test catalog. It is never real data and only
// loads when SEED_DEV_DATA=1 and the catalog is empty.
//
//go:embed seed.json
var seedJSON []byte

type seedRelease struct {
	Platform    string `json:"platform"`
	Precision   string `json:"precision"`
	DayOffset   int    `json:"day_offset"`
	HourIST     int    `json:"hour_ist"`
	MonthOffset int    `json:"month_offset"`
}

type seedTitle struct {
	Key        string        `json:"key"`
	Name       string        `json:"name"`
	Type       string        `json:"type"`
	Season     *int          `json:"season"`
	Languages  []string      `json:"languages"`
	Genres     []string      `json:"genres"`
	Popularity float64       `json:"popularity"`
	Synopsis   string        `json:"synopsis"`
	Cast       []string      `json:"cast"`
	Trailer    *string       `json:"trailer"`
	Releases   []seedRelease `json:"releases"`
}

// releaseInstant turns a relative seed release into a stored instant (nil for tba).
func releaseInstant(r seedRelease, now time.Time) (*string, error) {
	switch r.Precision {
	case "day":
		d := ist.Today(now).AddDays(r.DayOffset)
		s := ist.FormatUTC(d.Start().Add(time.Duration(r.HourIST) * time.Hour))
		return &s, nil
	case "month":
		l := now.In(ist.Location)
		first := time.Date(l.Year(), l.Month()+time.Month(r.MonthOffset), 1, 0, 0, 0, 0, ist.Location)
		s := ist.FormatUTC(first)
		return &s, nil
	case "tba":
		return nil, nil
	}
	return nil, fmt.Errorf("seed: unknown precision %q", r.Precision)
}

// SeedIfEmpty loads the fictional seed when the catalog has no titles and
// returns the number of titles inserted.
func SeedIfEmpty(ctx context.Context, w *sql.DB, now time.Time) (int, error) {
	var titles []seedTitle
	if err := json.Unmarshal(seedJSON, &titles); err != nil {
		return 0, fmt.Errorf("seed: %w", err)
	}
	tx, err := w.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	var n int
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM titles").Scan(&n); err != nil {
		return 0, err
	}
	if n > 0 {
		return 0, nil
	}
	for _, t := range titles {
		castJSON, _ := json.Marshal(t.Cast)
		res, err := tx.ExecContext(ctx, `INSERT INTO titles
			(title_key, name, name_norm, type, season, synopsis, cast_json, trailer_url, popularity, metadata_source)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 'seed')`,
			t.Key, t.Name, textnorm.Normalize(t.Name), t.Type, t.Season, t.Synopsis, string(castJSON), t.Trailer, t.Popularity)
		if err != nil {
			return 0, fmt.Errorf("seed %s: %w", t.Key, err)
		}
		titleID, _ := res.LastInsertId()
		for _, g := range t.Genres {
			if _, err := tx.ExecContext(ctx, "INSERT INTO title_genres (title_id, genre) VALUES (?, ?)", titleID, g); err != nil {
				return 0, err
			}
		}
		for _, l := range t.Languages {
			if _, err := tx.ExecContext(ctx, "INSERT INTO title_languages (title_id, lang) VALUES (?, ?)", titleID, l); err != nil {
				return 0, err
			}
		}
		for _, r := range t.Releases {
			at, err := releaseInstant(r, now)
			if err != nil {
				return 0, err
			}
			res, err := tx.ExecContext(ctx, `INSERT INTO releases (title_id, platform, release_at, date_precision, source)
				VALUES (?, ?, ?, ?, 'seed')`, titleID, r.Platform, at, r.Precision)
			if err != nil {
				return 0, fmt.Errorf("seed %s/%s: %w", t.Key, r.Platform, err)
			}
			relID, _ := res.LastInsertId()
			if _, err := tx.ExecContext(ctx, `INSERT INTO release_sources
				(release_id, source, external_id, platform, release_at, date_precision)
				VALUES (?, 'seed', ?, ?, ?, ?)`, relID, t.Key, r.Platform, at, r.Precision); err != nil {
				return 0, err
			}
		}
	}
	if err := BumpDataVersion(ctx, tx); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return len(titles), nil
}
