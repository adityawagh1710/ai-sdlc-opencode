package watchlist

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

// List CRUD: create trims and orders after the default, rename keeps entries,
// duplicates and bad names are rejected, and the caps hold.
func TestListCRUDAndNames(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	kids, err := CreateList(ctx, s.Writer, 1, "  Kids ", now)
	if err != nil || kids.Name != "Kids" || kids.IsDefault || kids.ItemCount != 0 {
		t.Fatalf("create: %+v %v", kids, err)
	}
	lists, err := Lists(ctx, s.Reader, 1, 0, now)
	if err != nil || len(lists) != 2 || !lists[0].IsDefault || lists[0].Name != DefaultName || lists[1].ID != kids.ID || lists[0].Contains != nil {
		t.Fatalf("lists: %+v %v", lists, err)
	}
	for _, name := range []string{"kids", "KIDS", " Kids"} {
		if _, err := CreateList(ctx, s.Writer, 1, name, now); !errors.Is(err, ErrDuplicateName) || !errors.Is(err, ErrConflict) {
			t.Errorf("duplicate %q: %v", name, err)
		}
	}
	for _, name := range []string{"", "   ", strings.Repeat("a", 61), "bad\x00name", "tab\tname"} {
		if _, err := CreateList(ctx, s.Writer, 1, name, now); !errors.Is(err, ErrInvalidName) {
			t.Errorf("invalid %q: %v", name, err)
		}
	}
	if _, err := CreateList(ctx, s.Writer, 1, strings.Repeat("é", 60), now); err != nil {
		t.Errorf("60 non-ASCII characters: %v", err)
	}
	if _, err := CreateList(ctx, s.Writer, 1, "ÉTÉ", now); err != nil {
		t.Fatal(err)
	}
	if _, err := CreateList(ctx, s.Writer, 1, "été", now); !errors.Is(err, ErrDuplicateName) {
		t.Errorf("non-ASCII case fold: %v", err)
	}
	if _, err := AddItem(ctx, s.Writer, 1, kids.ID, 42, now); err != nil {
		t.Fatal(err)
	}
	renamed, err := RenameList(ctx, s.Writer, 1, kids.ID, "Binge")
	if err != nil || renamed.Name != "Binge" || renamed.ItemCount != 1 {
		t.Fatalf("rename: %+v %v", renamed, err)
	}
	if _, err := RenameList(ctx, s.Writer, 1, kids.ID, "binge"); err != nil {
		t.Errorf("renaming to its own name in another case: %v", err)
	}
	if _, err := RenameList(ctx, s.Writer, 1, kids.ID, "watchlist"); !errors.Is(err, ErrDuplicateName) {
		t.Errorf("rename onto the default's name: %v", err)
	}
	if _, err := RenameList(ctx, s.Writer, 1, kids.ID, ""); !errors.Is(err, ErrInvalidName) {
		t.Errorf("rename to empty: %v", err)
	}
	def := lists[0].ID
	if _, err := RenameList(ctx, s.Writer, 1, def, "Main"); err != nil {
		t.Errorf("renaming the default list: %v", err)
	}
	if err := DeleteList(ctx, s.Writer, 1, def); !errors.Is(err, ErrDefaultList) || !errors.Is(err, ErrConflict) {
		t.Errorf("delete default: %v", err)
	}
}

// A user may hold MaxLists lists, counting the default list.
func TestListLimit(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	for i := range MaxLists - 1 {
		if _, err := CreateList(ctx, s.Writer, 1, "L"+strings.Repeat("x", i), now); err != nil {
			t.Fatal(i, err)
		}
	}
	if _, err := CreateList(ctx, s.Writer, 1, "one more", now); !errors.Is(err, ErrLimitReached) {
		t.Fatalf("21st list: %v", err)
	}
	if n := count(t, s, `SELECT COUNT(*) FROM watchlists`); n != MaxLists {
		t.Fatalf("lists = %d", n)
	}
}

// Another user's list, or a missing one, is ErrNotFound for every operation.
func TestListsArePrivate(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	mustExec(t, s, `INSERT INTO users (id, email, status, consent_at, notice_version, created_at) VALUES (2, 'b@example.com', 'active', 't', 'v', 't')`)
	other, err := CreateList(ctx, s.Writer, 2, "Theirs", now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := AddItem(ctx, s.Writer, 2, other.ID, 42, now); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{other.ID, 99999} {
		if _, err := GetList(ctx, s.Reader, 1, id); !errors.Is(err, ErrNotFound) {
			t.Errorf("get %d: %v", id, err)
		}
		if _, _, err := ListEntries(ctx, s.Reader, 1, id, now); !errors.Is(err, ErrNotFound) {
			t.Errorf("entries %d: %v", id, err)
		}
		if _, err := RenameList(ctx, s.Writer, 1, id, "Mine"); !errors.Is(err, ErrNotFound) {
			t.Errorf("rename %d: %v", id, err)
		}
		if err := DeleteList(ctx, s.Writer, 1, id); !errors.Is(err, ErrNotFound) {
			t.Errorf("delete %d: %v", id, err)
		}
		if _, err := AddItem(ctx, s.Writer, 1, id, 42, now); !errors.Is(err, ErrNotFound) {
			t.Errorf("add item %d: %v", id, err)
		}
		if _, err := RemoveItem(ctx, s.Writer, 1, id, 42); !errors.Is(err, ErrNotFound) {
			t.Errorf("remove item %d: %v", id, err)
		}
	}
	if in, _ := GetList(ctx, s.Reader, 2, other.ID); in.Name != "Theirs" || in.ItemCount != 1 {
		t.Errorf("other user's list changed: %+v", in)
	}
}

// Concurrent first uses create exactly one default list.
func TestEnsureDefaultConcurrent(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	var wg sync.WaitGroup
	ids := make([]int64, 8)
	errs := make([]error, 8)
	for i := range ids {
		wg.Go(func() { ids[i], errs[i] = EnsureDefault(ctx, s.Writer, 1, now) })
	}
	wg.Wait()
	for i := range ids {
		if errs[i] != nil || ids[i] != ids[0] {
			t.Fatalf("call %d: %d %v", i, ids[i], errs[i])
		}
	}
	if n := count(t, s, `SELECT COUNT(*) FROM watchlists`); n != 1 {
		t.Fatalf("default lists = %d", n)
	}
}

// Items: a title can be on several lists, adds are idempotent, unknown titles
// fail, Contains reflects membership, and entries sort by next release date.
func TestItemsAcrossLists(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	mustExec(t, s, `INSERT INTO titles (id, title_key, name, name_norm, type, metadata_source) VALUES (43, 't43', 'B', 'b', 'movie', 'tmdb'), (44, 't44', 'C', 'c', 'movie', 'tmdb')`)
	mustExec(t, s, `INSERT INTO releases (title_id, platform, release_at, date_precision, source) VALUES (43, 'netflix', '2026-12-15T00:00:00Z', 'day', 'tmdb')`)
	kids, _ := CreateList(ctx, s.Writer, 1, "Kids", now)
	for _, id := range []int64{42, 42, 44, 43} {
		if _, err := AddItem(ctx, s.Writer, 1, kids.ID, id, now); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := AddItem(ctx, s.Writer, 1, kids.ID, 999999, now); !errors.Is(err, ErrTitleNotFound) {
		t.Errorf("unknown title: %v", err)
	}
	if _, err := Add(ctx, s.Writer, 1, 42, ptr("netflix"), now); err != nil {
		t.Fatal(err)
	}
	in, entries, err := ListEntries(ctx, s.Reader, 1, kids.ID, now)
	if err != nil || in.ItemCount != 3 || len(entries) != 3 {
		t.Fatalf("entries: %+v %+v %v", in, entries, err)
	}
	if entries[0].TitleID != 43 || entries[1].TitleID != 42 || entries[2].TitleID != 44 {
		t.Errorf("order = %d %d %d, want 43 (15 Dec), 42 (19 Dec), 44 (undated)", entries[0].TitleID, entries[1].TitleID, entries[2].TitleID)
	}
	if entries[1].PreferredPlatform == nil || *entries[1].PreferredPlatform != "netflix" {
		t.Errorf("preference not shared across lists: %+v", entries[1])
	}
	lists, _ := Lists(ctx, s.Reader, 1, 44, now)
	if len(lists) != 2 || *lists[0].Contains || !*lists[1].Contains {
		t.Errorf("contains: %+v", lists)
	}
	ids, _ := IDs(ctx, s.Reader, 1)
	if len(ids) != 3 {
		t.Errorf("ids on any list = %v", ids)
	}
	if ok, err := RemoveItem(ctx, s.Writer, 1, kids.ID, 43); !ok || err != nil {
		t.Errorf("remove item: %v %v", ok, err)
	}
	if ok, _ := RemoveItem(ctx, s.Writer, 1, kids.ID, 43); ok {
		t.Error("second remove reported an entry")
	}
}

// A title keeps its reminders while on any list; leaving its last list, by
// item removal or list deletion, clears them and its preferred platform.
func TestRemindersFollowLastList(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	kids, _ := CreateList(ctx, s.Writer, 1, "Kids", now)
	if _, err := Add(ctx, s.Writer, 1, 42, ptr("netflix"), now); err != nil {
		t.Fatal(err)
	}
	if _, err := AddItem(ctx, s.Writer, 1, kids.ID, 42, now); err != nil {
		t.Fatal(err)
	}
	if _, err := Remove(ctx, s.Writer, 1, 42); err != nil {
		t.Fatal(err)
	}
	if n := count(t, s, `SELECT COUNT(*) FROM reminders`); n != 1 {
		t.Fatalf("reminders after leaving the default list but staying on Kids = %d", n)
	}
	if on, _ := OnAnyList(ctx, s.Reader, 1, 42); !on {
		t.Fatal("title should still be on a list")
	}
	if err := DeleteList(ctx, s.Writer, 1, kids.ID); err != nil {
		t.Fatal(err)
	}
	if n := count(t, s, `SELECT COUNT(*) FROM reminders`) + count(t, s, `SELECT COUNT(*) FROM title_preferences`) +
		count(t, s, `SELECT COUNT(*) FROM watchlist_items`); n != 0 {
		t.Fatalf("rows left after the last list went: %d", n)
	}
}

// AllEntries lists each title on any list once, newest addition first.
func TestAllEntries(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	mustExec(t, s, `INSERT INTO titles (id, title_key, name, name_norm, type, metadata_source) VALUES (43, 't43', 'B', 'b', 'movie', 'tmdb')`)
	kids, _ := CreateList(ctx, s.Writer, 1, "Kids", now)
	if _, err := Add(ctx, s.Writer, 1, 42, ptr("netflix"), now); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{42, 43} {
		if _, err := AddItem(ctx, s.Writer, 1, kids.ID, id, now.Add(time.Duration(id)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	all, err := AllEntries(ctx, s.Reader, 1, now)
	if err != nil || len(all) != 2 || all[0].TitleID != 43 || all[1].TitleID != 42 || all[1].Title == nil ||
		all[1].PreferredPlatform == nil || *all[1].PreferredPlatform != "netflix" {
		t.Fatalf("all = %+v %v", all, err)
	}
	if def, _ := List(ctx, s.Reader, 1, now); len(def) != 1 || def[0].TitleID != 42 {
		t.Fatalf("default = %+v", def)
	}
	_ = s.Close()
	if _, err := AllEntries(ctx, s.Reader, 1, now); err == nil {
		t.Error("AllEntries on closed db")
	}
}

// Deleting a list releases every title on it that is on no other list, even
// when an earlier title in the list is still listed elsewhere.
func TestDeleteListReleasesEveryOrphan(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	mustExec(t, s, `INSERT INTO titles (id, title_key, name, name_norm, type, metadata_source) VALUES (43, 't43', 'B', 'b', 'movie', 'tmdb')`)
	kids, _ := CreateList(ctx, s.Writer, 1, "Kids", now)
	other, _ := CreateList(ctx, s.Writer, 1, "Other", now)
	for _, id := range []int64{43, 42} {
		if _, err := AddItem(ctx, s.Writer, 1, kids.ID, id, now); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := AddItem(ctx, s.Writer, 1, other.ID, 43, now); err != nil {
		t.Fatal(err)
	}
	mustExec(t, s, `INSERT INTO reminders (user_id, title_id, lead, state, created_at) VALUES (1, 43, '1d', 'waiting', 't')`)
	if err := DeleteList(ctx, s.Writer, 1, kids.ID); err != nil {
		t.Fatal(err)
	}
	if n := count(t, s, `SELECT COUNT(*) FROM reminders WHERE title_id = 42`); n != 0 {
		t.Fatalf("title 42 kept %d reminders after leaving its last list", n)
	}
	if n := count(t, s, `SELECT COUNT(*) FROM reminders WHERE title_id = 43`); n != 1 {
		t.Fatalf("title 43 lost its reminder while still on Other: %d", n)
	}
}

// Membership reports default-list and named-list titles separately; a title on both appears in both.
func TestMembership(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	mustExec(t, s, `INSERT INTO titles (id, title_key, name, name_norm, type, metadata_source) VALUES (43, 't43', 'B', 'b', 'movie', 'tmdb'), (44, 't44', 'C', 'c', 'movie', 'tmdb')`)
	kids, _ := CreateList(ctx, s.Writer, 1, "Kids", now)
	for _, id := range []int64{42, 43} {
		if _, err := Add(ctx, s.Writer, 1, id, nil, now); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []int64{43, 44} {
		if _, err := AddItem(ctx, s.Writer, 1, kids.ID, id, now); err != nil {
			t.Fatal(err)
		}
	}
	def, named, err := Membership(ctx, s.Reader, 1)
	if err != nil || fmt.Sprint(def) != "[42 43]" || fmt.Sprint(named) != "[43 44]" {
		t.Fatalf("membership %v %v %v", def, named, err)
	}
	_ = s.Close()
	if _, _, err := Membership(ctx, s.Reader, 1); err == nil {
		t.Error("Membership on closed db")
	}
}
