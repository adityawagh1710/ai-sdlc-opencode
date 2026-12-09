package ours

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ott-tracker/internal/ist"
	"ott-tracker/internal/sources"

	"pgregory.net/rapid"
)

var testNow = time.Date(2026, 12, 9, 6, 0, 0, 0, time.UTC)

const ref = "https://www.zee5.com/news/announcement"

func adapter(t *testing.T, dataset string, overrides *string) *Adapter {
	t.Helper()
	path := filepath.Join(t.TempDir(), "overrides.json")
	if overrides != nil {
		if err := os.WriteFile(path, []byte(*overrides), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return &Adapter{dataset: []byte(dataset), overridesPath: path, now: func() time.Time { return testNow }}
}

func ptr(s string) *string { return &s }

func fetch(t *testing.T, a *Adapter) sources.Batch {
	t.Helper()
	b, err := a.Fetch(context.Background(), sources.SyncWindow(testNow))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func entryJSON(fields string) string {
	return `{"name":"Kaala Sach","type":"movie","platform":"zee5","release_date":"2027-01","languages":["hi"],"genres":["thriller"],"reference_url":"` + ref + `"` + fields + `}`
}

func TestShippedAndNoKeys(t *testing.T) {
	// The embedded dataset parses, and the adapter needs no network or keys.
	t.Setenv("TMDB_READ_TOKEN", "")
	t.Setenv("WATCHMODE_API_KEY", "")
	a := New(filepath.Join(t.TempDir(), "absent.json"))
	if a.Name() != "ours" || a.overridesPath == "" {
		t.Fatal("adapter defaults")
	}
	b, err := a.Fetch(context.Background(), sources.SyncWindow(testNow))
	if err != nil || !b.Complete {
		t.Fatalf("shipped dataset: complete=%v err=%v skipped=%v", b.Complete, err, b.Skipped)
	}
	if New("").overridesPath != DefaultOverridesPath {
		t.Fatal("default overrides path")
	}
}

func TestLayerTwoReplacesLayerOne(t *testing.T) {
	// Spec: shipped says Zee5 "January 2027"; overrides say 9 Jan 2027.
	override := strings.Replace(entryJSON(""), `"2027-01"`, `"2027-01-09"`, 1)
	b := fetch(t, adapter(t, "["+entryJSON("")+"]", ptr("["+override+"]")))
	if len(b.Releases) != 1 || len(b.Titles) != 1 {
		t.Fatalf("releases=%d titles=%d", len(b.Releases), len(b.Titles))
	}
	r := b.Releases[0]
	if r.Precision != "day" || ist.FormatUTC(*r.ReleaseAt) != "2027-01-08T18:30:00Z" || r.Platform != "zee5" || r.TitleKey != "ours:kaala-sach" {
		t.Fatalf("release = %+v at %s", r, ist.FormatUTC(*r.ReleaseAt))
	}
	if r.Reference != ref || r.ExternalID != "ours:kaala-sach" {
		t.Fatalf("provenance = %+v", r)
	}
}

func TestOverridesAddEntries(t *testing.T) {
	extra := strings.Replace(entryJSON(""), `"platform":"zee5"`, `"platform":"sonyliv"`, 1)
	b := fetch(t, adapter(t, "["+entryJSON("")+"]", ptr("["+extra+"]")))
	if len(b.Releases) != 2 || len(b.Titles) != 1 || !b.Complete {
		t.Fatalf("releases=%d titles=%d complete=%v", len(b.Releases), len(b.Titles), b.Complete)
	}
}

func TestMissingOverridesFileIsFine(t *testing.T) {
	b := fetch(t, adapter(t, "["+entryJSON("")+"]", nil))
	if !b.Complete || len(b.Releases) != 1 || len(b.Skipped) != 0 {
		t.Fatalf("b = %+v", b)
	}
}

func TestMalformedOverridesKeepLayerOneButIncomplete(t *testing.T) {
	for name, content := range map[string]string{
		"not json":    "{oops",
		"not array":   `{"name":"x"}`,
		"too large":   "[" + strings.Repeat(" ", MaxLayerBytes) + "]",
		"a directory": "",
	} {
		t.Run(name, func(t *testing.T) {
			a := adapter(t, "["+entryJSON("")+"]", ptr(content))
			if name == "a directory" {
				a.overridesPath = t.TempDir()
			}
			b := fetch(t, a)
			if b.Complete || len(b.Releases) != 1 {
				t.Fatalf("complete=%v releases=%d", b.Complete, len(b.Releases))
			}
			last := b.Skipped[len(b.Skipped)-1]
			if last.Entry != "overrides" || last.Reason == "" {
				t.Fatalf("skip = %+v", last)
			}
		})
	}
}

func TestUnreadableDatasetFailsSource(t *testing.T) {
	for _, ds := range []string{"{", `"x"`, "[" + strings.Repeat(" ", MaxLayerBytes) + "]"} {
		if _, err := adapter(t, ds, nil).Fetch(context.Background(), sources.SyncWindow(testNow)); err != ErrDatasetInvalid {
			t.Fatalf("dataset %.10q: err = %v", ds, err)
		}
	}
}

func TestInvalidEntriesAreSkippedAndReported(t *testing.T) {
	cases := map[string]string{
		"unknown platform":  strings.Replace(entryJSON(""), `"zee5"`, `"hulu-fake"`, 1),
		"no reference":      `{"name":"A","type":"movie","platform":"zee5","release_date":null}`,
		"http reference":    strings.Replace(entryJSON(""), "https://", "http://", 1),
		"off-list host":     strings.Replace(entryJSON(""), "www.zee5.com", "evil.example", 1),
		"bad type":          strings.Replace(entryJSON(""), `"movie"`, `"film"`, 1),
		"bad date":          strings.Replace(entryJSON(""), `"2027-01"`, `"Jan 2027"`, 1),
		"bad month":         strings.Replace(entryJSON(""), `"2027-01"`, `"2027-13"`, 1),
		"bad language":      strings.Replace(entryJSON(""), `["hi"]`, `["klingon"]`, 1),
		"bad genre":         strings.Replace(entryJSON(""), `["thriller"]`, `["slapstick"]`, 1),
		"movie with season": entryJSON(`,"season":2`),
		"negative season":   strings.Replace(entryJSON(`,"season":-1`), `"movie"`, `"series"`, 1),
		"unknown field":     entryJSON(`,"rating":5`),
		"empty name":        strings.Replace(entryJSON(""), `"Kaala Sach"`, `"  "`, 1),
		"long name":         strings.Replace(entryJSON(""), `"Kaala Sach"`, `"`+strings.Repeat("a", 201)+`"`, 1),
		"long synopsis":     entryJSON(`,"synopsis":"` + strings.Repeat("s", 2001) + `"`),
		"tmdb without type": entryJSON(`,"tmdb_id":5`),
		"type without id":   entryJSON(`,"tmdb_type":"movie"`),
		"tmdb movie series": strings.Replace(entryJSON(`,"tmdb_id":5,"tmdb_type":"movie","season":1`), `"movie","platform"`, `"series","platform"`, 1),
		"tmdb tv no season": strings.Replace(entryJSON(`,"tmdb_id":5,"tmdb_type":"tv"`), `"movie","platform"`, `"series","platform"`, 1),
		"key mismatch":      entryJSON(`,"tmdb_id":5,"tmdb_type":"movie","title_key":"tmdb:movie:6"`),
		"bad key":           entryJSON(`,"title_key":"ours:Bad Key"`),
		"non-latin no key":  strings.Replace(entryJSON(""), `"Kaala Sach"`, `"काला सच"`, 1),
		"bad curated_at":    entryJSON(`,"curated_at":"yesterday"`),
		"not an object":     `42`,
	}
	var items []string
	var names []string
	for name, js := range cases {
		names = append(names, name)
		items = append(items, js)
	}
	items = append(items, entryJSON(""), entryJSON(`,"note":"duplicate"`)) // valid, then a duplicate
	b := fetch(t, adapter(t, "["+strings.Join(items, ",")+"]", nil))
	if len(b.Releases) != 1 {
		t.Fatalf("valid releases = %d, want 1", len(b.Releases))
	}
	if len(b.Skipped) != len(cases)+1 {
		for _, s := range b.Skipped {
			t.Log(s)
		}
		t.Fatalf("skipped = %d, want %d (%v)", len(b.Skipped), len(cases)+1, names)
	}
	if last := b.Skipped[len(b.Skipped)-1]; last.Reason != "duplicate title and platform" || !strings.HasPrefix(last.Entry, "dataset[") {
		t.Fatalf("duplicate skip = %+v", last)
	}
}

func TestKeysPrecisionAndWindow(t *testing.T) {
	items := []string{
		// TMDB-linked film, day precision.
		strings.Replace(entryJSON(`,"tmdb_id":550,"tmdb_type":"movie"`), `"2027-01"`, `"2026-12-25"`, 1),
		// TMDB-linked season.
		`{"name":"Panchayat","type":"series","season":5,"tmdb_id":101352,"tmdb_type":"tv","platform":"prime-video","release_date":null,"reference_url":"https://www.primevideo.com/x"}`,
		// Curated series without TMDB id.
		`{"name":"Gram Chikitsalay","type":"series","season":2,"platform":"prime-video","release_date":"2027-02","reference_url":"https://www.youtube.com/watch?v=abc123"}`,
		// Explicit key for a non-Latin name.
		`{"name":"काला सच","title_key":"ours:kaala-sach-hindi","type":"movie","platform":"zee5","release_date":"2027-01-10","reference_url":"` + ref + `"}`,
		// Outside the window: dropped without being skipped.
		strings.Replace(entryJSON(""), `"2027-01"`, `"2027-06-01"`, 1),
		strings.Replace(entryJSON(`,"title_key":"ours:old"`), `"2027-01"`, `"2026-11"`, 1),
	}
	b := fetch(t, adapter(t, "["+strings.Join(items, ",")+"]", nil))
	got := map[string]string{}
	for _, r := range b.Releases {
		at := "null"
		if r.ReleaseAt != nil {
			at = ist.FormatUTC(*r.ReleaseAt)
		}
		got[r.TitleKey] = r.Precision + " " + at
	}
	want := map[string]string{
		"tmdb:movie:550":           "day 2026-12-24T18:30:00Z",
		"tmdb:tv:101352:s5":        "tba null",
		"ours:gram-chikitsalay-s2": "month 2027-01-31T18:30:00Z",
		"ours:kaala-sach-hindi":    "day 2027-01-09T18:30:00Z",
	}
	if fmt.Sprint(got) != fmt.Sprint(want) || len(b.Skipped) != 0 {
		t.Fatalf("got %v\nwant %v\nskipped %v", got, want, b.Skipped)
	}
	for _, tr := range b.Titles {
		if tr.Key == "tmdb:tv:101352:s5" && (tr.TMDBID != 101352 || tr.TMDBType != "tv" || tr.Season != 5 || tr.Type != "series") {
			t.Fatalf("linked season = %+v", tr)
		}
		if tr.Key == "ours:gram-chikitsalay-s2" && (tr.TMDBID != 0 || tr.TMDBType != "") {
			t.Fatalf("curated title = %+v", tr)
		}
	}
}

func TestOldCuratedCount(t *testing.T) {
	items := []string{
		entryJSON(`,"curated_at":"2026-12-01"`),
		strings.Replace(entryJSON(`,"curated_at":"2026-09-01"`), `"zee5"`, `"sonyliv"`, 1),
		strings.Replace(entryJSON(""), `"zee5"`, `"aha"`, 1),
	}
	if b := fetch(t, adapter(t, "["+strings.Join(items, ",")+"]", nil)); b.OldCurated != 1 {
		t.Fatalf("old curated = %d", b.OldCurated)
	}
}

func TestValidateDataset(t *testing.T) {
	per, problems, err := ValidateDataset([]byte("[" + entryJSON("") + "," + strings.Replace(entryJSON(""), `"zee5"`, `"bad"`, 1) + "]"))
	if err != nil || per["zee5"] != 1 || len(problems) != 1 {
		t.Fatalf("per=%v problems=%v err=%v", per, problems, err)
	}
	if _, _, err := ValidateDataset([]byte("nope")); err == nil {
		t.Fatal("invalid JSON accepted")
	}
	if _, _, err := ValidateDataset(make([]byte, MaxLayerBytes+1)); err == nil {
		t.Fatal("oversized dataset accepted")
	}
}

// The validator never panics, and everything it accepts is a valid, in-schema release.
func TestValidatorNeverPanicsProperty(t *testing.T) {
	field := rapid.SampledFrom([]string{"name", "type", "platform", "release_date", "reference_url", "season", "tmdb_id", "tmdb_type", "title_key", "languages", "genres", "curated_at", "x"})
	value := rapid.OneOf(
		rapid.Map(rapid.String(), func(s string) any { return s }),
		rapid.Map(rapid.Int(), func(i int) any { return i }),
		rapid.Just[any](nil),
		rapid.Just[any](true),
		rapid.SampledFrom([]any{"movie", "series", "zee5", "netflix", "2027-01", "2026-12-25", ref, "tv", []any{"hi"}, []any{1}}),
	)
	rapid.Check(t, func(rt *rapid.T) {
		var doc any
		if rapid.Bool().Draw(rt, "raw") {
			doc = rapid.String().Draw(rt, "text")
		} else {
			n := rapid.IntRange(0, 4).Draw(rt, "n")
			arr := make([]any, n)
			for i := range arr {
				obj := map[string]any{}
				for range rapid.IntRange(0, 8).Draw(rt, "fields") {
					obj[field.Draw(rt, "field")] = value.Draw(rt, "value")
				}
				arr[i] = obj
			}
			doc = arr
		}
		data, _ := json.Marshal(doc)
		entries, _, err := parseLayer(data, "fuzz")
		if err != nil {
			return
		}
		for _, e := range entries {
			if !keyPattern.MatchString(e.TitleKey) || e.precision == "" || (e.precision == "tba") != (e.releaseAt == nil) {
				rt.Fatalf("accepted an invalid entry: %+v", e)
			}
		}
	})
}
