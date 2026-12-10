package watchlist

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// MaxLists is the per-user list cap, counting the default list.
const MaxLists = 20

// MaxNameLen is the longest list name, in characters.
const MaxNameLen = 60

// DefaultName is the name a new default list gets.
const DefaultName = "Watchlist"

var (
	// ErrNotFound means the list does not exist or belongs to another user.
	ErrNotFound = errors.New("watchlist: list not found")
	// ErrInvalidName means a list name is empty, too long or has control characters.
	ErrInvalidName = errors.New("watchlist: invalid list name")
	// ErrConflict is the base of errors where valid input clashes with existing state.
	ErrConflict = errors.New("watchlist: conflict")
	// ErrDuplicateName means another of the user's lists already has that name.
	ErrDuplicateName = fmt.Errorf("%w: duplicate list name", ErrConflict)
	// ErrDefaultList means the default list cannot be deleted.
	ErrDefaultList = fmt.Errorf("%w: default list", ErrConflict)
)

// querier is the read surface shared by *sql.DB and *sql.Tx.
type querier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// Info describes one list. Contains is set only when a title was asked about.
type Info struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	IsDefault bool   `json:"is_default"`
	ItemCount int    `json:"item_count"`
	CreatedAt string `json:"created_at"`
	Contains  *bool  `json:"contains,omitempty"`
}

// NormalizeName trims a list name and returns it with its case-insensitive key.
func NormalizeName(raw string) (string, string, error) {
	name := strings.TrimSpace(raw)
	if n := utf8.RuneCountInString(name); n == 0 || n > MaxNameLen || !utf8.ValidString(name) ||
		strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return "", "", ErrInvalidName
	}
	return name, strings.ToLower(name), nil
}

// defaultID returns the user's default list id, and false when it does not exist yet.
func defaultID(ctx context.Context, q querier, userID int64) (int64, bool, error) {
	var id int64
	err := q.QueryRowContext(ctx, `SELECT id FROM watchlists WHERE user_id = ? AND is_default = 1`, userID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("watchlist: default list: %w", err)
	}
	return id, true, nil
}

// EnsureDefault returns the user's default list id, creating the list on first use.
func EnsureDefault(ctx context.Context, w *sql.DB, userID int64, now time.Time) (int64, error) {
	if id, ok, err := defaultID(ctx, w, userID); err != nil || ok {
		return id, err
	}
	var id int64
	err := withTx(ctx, w, func(tx *sql.Tx) error {
		var err error
		id, err = EnsureDefaultTx(ctx, tx, userID, now)
		return err
	})
	return id, err
}

// EnsureDefaultTx is EnsureDefault inside the caller's transaction; the
// one-default index makes a concurrent creation a no-op.
func EnsureDefaultTx(ctx context.Context, tx *sql.Tx, userID int64, now time.Time) (int64, error) {
	if id, ok, err := defaultID(ctx, tx, userID); err != nil || ok {
		return id, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO watchlists (user_id, name, name_key, is_default, created_at)
		VALUES (?, ?, ?, 1, ?) ON CONFLICT DO NOTHING`,
		userID, DefaultName, strings.ToLower(DefaultName), now.UTC().Format(timeLayout)); err != nil {
		return 0, fmt.Errorf("watchlist: create default: %w", err)
	}
	id, ok, err := defaultID(ctx, tx, userID)
	if err == nil && !ok {
		err = fmt.Errorf("watchlist: create default: name %q is taken", DefaultName)
	}
	return id, err
}

const infoColumns = `l.id, l.name, l.is_default, l.created_at,
	(SELECT COUNT(*) FROM watchlist_items i WHERE i.list_id = l.id),
	EXISTS (SELECT 1 FROM watchlist_items i WHERE i.list_id = l.id AND i.title_id = ?)`

func scanInfo(row interface{ Scan(...any) error }, withContains bool) (Info, error) {
	var in Info
	var contains bool
	if err := row.Scan(&in.ID, &in.Name, &in.IsDefault, &in.CreatedAt, &in.ItemCount, &contains); err != nil {
		return Info{}, err
	}
	if withContains {
		in.Contains = &contains
	}
	return in, nil
}

// Lists returns the user's lists, default first, then by creation time, each
// with its overview. A titleID above zero fills Contains for that title.
func Lists(ctx context.Context, r *sql.DB, userID, titleID int64, now time.Time) ([]Overview, error) {
	rows, err := r.QueryContext(ctx, `SELECT `+infoColumns+` FROM watchlists l WHERE l.user_id = ?
		ORDER BY l.is_default DESC, l.created_at, l.id`, titleID, userID)
	if err != nil {
		return nil, fmt.Errorf("watchlist: lists: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []Info{}
	for rows.Next() {
		in, err := scanInfo(rows, titleID > 0)
		if err != nil {
			return nil, fmt.Errorf("watchlist: lists: %w", err)
		}
		out = append(out, in)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("watchlist: lists: %w", err)
	}
	_ = rows.Close()
	return overviews(ctx, r, userID, out, now)
}

// GetList returns one of the user's lists; another user's list is ErrNotFound.
func GetList(ctx context.Context, q querier, userID, listID int64) (Info, error) {
	in, err := scanInfo(q.QueryRowContext(ctx, `SELECT `+infoColumns+` FROM watchlists l WHERE l.id = ? AND l.user_id = ?`,
		0, listID, userID), false)
	if errors.Is(err, sql.ErrNoRows) {
		return Info{}, ErrNotFound
	}
	if err != nil {
		return Info{}, fmt.Errorf("watchlist: list: %w", err)
	}
	return in, nil
}

// checkName returns ErrDuplicateName when another of the user's lists (not exceptID) uses key.
func checkName(ctx context.Context, tx *sql.Tx, userID, exceptID int64, key string) error {
	var one int
	err := tx.QueryRowContext(ctx, `SELECT 1 FROM watchlists WHERE user_id = ? AND name_key = ? AND id <> ?`,
		userID, key, exceptID).Scan(&one)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil
	case err != nil:
		return fmt.Errorf("watchlist: name: %w", err)
	default:
		return ErrDuplicateName
	}
}

// CreateList adds a named list, creating the default list first if needed.
func CreateList(ctx context.Context, w *sql.DB, userID int64, rawName string, now time.Time) (Info, error) {
	name, key, err := NormalizeName(rawName)
	if err != nil {
		return Info{}, err
	}
	var in Info
	err = withTx(ctx, w, func(tx *sql.Tx) error {
		if _, err := EnsureDefaultTx(ctx, tx, userID, now); err != nil {
			return err
		}
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM watchlists WHERE user_id = ?`, userID).Scan(&n); err != nil {
			return fmt.Errorf("watchlist: count lists: %w", err)
		}
		if n >= MaxLists {
			return ErrLimitReached
		}
		if err := checkName(ctx, tx, userID, 0, key); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO watchlists (user_id, name, name_key, is_default, created_at) VALUES (?, ?, ?, 0, ?)`,
			userID, name, key, now.UTC().Format(timeLayout))
		if err != nil {
			return fmt.Errorf("watchlist: create list: %w", err)
		}
		id, _ := res.LastInsertId()
		in, err = GetList(ctx, tx, userID, id)
		return err
	})
	return in, err
}

// RenameList renames one of the user's lists, the default list included.
func RenameList(ctx context.Context, w *sql.DB, userID, listID int64, rawName string) (Info, error) {
	name, key, err := NormalizeName(rawName)
	if err != nil {
		return Info{}, err
	}
	var in Info
	err = withTx(ctx, w, func(tx *sql.Tx) error {
		if _, err := GetList(ctx, tx, userID, listID); err != nil {
			return err
		}
		if err := checkName(ctx, tx, userID, listID, key); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE watchlists SET name = ?, name_key = ? WHERE id = ?`, name, key, listID); err != nil {
			return fmt.Errorf("watchlist: rename: %w", err)
		}
		in, err = GetList(ctx, tx, userID, listID)
		return err
	})
	return in, err
}

// DeleteList removes a non-default list and its entries; titles left on no
// list lose their reminders and preferred platform.
func DeleteList(ctx context.Context, w *sql.DB, userID, listID int64) error {
	return withTx(ctx, w, func(tx *sql.Tx) error {
		in, err := GetList(ctx, tx, userID, listID)
		if err != nil {
			return err
		}
		if in.IsDefault {
			return ErrDefaultList
		}
		ids, err := listTitleIDs(ctx, tx, listID)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM watchlists WHERE id = ?`, listID); err != nil {
			return fmt.Errorf("watchlist: delete list: %w", err)
		}
		return releaseOrphans(ctx, tx, userID, ids)
	})
}
